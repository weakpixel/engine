package goscript

import (
	"go/ast"
	"go/constant"
	"go/token"
	"math"
)

// symKind says what a name refers to.
type symKind uint8

const (
	symLocal     symKind = iota // a register of the current function
	symGlobal                   // a module global: a top-level var or func
	symConst                    // a constant, folded at compile time
	symBuiltin                  // a builtin function
	symNil                      // the predeclared nil
	symUpval                    // a captured local of an enclosing function
	symType                     // a script struct type
	symPackage                  // an import name
	symImport                   // an imported function or var: global is its import ref
	symNamespace                // an import name of a host namespace: ns is the namespace
)

// symbol is what a name resolves to.
type symbol struct {
	kind    symKind
	reg     int            // symLocal
	boxed   bool           // symLocal: a closure captures it, R[reg] holds its cell
	upval   int            // symUpval
	st      *structType    // symType
	global  int            // symGlobal; symImport: the import ref
	isFunc  bool           // symGlobal, symImport: a func declaration, not assignable
	pkg     *pkgImport     // symPackage, symNamespace
	ns      string         // symNamespace: the host namespace the name stands for
	value   constant.Value // symConst; nil while a top-level const is unresolved
	builtin builtinID      // symBuiltin

	// Top-level consts are evaluated on first use, so they may refer to
	// consts declared later. constExpr and iota describe the declaration;
	// resolving guards against cycles.
	constExpr ast.Expr
	iota      int64
	resolving bool
}

// scope is one block of names. Lookups walk out to the module scope and then
// to the universe.
type scope struct {
	parent *scope
	names  map[string]*symbol
	// fn is the function whose block this is (nil for the module scope),
	// so a lookup can tell when it leaves a function literal.
	fn *funcState
}

func newScope(parent *scope) *scope {
	return &scope{parent: parent, names: map[string]*symbol{}}
}

func (s *scope) lookup(name string) *symbol {
	for ; s != nil; s = s.parent {
		if sym, ok := s.names[name]; ok {
			return sym
		}
	}
	return universe[name]
}

// universe is the outermost scope: the predeclared names.
var universe = func() map[string]*symbol {
	u := map[string]*symbol{
		"true":  {kind: symConst, value: constant.MakeBool(true)},
		"false": {kind: symConst, value: constant.MakeBool(false)},
		"nil":   {kind: symNil},
	}
	for id := range numBuiltins {
		u[id.String()] = &symbol{kind: symBuiltin, builtin: id}
	}
	return u
}()

// constEval evaluates constant expressions with go/constant, so constants
// follow Go's rules for untyped constants: arbitrary precision while folding,
// 7/2 == 3 and 7.0/2 == 3.5, constant strings concatenate.
type constEval struct {
	d *diags
	// iota is the value of iota in the const declaration being evaluated,
	// or -1 outside one.
	iota int64
}

// value returns e's constant value and true, or false when e is not
// constant. Errors in an expression that is constant (division by zero,
// overflowing shifts, mismatched operands) are reported to d.
func (ce *constEval) value(e ast.Expr, sc *scope) (constant.Value, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		v := constant.MakeFromLiteral(e.Value, e.Kind, 0)
		if e.Kind == token.CHAR {
			// A rune constant is an int, as when Go converts it to int.
			v = constant.ToInt(v)
		}
		return v, v.Kind() != constant.Unknown
	case *ast.Ident:
		if e.Name == "iota" && ce.iota >= 0 && sc.lookup("iota") == nil {
			return constant.MakeInt64(ce.iota), true
		}
		sym := sc.lookup(e.Name)
		if sym == nil || sym.kind != symConst {
			return nil, false
		}
		if sym.value == nil {
			ce.resolveTop(e, sym, sc)
		}
		return sym.value, sym.value != nil
	case *ast.ParenExpr:
		return ce.value(e.X, sc)
	case *ast.SelectorExpr:
		return importConst(e, sc)
	case *ast.UnaryExpr:
		x, ok := ce.value(e.X, sc)
		if !ok {
			return nil, false
		}
		return ce.unary(e, x)
	case *ast.BinaryExpr:
		x, ok := ce.value(e.X, sc)
		if !ok {
			return nil, false
		}
		y, ok := ce.value(e.Y, sc)
		if !ok {
			return nil, false
		}
		return ce.binary(e, x, y)
	}
	return nil, false
}

// resolveTop evaluates a top-level const on first use, in the scope of its
// declaration (the module scope) and with its own iota.
func (ce *constEval) resolveTop(at *ast.Ident, sym *symbol, sc *scope) {
	if sym.resolving {
		ce.d.errorf(at.Pos(), "initialization cycle: constant %s refers to itself", at.Name)
		sym.value = constant.MakeUnknown()
		return
	}
	sym.resolving = true
	inner := constEval{d: ce.d, iota: sym.iota}
	for sc.parent != nil {
		sc = sc.parent
	}
	v, ok := inner.value(sym.constExpr, sc)
	sym.resolving = false
	if !ok {
		if sym.value == nil {
			ce.d.errorf(sym.constExpr.Pos(), "%s is not a constant", exprString(sym.constExpr))
		}
		v = constant.MakeUnknown()
	}
	sym.value = v
}

