package goscript

import "go/ast"

// maybe(chain) reads a chain of fields and indexes and gives nil as soon as
// a step before the last is nil, instead of failing on it. It is compiled,
// not called: the chain's root goes into the result register, and each
// step is a nil test that jumps to the end (with the register holding that
// nil) followed by the field or index read into the same register. So a
// chain costs one test per step and allocates nothing.

// isBuiltin reports whether fun names builtin id, not shadowed.
func (fs *funcState) isBuiltin(fun ast.Expr, id builtinID) bool {
	ident, ok := ast.Unparen(fun).(*ast.Ident)
	if !ok {
		return false
	}
	sym := fs.lookup(ident.Name)
	return sym != nil && sym.kind == symBuiltin && sym.builtin == id
}

// maybe compiles maybe(chain) and returns its base register, like call.
func (fs *funcState) maybe(e *ast.CallExpr, want int) int {
	base := fs.alloc()
	if len(e.Args) != 1 || e.Ellipsis.IsValid() {
		fs.c.d.errorf(e.Lparen, "maybe takes one field or index chain")
		return base
	}
	if want != 1 && want != resultsDiscard && want != resultsVar {
		fs.c.d.errorf(e.Lparen, "maybe returns 1 value, want %d", want)
	}
	links, root := fs.chain(e.Args[0])
	if len(links) == 0 {
		fs.c.d.errorf(e.Args[0].Pos(), "maybe needs a field or index chain, such as maybe(d.a.b)")
		return base
	}
	fs.expr(root, base)
	var ends []int
	for _, link := range links {
		ends = append(ends, fs.emitJump(opJmpIfNil, base))
		mark := fs.freeReg
		switch link := link.(type) {
		case *ast.SelectorExpr:
			_, name, _ := fs.member(link)
			fs.setPos(link.Sel.Pos())
			fs.emit(abc(opGetField, base, base, fs.nameRef(name)))
		case *ast.IndexExpr:
			key := fs.rk(link.Index)
			fs.setPos(link.Lbrack)
			fs.emit(abc(opGetIndex, base, base, key))
		}
		fs.freeReg = mark
	}
	for _, j := range ends {
		fs.patchJump(j, fs.here())
	}
	fs.freeReg = base + 1
	return base
}

// chain splits e into its root and the field and index steps on it,
// innermost first. A namespace member (comp.Transform), an import member
// and a type's field path are roots: they cannot be nil. x.g.N with g a
// group is one step.
func (fs *funcState) chain(e ast.Expr) (links []ast.Expr, root ast.Expr) {
	e = ast.Unparen(e)
	switch x := e.(type) {
	case *ast.SelectorExpr:
		if fs.namespaceOf(x) != "" || fs.importOf(x.X) != nil || fs.hostTypeNamed(x.X) != nil {
			return nil, e
		}
		obj, _, ok := fs.member(x)
		if !ok {
			return nil, e
		}
		links, root = fs.chain(obj)
		return append(links, x), root
	case *ast.IndexExpr:
		links, root = fs.chain(x.X)
		return append(links, x), root
	}
	return nil, e
}
