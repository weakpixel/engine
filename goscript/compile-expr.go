package goscript

import (
	"go/ast"
	"go/token"
)

// constOf folds e when it is a constant expression.
func (fs *funcState) constOf(e ast.Expr) (Value, bool) {
	ce := constEval{d: fs.c.d, iota: -1}
	c, ok := ce.value(e, fs.sc)
	if !ok {
		return Value{}, false
	}
	v, msg := constToValue(c)
	if msg != "" {
		fs.c.d.errorf(e.Pos(), "%s", msg)
		return Value{}, false
	}
	return v, true
}

func (fs *funcState) loadConst(dst int, v Value) {
	switch v.kind() {
	case KindNil:
		fs.emit(abc(opLoadNil, dst, 0, 0))
	case KindBool:
		fs.emit(abc(opLoadBool, dst, int(v.u), 0))
	default:
		fs.emit(abx(opLoadK, dst, fs.constIndex(v)))
	}
}

// expr compiles e and leaves its value in register dst. It may use
// registers from freeReg on as temporaries and releases them.
func (fs *funcState) expr(e ast.Expr, dst int) {
	fs.setPos(e.Pos())
	if v, ok := fs.constOf(e); ok {
		fs.loadConst(dst, v)
		return
	}
	mark := fs.freeReg
	defer func() { fs.freeReg = mark }()
	switch e := e.(type) {
	case *ast.ParenExpr:
		fs.expr(e.X, dst)
	case *ast.Ident:
		fs.ident(e, dst)
	case *ast.UnaryExpr:
		fs.unary(e, dst)
	case *ast.BinaryExpr:
		if e.Op == token.LAND || e.Op == token.LOR {
			fs.logical(e, dst)
			return
		}
		fs.binary(e, dst)
	case *ast.CallExpr:
		base := fs.call(e, 1)
		if dst != base {
			fs.emit(abc(opMove, dst, base, 0))
		}
	case *ast.FuncLit:
		fs.funcLit(e, dst)
	case *ast.CompositeLit:
		fs.compositeLit(e, dst)
	case *ast.IndexExpr:
		obj := fs.reg(e.X)
		key := fs.rk(e.Index)
		fs.setPos(e.Lbrack)
		fs.emit(abc(opGetIndex, dst, obj, key))
	case *ast.SliceExpr:
		fs.sliceExpr(e, dst)
	case *ast.SelectorExpr:
		fs.selector(e, dst)
	case *ast.TypeAssertExpr:
		fs.expr(e.X, dst)
		fs.setPos(e.Lparen)
		fs.emit(abx(opAssert, dst, fs.assertIndex(e.Type)))
	case *ast.BasicLit:
		// constOf handles every valid literal; this one had an error,
		// already reported.
	default:
		fs.c.d.errorf(e.Pos(), "unsupported expression %s", exprString(e))
	}
}

func (fs *funcState) ident(id *ast.Ident, dst int) {
	if id.Name == "_" {
		fs.c.d.errorf(id.Pos(), "cannot use _ as value")
		return
	}
	sym := fs.lookup(id.Name)
	if sym == nil {
		if env := fs.c.env; env != nil {
			if f := env.funcs[id.Name]; f != nil {
				fs.emit(abx(opLoadK, dst, fs.constIndex(funcValue(f))))
				return
			}
			if t := env.types[id.Name]; t != nil {
				fs.emit(abx(opLoadK, dst, fs.constIndex(typeValue(t))))
				return
			}
			if v, ok := env.globals[id.Name]; ok {
				fs.loadConst(dst, v)
				return
			}
			if env.namespaces[id.Name] {
				fs.c.d.errorf(id.Pos(), "use of namespace %s without a member", id.Name)
				return
			}
		}
		fs.c.d.errorf(id.Pos(), "undefined: %s%s", id.Name, fs.c.rootHint(id.Name))
		return
	}
	switch sym.kind {
	case symLocal, symUpval, symGlobal:
		fs.loadSym(sym, dst)
	case symNil:
		fs.emit(abc(opLoadNil, dst, 0, 0))
	case symBuiltin:
		fs.emit(abx(opLoadK, dst, fs.constIndex(builtinValue(sym.builtin))))
	case symType:
		fs.c.d.errorf(id.Pos(), "%s is a type, not a value", id.Name)
	case symPackage:
		sym.pkg.used = true
		fs.c.d.errorf(id.Pos(), "use of package %s without selector", id.Name)
	case symNamespace:
		sym.pkg.used = true
		fs.c.d.errorf(id.Pos(), "use of namespace %s without a member", id.Name)
	case symConst:
		// A const whose value failed to resolve; the error is reported.
	}
}

