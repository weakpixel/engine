package gen

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/weakpixel/engine/internal/marker"
)

// The +script:export marker and the script glue file. A package-level Go
// function marked // +script:export gets a glue function in
// zz__script.go that the script runtime calls (see package script/bind).
const (
	markExport       = "script:export"
	scriptOutputName = "zz__script.go"

	bindPath   = "github.com/weakpixel/engine/runtime/script/bind"
	assetPath  = "github.com/weakpixel/asset"
	ecsPath    = "github.com/weakpixel/ecs"
	gamePath   = "github.com/weakpixel/engine/game"
	gfxPath    = "github.com/weakpixel/engine/gfx"
	xmathPath  = "github.com/weakpixel/engine/xmath"
	maxResults = 4
)

// exportArgs are the optional arguments of +script:export: the script
// namespace (else the package name) and name (else the Go name).
type exportArgs struct {
	NS   string `marker:"ns,optional"`
	Name string `marker:"name,optional"`
}

// scriptRegistry holds the script markers; the +game: registry ignores
// them, and this one ignores +game: markers.
var scriptRegistry = func() *marker.Registry {
	r := marker.NewRegistry(marker.WithPrefix("script:"))
	if err := r.Define(markExport, marker.DescribesFunc, exportArgs{}); err != nil {
		panic(err)
	}
	return r
}()

// argKind is how a parameter or result converts between a script value and
// Go.
type argKind uint8

const (
	argBool argKind = iota
	argInt
	argFloat
	argString
	argVec2
	argColor
	argEntity
	argHandle     // an asset handle type, struct{ asset.Ref }: a handle or a key
	argStruct     // a struct passed by value (a component or a nested struct)
	argContext    // *game.Context, injected
	argComponents // a final ...any: component values
)

// exportParam is one parameter or result of an exported function.
type exportParam struct {
	kind argKind
	typ  types.Type
}

// export is a Go function marked +script:export.
type export struct {
	goName   string
	script   string // ns.Name
	pos      token.Pos
	params   []exportParam
	results  []exportParam
	hasError bool   // the last result is an error
	doc      string // first paragraph of the doc comment, for tools
}

// scriptExports collects the exported functions of target, reporting every
// unsupported signature at its position.
func scriptExports(target *packages.Package) ([]export, []diag) {
	var out []export
	var diags []diag
	seen := map[string]token.Pos{}
	for _, file := range target.Syntax {
		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			set, d := scriptRegistry.Collect(fd.Doc, marker.DescribesFunc)
			diags = append(diags, d...)
			mv, ok := set[markExport]
			if !ok {
				continue
			}
			ex, d := parseExport(target, fd, mv.Value.(exportArgs), mv.Pos)
			diags = append(diags, d...)
			if len(d) > 0 {
				continue
			}
			if at, dup := seen[ex.script]; dup && at != ex.pos {
				diags = append(diags, diag{Pos: fd.Name.Pos(), Msg: fd.Name.Name + ": script name " + ex.script + " is already exported"})
				continue
			}
			seen[ex.script] = ex.pos
			ex.doc = exportDoc(fd.Doc, fd.Name.Name, ex.script)
			out = append(out, ex)
		}
	}
	return out, diags
}

// parseExport checks the signature of the marked function fd.
func parseExport(target *packages.Package, fd *ast.FuncDecl, args exportArgs, at token.Pos) (export, []diag) {
	name := fd.Name.Name
	var diags []diag
	errorf := func(pos token.Pos, msg string) { diags = append(diags, diag{Pos: pos, Msg: name + ": " + msg}) }

	ex := export{goName: name, pos: fd.Name.Pos()}
	ns, sname := args.NS, args.Name
	if ns == "" {
		ns = target.Name
	}
	if sname == "" {
		sname = name
	}
	ex.script = ns + "." + sname
	switch {
	case fd.Recv != nil:
		errorf(at, "+script:export is only valid on a package-level function, not on a method")
		return ex, diags
	case !token.IsIdentifier(ns) || !token.IsIdentifier(sname):
		errorf(at, "+script:export: the script name "+ex.script+" is not ns.Name")
		return ex, diags
	case fd.Type.TypeParams != nil:
		errorf(fd.Name.Pos(), "generic functions cannot be exported to scripts")
		return ex, diags
	}
	fn, _ := target.TypesInfo.Defs[fd.Name].(*types.Func)
	if fn == nil {
		errorf(fd.Name.Pos(), "function does not resolve")
		return ex, diags
	}
	sig := fn.Type().(*types.Signature)
	fields := fieldPositions(fd.Type.Params)
	for i := range sig.Params().Len() {
		p := sig.Params().At(i)
		variadic := sig.Variadic() && i == sig.Params().Len()-1
		k, ok := paramKind(p.Type(), variadic)
		if !ok {
			errorf(fields[i], "parameter "+paramName(p, i)+": "+unsupported(p.Type(), variadic))
			continue
		}
		ex.params = append(ex.params, exportParam{kind: k, typ: p.Type()})
	}
	res := sig.Results()
	n := res.Len()
	if n > 0 && isError(res.At(n-1).Type()) {
		ex.hasError = true
		n--
	}
	if n > maxResults {
		errorf(fd.Name.Pos(), "an exported function returns at most 4 values, plus an error")
	}
	for i := range n {
		t := res.At(i).Type()
		k, ok := paramKind(t, false)
		if !ok || k == argContext || k == argComponents {
			errorf(fd.Name.Pos(), "result "+strconv.Itoa(i+1)+": "+unsupported(t, false))
			continue
		}
		ex.results = append(ex.results, exportParam{kind: k, typ: t})
	}
	return ex, diags
}

