// Package decl reads the components a script library declares: struct types
// marked +game:component in a goscript file. It turns each into a
// god.ComponentSchema, the same schema the generator writes for an
// equivalent Go struct, and reports where each declaration is, so a loader
// can remove the declarations before compiling the file (library code names
// its components as comp.<key>, like every script).
//
// It depends on the standard library, god and internal/marker only, so tools
// (wpix gen -scripts) and the engine share it without linking Ebiten.
package decl

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"

	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/internal/marker"
)

// File is what one library file declares.
type File struct {
	// Package is the name in the file's package clause.
	Package string
	// Components are the file's components, in source order.
	Components []Component
}

// Component is one component declaration.
type Component struct {
	// Schema is the component: key, doc, schema and internal flag. GoType is
	// empty; RuntimeID and Decode are not set.
	Schema god.ComponentSchema
	// TypeName is the struct's name in the script.
	TypeName string
	// Start and End are the byte offsets of the declaration in the source,
	// doc comment included, End exclusive (see [Strip]).
	Start, End int
}

// Parse reads the components of the library file name. Every problem is
// reported, as "name:line:col: message" errors joined with errors.Join; the
// components found are returned with them.
func Parse(name string, src []byte) (*File, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	r := &reader{fset: fset, file: f, src: src, out: &File{Package: f.Name.Name}}
	r.read()
	return r.out, errors.Join(r.errs...)
}

// Strip returns a copy of src without the declarations of comps: every byte
// of a declaration except its newlines becomes a space, so the positions
// of the rest of the file are unchanged.
func Strip(src []byte, comps []Component) []byte {
	out := append([]byte(nil), src...)
	for _, c := range comps {
		for i := c.Start; i < c.End && i < len(out); i++ {
			if out[i] != '\n' {
				out[i] = ' '
			}
		}
	}
	return out
}

// reader holds one Parse.
type reader struct {
	fset *token.FileSet
	file *ast.File
	src  []byte
	out  *File
	errs []error
	// components are the marked type names, for methods declared on them.
	components map[string]bool
}

func (r *reader) errorf(pos token.Pos, format string, args ...any) {
	r.errs = append(r.errs, fmt.Errorf("%s: %s", r.fset.Position(pos), fmt.Sprintf(format, args...)))
}

func (r *reader) diags(ds []marker.Diag) {
	for _, d := range ds {
		r.errorf(d.Pos, "%s", d.Msg)
	}
}

func (r *reader) read() {
	r.components = map[string]bool{}
	for _, decl := range r.file.Decls {
		g, ok := decl.(*ast.GenDecl)
		if !ok || g.Tok != token.TYPE {
			continue
		}
		for _, spec := range g.Specs {
			ts := spec.(*ast.TypeSpec)
			doc := ts.Doc
			if doc == nil && len(g.Specs) == 1 {
				doc = g.Doc
			}
			set, ds := registry.Collect(doc, marker.DescribesType)
			r.diags(ds)
			mv, marked := set[markComponent]
			if !marked {
				r.checkFieldsUnmarked(ts)
				continue
			}
			if len(g.Specs) != 1 {
				r.errorf(ts.Pos(), "component %s: declare it in a type declaration of its own", ts.Name.Name)
				continue
			}
			r.component(g, ts, doc, mv.Value.(componentArgs))
		}
	}
	for _, decl := range r.file.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Recv == nil || len(fd.Recv.List) != 1 {
			continue
		}
		if name := recvName(fd.Recv.List[0].Type); r.components[name] {
			r.errorf(fd.Pos(), "method %s of component %s: components have no methods yet; write a function that takes the entity", fd.Name.Name, name)
		}
	}
}

// recvName is the type name of a receiver, T or *T.
func recvName(t ast.Expr) string {
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

// checkFieldsUnmarked reports component field markers in a struct that is
// not a component, where they would do nothing.
func (r *reader) checkFieldsUnmarked(ts *ast.TypeSpec) {
	st, ok := ts.Type.(*ast.StructType)
	if !ok {
		return
	}
	for _, f := range st.Fields.List {
		set, ds := registry.Collect(f.Doc, marker.DescribesField)
		r.diags(ds)
		if len(set) > 0 {
			r.errorf(f.Pos(), "%s: field markers need +%s on the type", ts.Name.Name, markComponent)
			return
		}
	}
}

// component reads one marked struct.
func (r *reader) component(g *ast.GenDecl, ts *ast.TypeSpec, doc *ast.CommentGroup, args componentArgs) {
	name := ts.Name.Name
	r.components[name] = true
	st, ok := ts.Type.(*ast.StructType)
	if !ok || ts.TypeParams != nil || ts.Assign.IsValid() {
		r.errorf(ts.Pos(), "component %s: a component is a struct type", name)
		return
	}
	key := args.Name
	if key == "" {
		key = name
	}
	switch {
	case args.Group != "" && !god.IsGroup(args.Group):
		r.errorf(ts.Pos(), "component %s: +%s group %q must be a lower-case word ([a-z][a-z0-9]*)", name, markComponent, args.Group)
		return
	case !god.IsName(key):
		r.errorf(ts.Pos(), "component %s: +%s name %q must be an identifier that starts upper case", name, markComponent, key)
		return
	}
	b := &builder{r: r, label: name}
	schema := b.structSchema(st)
	start := g.Pos()
	if doc != nil && doc.Pos() < start {
		start = doc.Pos()
	}
	r.out.Components = append(r.out.Components, Component{
		Schema: god.ComponentSchema{
			Group:    args.Group,
			Name:     key,
			Doc:      docText(doc, ts.Comment),
			Schema:   schema,
			Internal: args.Internal,
		},
		TypeName: name,
		Start:    r.fset.Position(start).Offset,
		End:      r.fset.Position(g.End()).Offset,
	})
}

// docText is a declaration's documentation without marker lines, like the
// generator's: its doc comment, or the trailing comment when there is none.
func docText(doc, trailing *ast.CommentGroup) string {
	if s := commentText(doc); s != "" {
		return s
	}
	return commentText(trailing)
}

func commentText(group *ast.CommentGroup) string {
	if group == nil {
		return ""
	}
	var lines []string
	for line := range strings.Lines(group.Text()) {
		if strings.HasPrefix(strings.TrimSpace(line), "+"+markerNamespace) {
			continue
		}
		lines = append(lines, line)
	}
	return strings.TrimSpace(strings.Join(lines, ""))
}