// selector compiles ns.Name (a host function, type or global; ns may be
// nested, as in comp.Transform) or x.f (a field).
func (fs *funcState) selector(e *ast.SelectorExpr, dst int) {
	if sym, ok := fs.importSel(e); ok {
		if sym != nil && sym.kind == symImport {
			fs.loadSym(sym, dst)
		}
		return
	}
	if ns := fs.namespaceOf(e); ns != "" {
		full := ns + "." + e.Sel.Name
		if t := fs.c.env.types[full]; t != nil {
			fs.emit(abx(opLoadK, dst, fs.constIndex(typeValue(t))))
			return
		}
		if v, ok := fs.c.env.globals[full]; ok {
			fs.loadConst(dst, v)
			return
		}
		f := fs.c.env.funcs[full]
		if f == nil && fs.c.env.namespaces[full] {
			fs.c.d.errorf(e.Sel.Pos(), "use of namespace %s without a member", full)
			return
		}
		if f == nil {
			fs.c.d.errorf(e.Sel.Pos(), "undefined: %s", full)
			return
		}
		fs.emit(abx(opLoadK, dst, fs.constIndex(funcValue(f))))
		return
	}
	if t := fs.hostTypeNamed(e.X); t != nil && !fs.typeSelectable(t, e.Sel) {
		return
	}
	obj, name, ok := fs.member(e)
	if !ok {
		return
	}
	r := fs.reg(obj)
	fs.setPos(e.Sel.Pos())
	fs.emit(abc(opGetField, dst, r, fs.nameRef(name)))
}

// hostTypeNamed returns the host type x names (comp.Transform), or nil
// when x is not a type name.
func (fs *funcState) hostTypeNamed(x ast.Expr) *Type {
	sel, ok := ast.Unparen(x).(*ast.SelectorExpr)
	if !ok {
		if id, isIdent := ast.Unparen(x).(*ast.Ident); isIdent && fs.c.env != nil && fs.lookup(id.Name) == nil {
			return fs.c.env.types[id.Name]
		}
		return nil
	}
	if ns := fs.namespaceOf(sel); ns != "" {
		return fs.c.env.types[ns+"."+sel.Sel.Name]
	}
	return nil
}

// typeSelectable reports whether T.name is allowed on the type t (see
// Type.TypeSelect), reporting a compile error when it is not.
func (fs *funcState) typeSelectable(t *Type, name *ast.Ident) bool {
	if t.TypeSelect == nil {
		fs.c.d.errorf(name.Pos(), "type %s has no field %s", t.Name, name.Name)
		return false
	}
	if _, ok := t.Fields[name.Name]; !ok {
		fs.c.d.errorf(name.Pos(), "type %s has no field %s", t.Name, name.Name)
		return false
	}
	return true
}

// rk returns an RK operand for e: a constant index (from rkConst on) for a
// small constant, the register of a local, or a temporary holding e.
func (fs *funcState) rk(e ast.Expr) int {
	if v, ok := fs.constOf(e); ok && v.kind() != KindNil {
		if i := fs.constIndex(v); i < 256-rkConst {
			return rkConst + i
		}
	}
	return fs.reg(e)
}

// reg returns a register holding e: a plain local's own register, or a
// temporary.
func (fs *funcState) reg(e ast.Expr) int {
	if id, ok := ast.Unparen(e).(*ast.Ident); ok {
		if sym := fs.lookup(id.Name); sym != nil && sym.kind == symLocal && !sym.boxed {
			return sym.reg
		}
	}
	return fs.exprNew(e)
}

