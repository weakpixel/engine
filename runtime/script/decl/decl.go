// Package decl reads the components and resources a script library
// declares: struct types marked +game:component or +game:resource in a
// goscript file. It turns each into a god.ComponentSchema, the same schema
// the generator writes for an equivalent Go struct, and reports where each
// declaration is, so a loader can remove the declarations before compiling
// the file (library code names them comp.<key> and res.<key>, like every
// script).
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

	"github.com/weakpixel/engine/internal/marker"
	"github.com/weakpixel/engine/runtime/god"
)

// File is what one library file declares.
type File struct {
	// Package is the name in the file's package clause.
	Package string
	// Components are the file's components, in source order.
	Components []Component
	// Resources are the file's resources, in source order. They are
	// described like components; their Schema.Internal is false.
	Resources []Component
}

// Component is one component or resource declaration.
type Component struct {
	// Schema is the key, doc, schema and internal flag. GoType is empty;
	// RuntimeID and Decode are not set.
	Schema god.ComponentSchema
	// TypeName is the struct's name in the script.
	TypeName string
	// Start and End are the byte offsets of the declaration in the source,
	// doc comment included, End exclusive (see [Strip]).
	Start, End int
}

// Parse reads the components and resources of the library file name. Every
// problem is reported, as "name:line:col: message" errors joined with
// errors.Join; the declarations found are returned with them.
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

// kind is what a marked struct declares, as messages name it.
type kind string

const (
	kindComponent kind = "component"
	kindResource  kind = "resource"
)

// marker is the marker that declares the kind.
func (k kind) marker() string { return "game:" + string(k) }

// identity is the group and name a marker sets; empty when it does not.
type identity struct {
	group, name string
	internal    bool
}

// reader holds one Parse.
type reader struct {
	fset *token.FileSet
	file *ast.File
	src  []byte
	out  *File
	errs []error
	// kinds are the marked type names and what they declare, for methods
	// declared on them.
	kinds map[string]kind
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
	r.kinds = map[string]kind{}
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
			comp, isComp := set[markComponent]
			res, isRes := set[markResource]
			var k kind
			var id identity
			switch {
			case isComp && isRes:
				r.errorf(ts.Pos(), "%s: a type is a component or a resource, not both", ts.Name.Name)
				continue
			case isComp:
				args := comp.Value.(componentArgs)
				k, id = kindComponent, identity{args.Group, args.Name, args.Internal}
			case isRes:
				args := res.Value.(resourceArgs)
				k, id = kindResource, identity{group: args.Group, name: args.Name}
			default:
				r.checkFieldsUnmarked(ts)
				continue
			}
			if len(g.Specs) != 1 {
				r.errorf(ts.Pos(), "%s %s: declare it in a type declaration of its own", k, ts.Name.Name)
				continue
			}
			if c, ok := r.declaration(k, g, ts, doc, id); ok && k == kindComponent {
				r.out.Components = append(r.out.Components, c)
			} else if ok {
				r.out.Resources = append(r.out.Resources, c)
			}
		}
	}
	for _, decl := range r.file.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Recv == nil || len(fd.Recv.List) != 1 {
			continue
		}
		name := recvName(fd.Recv.List[0].Type)
		switch r.kinds[name] {
		case kindComponent:
			r.errorf(fd.Pos(), "method %s of component %s: components have no methods yet; write a function that takes the entity", fd.Name.Name, name)
		case kindResource:
			r.errorf(fd.Pos(), "method %s of resource %s: resources have no methods; write a function that uses res", fd.Name.Name, name)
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

// checkFieldsUnmarked reports field markers in a struct that is neither a
// component nor a resource, where they would do nothing.
func (r *reader) checkFieldsUnmarked(ts *ast.TypeSpec) {
	st, ok := ts.Type.(*ast.StructType)
	if !ok {
		return
	}
	for _, f := range st.Fields.List {
		set, ds := registry.Collect(f.Doc, marker.DescribesField)
		r.diags(ds)
		if len(set) > 0 {
			r.errorf(f.Pos(), "%s: field markers need +%s or +%s on the type", ts.Name.Name, markComponent, markResource)
			return
		}
	}
}

// declaration reads one marked struct. It returns false when it is no
// declaration of the kind, which it reports.
func (r *reader) declaration(k kind, g *ast.GenDecl, ts *ast.TypeSpec, doc *ast.CommentGroup, id identity) (Component, bool) {
	name := ts.Name.Name
	r.kinds[name] = k
	st, ok := ts.Type.(*ast.StructType)
	if !ok || ts.TypeParams != nil || ts.Assign.IsValid() {
		r.errorf(ts.Pos(), "%s %s: a %s is a struct type", k, name, k)
		return Component{}, false
	}
	key := id.name
	if key == "" {
		key = name
	}
	switch {
	case id.group != "" && !god.IsGroup(id.group):
		r.errorf(ts.Pos(), "%s %s: +%s group %q must be a lower-case word ([a-z][a-z0-9]*)", k, name, k.marker(), id.group)
		return Component{}, false
	case !god.IsName(key):
		r.errorf(ts.Pos(), "%s %s: +%s name %q must be an identifier that starts upper case", k, name, k.marker(), key)
		return Component{}, false
	}
	b := &builder{r: r, kind: k, label: name}
	schema := b.structSchema(st)
	start := g.Pos()
	if doc != nil && doc.Pos() < start {
		start = doc.Pos()
	}
	return Component{
		Schema: god.ComponentSchema{
			Group:    id.group,
			Name:     key,
			Doc:      docText(doc, ts.Comment),
			Schema:   schema,
			Internal: id.internal,
		},
		TypeName: name,
		Start:    r.fset.Position(start).Offset,
		End:      r.fset.Position(g.End()).Offset,
	}, true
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