// fieldPositions returns the position of each parameter of fl, a name or
// an unnamed type.
func fieldPositions(fl *ast.FieldList) []token.Pos {
	var out []token.Pos
	for _, f := range fl.List {
		if len(f.Names) == 0 {
			out = append(out, f.Type.Pos())
		}
		for _, n := range f.Names {
			out = append(out, n.Pos())
		}
	}
	return out
}

func paramName(p *types.Var, i int) string {
	if p.Name() != "" && p.Name() != "_" {
		return p.Name()
	}
	return strconv.Itoa(i + 1)
}

func unsupported(t types.Type, variadic bool) string {
	byName := func(p *types.Package) string { return p.Name() }
	what := types.TypeString(t, byName)
	if variadic {
		what = "..." + types.TypeString(t.(*types.Slice).Elem(), byName)
	}
	return "type " + what + " is not supported (want bool, an int or float, string, xmath.Vec2, gfx.Color, ecs.Entity, an asset handle, a struct, *game.Context or a final ...any of components)"
}

// paramKind classifies t; variadic is set for the final ...T parameter
// (t is then []T).
func paramKind(t types.Type, variadic bool) (argKind, bool) {
	if variadic {
		s, ok := t.(*types.Slice)
		if ok && isEmptyInterface(s.Elem()) {
			return argComponents, true
		}
		return 0, false
	}
	if p, ok := t.(*types.Pointer); ok {
		if isNamed(p.Elem(), gamePath, "Context") {
			return argContext, true
		}
		return 0, false
	}
	switch {
	case isNamed(t, gamePath, "Context"):
		return 0, false // valid only as *game.Context
	case isNamed(t, xmathPath, "Vec2"):
		return argVec2, true
	case isNamed(t, gfxPath, "Color"):
		return argColor, true
	case isNamed(t, ecsPath, "Entity"):
		return argEntity, true
	case isHandle(t):
		return argHandle, true
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		switch {
		case u.Info()&types.IsBoolean != 0:
			return argBool, true
		case u.Info()&types.IsInteger != 0:
			return argInt, true
		case u.Info()&types.IsFloat != 0:
			return argFloat, true
		case u.Info()&types.IsString != 0:
			return argString, true
		}
	case *types.Struct:
		if n, ok := t.(*types.Named); ok && n.TypeArgs().Len() == 0 && n.Obj().Exported() {
			return argStruct, true
		}
	}
	return 0, false
}

// isNamed reports whether t is the named type path.name.
func isNamed(t types.Type, path, name string) bool {
	n, ok := types.Unalias(t).(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == path && n.Obj().Name() == name
}

// isHandle reports whether t is an asset handle type: a named struct whose
// only field is an embedded asset.Ref.
func isHandle(t types.Type) bool {
	n, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return false
	}
	st, ok := n.Underlying().(*types.Struct)
	return ok && st.NumFields() == 1 && st.Field(0).Embedded() && isNamed(st.Field(0).Type(), assetPath, "Ref")
}

func isEmptyInterface(t types.Type) bool {
	i, ok := t.Underlying().(*types.Interface)
	return ok && i.Empty()
}

func isError(t types.Type) bool {
	return types.Identical(t, types.Universe.Lookup("error").Type())
}

// exportDoc is the first paragraph of a function's doc comment without
// its markers, as one line, with the Go name at its start replaced by the
// script name ("Play plays ..." becomes "sound.Play plays ..."), as the
// API reference (tools/internal/scriptdoc) writes it.
func exportDoc(doc *ast.CommentGroup, goName, script string) string {
	if doc == nil {
		return ""
	}
	var kept []*ast.Comment
	for _, c := range doc.List {
		text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
		if !strings.HasPrefix(text, "+") {
			kept = append(kept, c)
		}
	}
	text := strings.TrimSpace((&ast.CommentGroup{List: kept}).Text())
	text, _, _ = strings.Cut(text, "\n\n")
	text = strings.Join(strings.Fields(text), " ")
	if rest, ok := strings.CutPrefix(text, goName); ok && (rest == "" || rest[0] == ' ') {
		text = script + rest
	}
	return text
}