// exprNew compiles e into a newly allocated register and returns it. A
// call's results land in its base register, so a call needs no extra
// register and no move.
func (fs *funcState) exprNew(e ast.Expr) int {
	if call, ok := ast.Unparen(e).(*ast.CallExpr); ok {
		if _, isConst := fs.constOf(e); !isConst {
			fs.setPos(e.Pos())
			return fs.call(call, 1)
		}
	}
	r := fs.alloc()
	fs.expr(e, r)
	return r
}

var arithOps = map[token.Token]opcode{
	token.ADD: opAdd, token.SUB: opSub, token.MUL: opMul, token.QUO: opDiv, token.REM: opMod,
	token.AND: opBitAnd, token.OR: opBitOr, token.XOR: opBitXor, token.AND_NOT: opAndNot,
	token.SHL: opShl, token.SHR: opShr,
	token.ADD_ASSIGN: opAdd, token.SUB_ASSIGN: opSub, token.MUL_ASSIGN: opMul, token.QUO_ASSIGN: opDiv,
	token.REM_ASSIGN: opMod, token.AND_ASSIGN: opBitAnd, token.OR_ASSIGN: opBitOr, token.XOR_ASSIGN: opBitXor,
	token.AND_NOT_ASSIGN: opAndNot, token.SHL_ASSIGN: opShl, token.SHR_ASSIGN: opShr,
}

func (fs *funcState) binary(e *ast.BinaryExpr, dst int) {
	b := fs.rk(e.X)
	c := fs.rk(e.Y)
	fs.setPos(e.OpPos)
	if op, ok := arithOps[e.Op]; ok {
		fs.emit(abc(op, dst, b, c))
		return
	}
	switch e.Op {
	case token.EQL:
		fs.emit(abc(opEq, dst, b, c))
	case token.NEQ:
		fs.emit(abc(opNe, dst, b, c))
	case token.LSS:
		fs.emit(abc(opLt, dst, b, c))
	case token.LEQ:
		fs.emit(abc(opLe, dst, b, c))
	case token.GTR: // a > b is b < a
		fs.emit(abc(opLt, dst, c, b))
	case token.GEQ:
		fs.emit(abc(opLe, dst, c, b))
	default:
		fs.c.d.errorf(e.OpPos, "unsupported operator %s", e.Op)
	}
}

func (fs *funcState) unary(e *ast.UnaryExpr, dst int) {
	var op opcode
	switch e.Op {
	case token.ADD:
		// +x is x; the runtime does not check that x is a number.
		fs.expr(e.X, dst)
		return
	case token.AND:
		// &T{...} is T{...}: struct values are references already.
		if lit, ok := ast.Unparen(e.X).(*ast.CompositeLit); ok {
			fs.compositeLit(lit, dst)
			return
		}
		fs.c.d.errorf(e.Pos(), "& is only allowed on a struct literal")
		return
	case token.SUB:
		op = opNeg
	case token.NOT:
		op = opNot
	case token.XOR:
		op = opBitNot
	default:
		fs.c.d.errorf(e.Pos(), "unsupported operator %s", e.Op)
		return
	}
	src := fs.reg(e.X)
	fs.setPos(e.Pos())
	fs.emit(abc(op, dst, src, 0))
}

// logical compiles && and || with short-circuit evaluation. It works in a
// temporary and moves the result: dst may be a local that e reads, and
// writing the left operand into it early would change what the right
// operand sees.
func (fs *funcState) logical(e *ast.BinaryExpr, dst int) {
	t := fs.alloc()
	fs.expr(e.X, t)
	jumpOp := opJmpIfNot // a && b: skip b when a is false
	if e.Op == token.LOR {
		jumpOp = opJmpIf
	}
	fs.setPos(e.OpPos)
	j := fs.emitJump(jumpOp, t)
	fs.expr(e.Y, t)
	fs.setPos(e.Y.Pos())
	fs.emit(abc(opCheckBool, t, 0, 0))
	fs.patchJump(j, fs.here())
	fs.emit(abc(opMove, dst, t, 0))
}