func (ce *constEval) unary(e *ast.UnaryExpr, x constant.Value) (constant.Value, bool) {
	switch e.Op {
	case token.ADD, token.SUB:
		if !isNumeric(x) {
			ce.d.errorf(e.Pos(), "operator %s not defined on %s", e.Op, constKind(x))
			return nil, false
		}
	case token.NOT:
		if x.Kind() != constant.Bool {
			ce.d.errorf(e.Pos(), "operator ! not defined on %s", constKind(x))
			return nil, false
		}
	case token.XOR:
		if x.Kind() != constant.Int {
			ce.d.errorf(e.Pos(), "operator ^ not defined on %s", constKind(x))
			return nil, false
		}
	default:
		return nil, false
	}
	return constant.UnaryOp(e.Op, x, 0), true
}

func (ce *constEval) binary(e *ast.BinaryExpr, x, y constant.Value) (constant.Value, bool) {
	op := e.Op
	switch op {
	case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
		if !comparable(x, y, op) {
			ce.d.errorf(e.OpPos, "cannot compare %s %s %s", constKind(x), op, constKind(y))
			return nil, false
		}
		return constant.MakeBool(constant.Compare(x, op, y)), true
	case token.LAND, token.LOR:
		if x.Kind() != constant.Bool || y.Kind() != constant.Bool {
			ce.d.errorf(e.OpPos, "operator %s needs bool operands", op)
			return nil, false
		}
		return constant.BinaryOp(x, op, y), true
	case token.SHL, token.SHR:
		if x.Kind() != constant.Int || y.Kind() != constant.Int {
			ce.d.errorf(e.OpPos, "shift needs int operands")
			return nil, false
		}
		s, ok := constant.Uint64Val(y)
		if !ok || s > 1023 {
			ce.d.errorf(e.OpPos, "invalid shift count %s", y)
			return nil, false
		}
		return constant.Shift(x, op, uint(s)), true
	case token.ADD:
		if x.Kind() == constant.String && y.Kind() == constant.String {
			return constant.BinaryOp(x, op, y), true
		}
	}
	if !isNumeric(x) || !isNumeric(y) {
		ce.d.errorf(e.OpPos, "operator %s not defined on %s and %s", op, constKind(x), constKind(y))
		return nil, false
	}
	switch op {
	case token.QUO, token.REM:
		if constant.Sign(y) == 0 {
			ce.d.errorf(e.OpPos, "division by zero")
			return nil, false
		}
		if x.Kind() == constant.Int && y.Kind() == constant.Int {
			if op == token.QUO {
				op = token.QUO_ASSIGN // go/constant's integer division
			}
		} else if op == token.REM {
			ce.d.errorf(e.OpPos, "operator %% not defined on float")
			return nil, false
		}
	case token.AND, token.OR, token.XOR, token.AND_NOT:
		if x.Kind() != constant.Int || y.Kind() != constant.Int {
			ce.d.errorf(e.OpPos, "operator %s needs int operands", op)
			return nil, false
		}
	case token.ADD, token.SUB, token.MUL:
	default:
		return nil, false
	}
	return constant.BinaryOp(x, op, y), true
}

func isNumeric(v constant.Value) bool {
	return v.Kind() == constant.Int || v.Kind() == constant.Float
}

func comparable(x, y constant.Value, op token.Token) bool {
	switch {
	case isNumeric(x) && isNumeric(y):
		return true
	case x.Kind() == constant.String && y.Kind() == constant.String:
		return true
	case x.Kind() == constant.Bool && y.Kind() == constant.Bool:
		return op == token.EQL || op == token.NEQ
	}
	return false
}

func constKind(v constant.Value) string {
	switch v.Kind() {
	case constant.Bool:
		return "bool"
	case constant.String:
		return "string"
	case constant.Int:
		return "int"
	case constant.Float:
		return "float"
	}
	return "unknown"
}

// constToValue converts a folded constant to a Value: an Int constant must
// fit int64, a Float constant becomes float64.
func constToValue(v constant.Value) (Value, string) {
	switch v.Kind() {
	case constant.Bool:
		return Bool(constant.BoolVal(v)), ""
	case constant.String:
		return String(constant.StringVal(v)), ""
	case constant.Int:
		i, exact := constant.Int64Val(v)
		if !exact {
			return Value{}, "constant " + v.String() + " overflows int"
		}
		return Int(i), ""
	case constant.Float:
		f, _ := constant.Float64Val(v)
		if math.IsInf(f, 0) {
			return Value{}, "constant " + v.String() + " overflows float"
		}
		return Float(f), ""
	}
	return Value{}, "invalid constant"
}
