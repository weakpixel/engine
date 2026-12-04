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
	sym := fs.sc.lookup(id.Name)
	if sym == nil {
		fs.c.d.errorf(id.Pos(), "undefined: %s", id.Name)
		return
	}
	switch sym.kind {
	case symLocal:
		if sym.reg != dst {
			fs.emit(abc(opMove, dst, sym.reg, 0))
		}
	case symGlobal:
		fs.refs[sym.global] = true
		fs.emit(abx(opGetGlobal, dst, sym.global))
	case symNil:
		fs.emit(abc(opLoadNil, dst, 0, 0))
	case symBuiltin:
		fs.emit(abx(opLoadK, dst, fs.constIndex(builtinValue(sym.builtin))))
	case symConst:
		// A const whose value failed to resolve; the error is reported.
	}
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

// reg returns a register holding e: a local's own register, or a temporary.
func (fs *funcState) reg(e ast.Expr) int {
	if id, ok := ast.Unparen(e).(*ast.Ident); ok {
		if sym := fs.sc.lookup(id.Name); sym != nil && sym.kind == symLocal {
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
func (fs *funcState) call(e *ast.CallExpr, want int) int {
	base := fs.alloc()
	fs.expr(e.Fun, base)
	nargs := len(e.Args)
	var inner *ast.CallExpr
	if nargs == 1 {
		inner, _ = ast.Unparen(e.Args[0]).(*ast.CallExpr)
	}
	if inner != nil {
		// f(g()): pass all of g's results, as Go does for a multi-value
		// g. The count is only known at run time.
		fs.call(inner, resultsVar)
		nargs = argsVar
	} else {
		for _, arg := range e.Args {
			fs.exprNew(arg)
		}
		if nargs >= argsVar {
			fs.c.d.errorf(e.Pos(), "too many arguments")
		}
	}
	fs.setPos(e.Lparen)
	fs.emit(abc(opCall, base, nargs, want))
	fs.freeReg = base + 1
	return base
}