// call compiles a call and returns its base register: the callee went
// there, and the results land there. want is the number of results to keep
// (exactly), resultsVar or resultsDiscard. freeReg is left at base+1, so
// the caller decides how many result registers to keep.
//
// A method call x.M(args) loads the method and the receiver x into base
// and base+1, so the receiver is argument 0.
func (fs *funcState) call(e *ast.CallExpr, want int) int {
	if fs.isBuiltin(e.Fun, builtinMaybe) {
		return fs.maybe(e, want)
	}
	base := fs.alloc()
	nargs := len(e.Args)
	if sel, ok := ast.Unparen(e.Fun).(*ast.SelectorExpr); ok && fs.isMethodCall(sel) {
		fs.alloc() // base+1: the receiver
		obj := fs.reg(sel.X)
		fs.setPos(sel.Sel.Pos())
		fs.emit(abc(opMethod, base, obj, fs.nameRef(sel.Sel.Name)))
		fs.freeReg = base + 2
		nargs++
	} else {
		fs.expr(e.Fun, base)
		fs.noteHostConsts(e)
	}
	var inner *ast.CallExpr
	if len(e.Args) == 1 && !e.Ellipsis.IsValid() {
		inner, _ = ast.Unparen(e.Args[0]).(*ast.CallExpr)
		if inner != nil && fs.isBuiltin(inner.Fun, builtinMaybe) {
			inner = nil // one value, not a variable count
		}
	}
	switch {
	case inner != nil:
		// f(g()): pass all of g's results, as Go does for a multi-value
		// g. The count is only known at run time.
		fs.call(inner, resultsVar)
		nargs = argsVar
	default:
		last := -1
		for _, arg := range e.Args {
			last = fs.exprNew(arg)
		}
		if e.Ellipsis.IsValid() && last >= 0 {
			// f(xs...): spread the list over the registers from last
			// on; the count is only known at run time.
			fs.setPos(e.Ellipsis)
			fs.emit(abc(opUnpack, last, 0, 0))
			nargs = argsVar
		} else if nargs >= argsVar-1 {
			fs.c.d.errorf(e.Pos(), "too many arguments")
		}
	}
	fs.setPos(e.Lparen)
	fs.emit(abc(opCall, base, nargs, want))
	fs.freeReg = base + 1
	return base
}

// isMethodCall reports whether calling sel needs a receiver: a method name
// of some struct or host type, not a namespace member or a field holding a
// function.
func (fs *funcState) isMethodCall(sel *ast.SelectorExpr) bool {
	if fs.namespaceOf(sel) != "" || fs.importOf(sel.X) != nil {
		return false
	}
	return fs.c.methodNames[sel.Sel.Name]
}

// funcLit compiles a function literal into a closure in dst.
func (fs *funcState) funcLit(e *ast.FuncLit, dst int) {
	child := newFuncState(fs.c, "func", nil)
	child.sc.parent = fs.sc
	child.parent = fs
	child.refs = fs.refs
	child.p.name = fs.p.name + ".func" + itoaInt(len(fs.p.protos)+1)
	child.captured = fs.captured
	for id := range findCaptures(e.Type.Params, nil, e.Body) {
		child.captured[id] = true
	}
	outer := fs.c.funcPos
	fs.c.funcPos = e.Pos()
	child.setPos(e.Pos())
	child.body(e.Type, e.Body)
	fs.c.funcPos = outer
	idx := len(fs.p.protos)
	fs.p.protos = append(fs.p.protos, child.p)
	fs.setPos(e.Pos())
	fs.emit(abx(opClosure, dst, idx))
}

