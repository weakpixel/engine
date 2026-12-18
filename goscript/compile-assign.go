package goscript

import "go/ast"

// targetKind is what the left side of an assignment is.
type targetKind uint8

const (
	targetBlank targetKind = iota // _
	targetSym                     // a variable: local, captured, upvalue or global
	targetIndex                   // x[k]
	targetField                   // x.f
)

// target is the left side of an assignment, resolved. For x[k] and x.f the
// container x is already evaluated into a register, so it is evaluated
// once, before the right side, as in Go.
type target struct {
	kind targetKind
	sym  *symbol
	obj  int // targetIndex, targetField: the register holding x
	key  int // targetIndex: RK of k; targetField: the name operand
	// parent is where x came from when x is itself assignable (a field of
	// a struct, an element of a list): after the store x is written back,
	// so assigning a field of an inline host value (pos.X = 1, which
	// changes a copy) changes the variable that holds it. References need
	// no write-back; opJmpIfRef skips it at run time.
	parent *target
}

func (t target) isPlainLocal() bool {
	return t.kind == targetSym && t.sym.kind == symLocal && !t.sym.boxed
}

func (fs *funcState) resolveTarget(e ast.Expr) (target, bool) {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		if x.Name == "_" {
			return target{kind: targetBlank}, true
		}
		sym := fs.lookup(x.Name)
		switch {
		case sym == nil:
			fs.c.d.errorf(x.Pos(), "undefined: %s", x.Name)
		case sym.kind == symLocal || sym.kind == symUpval || (sym.kind == symGlobal && !sym.isFunc):
			if sym.kind == symGlobal {
				fs.refs[sym.global] = true
			}
			return target{kind: targetSym, sym: sym}, true
		default:
			fs.c.d.errorf(x.Pos(), "cannot assign to %s (neither a variable nor _)", x.Name)
		}
		return target{}, false
	case *ast.IndexExpr:
		t, ok := fs.container(x.X)
		if !ok {
			return target{}, false
		}
		t.kind = targetIndex
		t.key = fs.rk(x.Index)
		return t, true
	case *ast.SelectorExpr:
		if sym, ok := fs.importSel(x); ok {
			if sym == nil {
				return target{}, false
			}
			if sym.kind != symImport || sym.isFunc {
				fs.c.d.errorf(x.Pos(), "cannot assign to %s (neither a variable nor _)", exprString(x))
				return target{}, false
			}
			return target{kind: targetSym, sym: sym}, true
		}
		if fs.namespaceOf(x) != "" {
			fs.c.d.errorf(x.Pos(), "cannot assign to %s", exprString(x))
			return target{}, false
		}
		obj, name, ok := fs.member(x)
		if !ok {
			return target{}, false
		}
		if fs.readOnlyGlobalField(obj, name) {
			fs.c.d.errorf(x.Pos(), "cannot assign to %s (read-only)", exprString(x))
			return target{}, false
		}
		t, ok := fs.container(obj)
		if !ok {
			return target{}, false
		}
		t.kind = targetField
		t.key = fs.nameRef(name)
		return t, true
	}
	fs.c.d.errorf(e.Pos(), "cannot assign to %s", exprString(e))
	return target{}, false
}

// container evaluates the x of x[k] or x.f for an assignment. A plain
// local is used in place; an assignable x is loaded and remembered for the
// write-back; anything else (a call result) is just evaluated.
func (fs *funcState) container(x ast.Expr) (target, bool) {
	x = ast.Unparen(x)
	assignable := false
	switch x := x.(type) {
	case *ast.Ident:
		sym := fs.lookup(x.Name)
		if sym != nil && sym.kind == symLocal && !sym.boxed {
			return target{obj: sym.reg}, true
		}
		assignable = sym != nil && (sym.kind == symLocal || sym.kind == symUpval || (sym.kind == symGlobal && !sym.isFunc))
	case *ast.IndexExpr:
		assignable = true
	case *ast.SelectorExpr:
		// A read-only field of a host global (res.Settings) is a reference:
		// res.Settings.Lives = 3 writes through it, with no write-back.
		if imp := fs.importOf(x.X); imp != nil {
			sym := fs.c.importMember(imp, x.Sel)
			assignable = sym != nil && sym.kind == symImport && !sym.isFunc
			break
		}
		assignable = fs.namespaceOf(x) == "" && !fs.readOnlySelector(x)
	}
	if !assignable {
		return target{obj: fs.reg(x)}, true
	}
	parent, ok := fs.resolveTarget(x)
	if !ok {
		return target{}, false
	}
	obj := fs.alloc()
	if parent.kind == targetField {
		// An intermediate dot step creates a missing dict: d.a.b = 1.
		fs.emit(abc(opGetFieldInit, obj, parent.obj, parent.key))
	} else {
		fs.load(parent, obj)
	}
	return target{obj: obj, parent: &parent}, true
}

// load reads target t into register dst.
func (fs *funcState) load(t target, dst int) {
	switch t.kind {
	case targetSym:
		fs.loadSym(t.sym, dst)
	case targetIndex:
		fs.emit(abc(opGetIndex, dst, t.obj, t.key))
	case targetField:
		fs.emit(abc(opGetField, dst, t.obj, t.key))
	}
}

