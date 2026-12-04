package goscript

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"
)

// Param is an exported top-level var of a script: a value the host may set
// per use of the script. A host that runs one script for many objects
// (an engine running the same behavior on many entities) keeps a value
// slice per object and swaps it in around each call with
// [Module.SwapParams], so the script reads its parameters as ordinary
// globals.
type Param struct {
	// Name is the var's name.
	Name string
	// Type is the var's type annotation as written ("float", "Vec2"),
	// or "" when it has none.
	Type string
	// Comment is the text of the var's doc and line comments, without the
	// comment markers, doc comment first, one line per comment line. The
	// host reads its own markers from it.
	Comment string
	// Pos is where the var is declared.
	Pos token.Position

	global int // the var's global slot
}

// Params returns the script's parameters, its exported top-level vars, in
// source order. The slice is shared: do not change it.
func (p *Program) Params() []Param { return p.params }

// collectParam records an exported top-level var as a parameter.
func (c *compiler) collectParam(decl *ast.GenDecl, vs *ast.ValueSpec, id *ast.Ident, g int) {
	if !ast.IsExported(id.Name) {
		return
	}
	typ := ""
	if vs.Type != nil {
		typ = exprString(vs.Type)
	}
	doc := vs.Doc
	if doc == nil && len(decl.Specs) == 1 {
		doc = decl.Doc
	}
	c.prog.params = append(c.prog.params, Param{
		Name:    id.Name,
		Type:    typ,
		Comment: commentText(doc, vs.Comment),
		Pos:     c.fset.Position(id.Pos()),
		global:  g,
	})
}

// commentText joins the text of comment groups, one line per line, without
// trimming markers such as "+x:y" (ast.CommentGroup.Text drops directives).
func commentText(groups ...*ast.CommentGroup) string {
	var lines []string
	for _, g := range groups {
		if g == nil {
			continue
		}
		for _, c := range g.List {
			t := c.Text
			switch {
			case strings.HasPrefix(t, "//"):
				lines = append(lines, strings.TrimSpace(t[2:]))
			case strings.HasPrefix(t, "/*"):
				for l := range strings.SplitSeq(strings.TrimSuffix(t[2:], "*/"), "\n") {
					lines = append(lines, strings.TrimSpace(l))
				}
			}
		}
	}
	return strings.Join(lines, "\n")
}

// SwapParams exchanges the values of the script's parameters with vals, in
// the order of [Program.Params]: afterwards the parameters hold what vals
// held, and vals holds their previous values. Calling it twice restores
// both. It allocates nothing.
//
// A host running one Module for many objects keeps a slice per object and
// swaps it in before calling into the script and out after it, so code
// reading a parameter sees the object's value and writes to it stay with
// the object. Closures called later see whatever slice is swapped in then.
//
// Panics with "goscript: SwapParams: want <n> values" when len(vals) is not
// the number of parameters.
func (m *Module) SwapParams(vals []Value) {
	ps := m.prog.params
	if len(vals) != len(ps) {
		panic("goscript: SwapParams: want " + strconv.Itoa(len(ps)) + " values")
	}
	for i := range ps {
		g := ps[i].global
		m.globals[g], vals[i] = vals[i], m.globals[g]
	}
}

// CopyParams copies the current values of the script's parameters into dst,
// in the order of [Program.Params], and returns dst; dst must have room for
// them. After [VM.Load] these are the defaults the initializers set.
//
// Panics with "goscript: CopyParams: want <n> values" when len(dst) is not
// the number of parameters.
func (m *Module) CopyParams(dst []Value) []Value {
	ps := m.prog.params
	if len(dst) != len(ps) {
		panic("goscript: CopyParams: want " + strconv.Itoa(len(ps)) + " values")
	}
	for i := range ps {
		dst[i] = m.globals[ps[i].global]
	}
	return dst
}