// compositeLit compiles list{...}, dict{k: v} and T{...}.
func (fs *funcState) compositeLit(e *ast.CompositeLit, dst int) {
	if t := fs.hostTypeOf(e.Type); t != nil {
		fs.hostLit(e, t, dst)
		return
	}
	id, ok := e.Type.(*ast.Ident)
	if !ok {
		fs.badLitType(e.Type)
		return
	}
	switch {
	case id.Name == "list" && fs.lookup("list") == nil:
		fs.listLit(e, dst)
	case id.Name == "dict" && fs.lookup("dict") == nil:
		fs.dictLit(e, dst)
	default:
		sym := fs.lookup(id.Name)
		if sym == nil && fs.c.rootHint(id.Name) != "" {
			fs.c.d.errorf(id.Pos(), "undefined: %s%s", id.Name, fs.c.rootHint(id.Name))
			return
		}
		if sym == nil || sym.kind != symType {
			fs.c.d.errorf(id.Pos(), "%s is not a struct type (use list{...} or dict{...})", id.Name)
			return
		}
		fs.structLit(e, sym.st, dst)
	}
}

// badLitType reports a selector literal type that names no host type:
// undefined in a host namespace, the old g.N of a type now under a root,
// or a field.
func (fs *funcState) badLitType(t ast.Expr) {
	sel, _ := t.(*ast.SelectorExpr)
	if sel != nil && fs.importOf(sel.X) != nil {
		fs.c.importType(fs.importOf(sel.X), sel.Sel)
		return
	}
	if sel != nil && fs.c.env != nil {
		if ns := fs.namespaceOf(sel); ns != "" {
			fs.c.d.errorf(t.Pos(), "undefined: %s.%s", ns, sel.Sel.Name)
			return
		}
		if id, isIdent := sel.X.(*ast.Ident); isIdent && fs.c.isGroup(id.Name) && fs.lookup(id.Name) == nil {
			fs.c.d.errorf(t.Pos(), "undefined: %s%s", id.Name, fs.c.rootHint(id.Name+"."+sel.Sel.Name))
			return
		}
	}
	fs.c.d.errorf(t.Pos(), "%s is not a struct type", exprString(t))
}

// hostTypeOf returns the host type that t names (T, ns.T or a.b.T), or nil.
func (fs *funcState) hostTypeOf(t ast.Expr) *Type {
	env := fs.c.env
	if env == nil {
		return nil
	}
	switch t := t.(type) {
	case *ast.Ident:
		if fs.lookup(t.Name) == nil {
			return env.types[t.Name]
		}
	case *ast.SelectorExpr:
		if ns := fs.namespaceOf(t); ns != "" {
			return env.types[ns+"."+t.Sel.Name]
		}
	}
	return nil
}

// hostLit compiles T{A: x, B: y} for a host type: a call of the type's New
// hook with the names and values, alternating.
func (fs *funcState) hostLit(e *ast.CompositeLit, t *Type, dst int) {
	if t.newFunc == nil {
		fs.c.d.errorf(e.Type.Pos(), "cannot make a %s with a literal", t.Name)
		return
	}
	fs.callHostNew(t, dst, e)
}

// callHostNew puts the value that t's New hook makes from the fields of
// the literal e into dst; a nil e has no fields.
func (fs *funcState) callHostNew(t *Type, dst int, e *ast.CompositeLit) {
	mark := fs.freeReg
	base := fs.alloc()
	fs.emit(abx(opLoadK, base, fs.constIndex(funcValue(t.newFunc))))
	if e != nil {
		fs.hostLitFields(e, t)
		if fs.freeReg-base-1 >= argsVar {
			fs.c.d.errorf(e.Pos(), "too many fields in a %s literal", t.Name)
		}
		fs.setPos(e.Lbrace)
	}
	fs.emit(abc(opCall, base, fs.freeReg-base-1, 1))
	if base != dst {
		fs.emit(abc(opMove, dst, base, 0))
	}
	fs.freeReg = mark
}

// hostLitFields puts the names and values of e's fields, alternating, into
// the next free registers.
func (fs *funcState) hostLitFields(e *ast.CompositeLit, t *Type) {
	for _, el := range e.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			fs.c.d.errorf(el.Pos(), "a %s literal needs field names", t.Name)
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			fs.c.d.errorf(kv.Key.Pos(), "field name must be an identifier")
			continue
		}
		if _, ok := t.Fields[key.Name]; !ok {
			fs.c.d.errorf(key.Pos(), "unknown field %s in %s", key.Name, t.Name)
			continue
		}
		fs.loadConst(fs.alloc(), String(key.Name))
		fs.expr(kv.Value, fs.alloc())
	}
}