// loadSym reads a variable into dst.
func (fs *funcState) loadSym(sym *symbol, dst int) {
	switch sym.kind {
	case symLocal:
		switch {
		case sym.boxed:
			fs.emit(abc(opGetCell, dst, sym.reg, 0))
		case sym.reg != dst:
			fs.emit(abc(opMove, dst, sym.reg, 0))
		}
	case symUpval:
		fs.emit(abc(opGetUpval, dst, sym.upval, 0))
	case symGlobal:
		fs.refs[sym.global] = true
		fs.emit(abx(opGetGlobal, dst, sym.global))
	case symImport:
		fs.emit(abx(opGetImport, dst, sym.global))
	}
}

// store writes register src to t.
func (fs *funcState) store(t target, src int) {
	switch t.kind {
	case targetBlank:
	case targetSym:
		switch t.sym.kind {
		case symLocal:
			switch {
			case t.sym.boxed:
				fs.emit(abc(opSetCell, t.sym.reg, src, 0))
			case t.sym.reg != src:
				fs.emit(abc(opMove, t.sym.reg, src, 0))
			}
		case symUpval:
			fs.emit(abc(opSetUpval, src, t.sym.upval, 0))
		case symGlobal:
			fs.emit(abx(opSetGlobal, src, t.sym.global))
		case symImport:
			fs.emit(abx(opSetImport, src, t.sym.global))
		}
	case targetIndex:
		fs.emit(abc(opSetIndex, t.obj, t.key, src))
		fs.writeBack(t)
	case targetField:
		fs.emit(abc(opSetField, t.obj, src, t.key))
		fs.writeBack(t)
	}
}

// writeBack stores a changed inline container back where it came from.
func (fs *funcState) writeBack(t target) {
	if t.parent == nil {
		return
	}
	j := fs.emitJump(opJmpIfRef, t.obj)
	fs.store(*t.parent, t.obj)
	fs.patchJump(j, fs.here())
}

// exprTo compiles e straight into the target's register when it is a
// plain local, else through a temporary.
func (fs *funcState) exprTo(t target, e ast.Expr) {
	if t.isPlainLocal() {
		fs.expr(e, t.sym.reg)
		return
	}
	mark := fs.freeReg
	r := fs.alloc()
	fs.expr(e, r)
	fs.store(t, r)
	fs.freeReg = mark
}

// namespaceOf returns ns when sel is ns.Name for a host namespace whose
// first part no script name shadows, else "". Namespaces nest, so for
// comp.Transform it returns "comp.gfx".
func (fs *funcState) namespaceOf(sel *ast.SelectorExpr) string {
	if fs.c.env == nil {
		return ""
	}
	switch x := sel.X.(type) {
	case *ast.Ident:
		if sym := fs.lookup(x.Name); sym != nil {
			if sym.kind == symNamespace {
				sym.pkg.used = true
				return sym.ns
			}
			return ""
		}
		if fs.c.env.namespaces[x.Name] {
			return x.Name
		}
	case *ast.SelectorExpr:
		if outer := fs.namespaceOf(x); outer != "" {
			if ns := outer + "." + x.Sel.Name; fs.c.env.namespaces[ns] {
				return ns
			}
		}
	}
	return ""
}

// member splits a field selector into the object and the field name: x and
// "f" for x.f, and x and "g.N" for x.g.N when g is a reserved group, so
// e.mylib.Health is one field access. It reports an error, and false, for
// a group used as a value. Whether the name exists is the type checker's
// business where the receiver's type is known, and the VM's otherwise:
// on a dict, any name is an entry.
func (fs *funcState) member(sel *ast.SelectorExpr) (obj ast.Expr, name string, ok bool) {
	obj, name = sel.X, sel.Sel.Name
	if id, isIdent := sel.X.(*ast.Ident); isIdent && fs.c.isGroup(id.Name) && fs.lookup(id.Name) == nil && fs.namespaceOf(sel) == "" {
		fs.c.d.errorf(id.Pos(), "undefined: %s%s", id.Name, fs.c.rootHint(id.Name+"."+name))
		return nil, "", false
	}
	if inner, isSel := ast.Unparen(sel.X).(*ast.SelectorExpr); isSel && fs.c.isGroup(inner.Sel.Name) && fs.namespaceOf(inner) == "" {
		obj, name = inner.X, inner.Sel.Name+"."+sel.Sel.Name
	}
	return obj, name, true
}

// readOnlyGlobalField reports whether obj.name is a read-only field (no Set)
// of a host global, such as res.Settings: the global's type is known when
// the script compiles, so the assignment is refused then rather than when
// it runs.
func (fs *funcState) readOnlyGlobalField(obj ast.Expr, name string) bool {
	id, ok := ast.Unparen(obj).(*ast.Ident)
	if !ok || fs.c.env == nil || fs.lookup(id.Name) != nil {
		return false
	}
	v, ok := fs.c.env.globals[id.Name]
	if !ok {
		return false
	}
	t, ok := HostTypeOf(v)
	if !ok {
		return false
	}
	f, ok := t.Fields[name]
	return ok && f.Set == nil
}

// readOnlySelector reports whether sel is a read-only field of a host
// global, g.f or g.grp.N, without reporting errors.
func (fs *funcState) readOnlySelector(sel *ast.SelectorExpr) bool {
	if inner, ok := ast.Unparen(sel.X).(*ast.SelectorExpr); ok && fs.c.isGroup(inner.Sel.Name) {
		return fs.readOnlyGlobalField(inner.X, inner.Sel.Name+"."+sel.Sel.Name)
	}
	return fs.readOnlyGlobalField(sel.X, sel.Sel.Name)
}