// listChunk is how many items one opListAppend takes from registers.
const listChunk = 32

func (fs *funcState) listLit(e *ast.CompositeLit, dst int) {
	fs.emit(abc(opNewList, dst, min(len(e.Elts), 255), 0))
	for start := 0; start < len(e.Elts); start += listChunk {
		mark := fs.freeReg
		first := fs.freeReg
		chunk := e.Elts[start:min(start+listChunk, len(e.Elts))]
		for _, el := range chunk {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				fs.c.d.errorf(kv.Pos(), "list literal elements have no keys")
				continue
			}
			fs.expr(el, fs.alloc())
		}
		fs.setPos(e.Lbrace)
		fs.emit(abc(opListAppend, dst, first, len(chunk)))
		fs.freeReg = mark
	}
}

func (fs *funcState) dictLit(e *ast.CompositeLit, dst int) {
	fs.emit(abc(opNewDict, dst, 0, 0))
	for _, el := range e.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			fs.c.d.errorf(el.Pos(), "dict literal elements need a key: dict{key: value}")
			continue
		}
		mark := fs.freeReg
		k := fs.rk(kv.Key)
		v := fs.rk(kv.Value)
		fs.setPos(kv.Colon)
		fs.emit(abc(opSetIndex, dst, k, v))
		fs.freeReg = mark
	}
}

func (fs *funcState) structLit(e *ast.CompositeLit, st *structType, dst int) {
	fs.emit(abx(opNewStruct, dst, fs.structIndex(st)))
	keyed := len(e.Elts) > 0
	for _, el := range e.Elts {
		if _, ok := el.(*ast.KeyValueExpr); !ok {
			keyed = false
		}
	}
	if !keyed && len(e.Elts) > 0 && len(e.Elts) != len(st.fields) {
		fs.c.d.errorf(e.Pos(), "too few values in struct literal of type %s (or mix of keyed and positional values)", st.name)
		return
	}
	for i, el := range e.Elts {
		var name string
		var val ast.Expr
		if kv, ok := el.(*ast.KeyValueExpr); ok && keyed {
			key, ok := kv.Key.(*ast.Ident)
			if !ok || slotOf(st, key.Name) < 0 {
				fs.c.d.errorf(kv.Key.Pos(), "unknown field %s in struct literal of type %s", exprString(kv.Key), st.name)
				continue
			}
			name, val = key.Name, kv.Value
		} else {
			name, val = st.fields[i].name, el
		}
		mark := fs.freeReg
		v := fs.rk(val)
		fs.setPos(val.Pos())
		fs.emit(abc(opSetField, dst, v, fs.nameRef(name)))
		fs.freeReg = mark
	}
}

func slotOf(st *structType, name string) int {
	for i, f := range st.fields {
		if f.name == name {
			return i
		}
	}
	return -1
}

// sliceExpr compiles x[lo:hi] with two consecutive registers for the
// bounds (nil when omitted).
func (fs *funcState) sliceExpr(e *ast.SliceExpr, dst int) {
	if e.Slice3 {
		fs.c.d.errorf(e.Pos(), "3-index slices are not supported")
		return
	}
	obj := fs.reg(e.X)
	bounds := fs.alloc()
	fs.alloc()
	for i, b := range []ast.Expr{e.Low, e.High} {
		if b == nil {
			fs.emit(abc(opLoadNil, bounds+i, 0, 0))
		} else {
			fs.expr(b, bounds+i)
		}
	}
	fs.setPos(e.Lbrack)
	fs.emit(abc(opSlice, dst, obj, bounds))
}

// assertIndex returns the annotation index of the type of x.(T).
func (fs *funcState) assertIndex(t ast.Expr) int {
	ann := fs.c.annotation(t)
	if ann == nil {
		ann = anyAnnotation
	}
	return fs.annotIndex(ann)
}

func itoaInt(i int) string { return Int(int64(i)).String() }
