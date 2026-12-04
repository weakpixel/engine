package goscript

import (
	"strings"
	"unsafe"
)

// The slow paths of the operators: every case the dispatch loop does not
// handle inline. They return a message instead of an error so the loop
// can attach the position.

var opSymbols = map[opcode]string{
	opAdd: "+", opSub: "-", opMul: "*", opDiv: "/", opMod: "%",
	opBitAnd: "&", opBitOr: "|", opBitXor: "^", opAndNot: "&^", opShl: "<<", opShr: ">>",
	opNeg: "-", opNot: "!", opBitNot: "^",
	opLt: "<", opLe: "<=",
}

func isInt(v Value) bool   { return v.p == unsafe.Pointer(&scalarTags[KindInt]) }
func isFloat(v Value) bool { return v.p == unsafe.Pointer(&scalarTags[KindFloat]) }
func isBool(v Value) bool  { return v.p == unsafe.Pointer(&scalarTags[KindBool]) }

func operandsMsg(op opcode, b, c Value) string {
	return "operator " + opSymbols[op] + " not defined on " + b.Kind().String() + " and " + c.Kind().String()
}

// arith computes b op c for the binary arithmetic and bit operators. Two
// ints give an int (wrapping, as in Go), two floats or an int and a float
// give a float.
func arith(op opcode, b, c Value) (Value, string) {
	if isInt(b) && isInt(c) {
		return intArith(op, b.i(), c.i())
	}
	x, okb := b.Number()
	y, okc := c.Number()
	if !okb || !okc {
		return Value{}, operandsMsg(op, b, c)
	}
	switch op {
	case opAdd:
		return Float(x + y), ""
	case opSub:
		return Float(x - y), ""
	case opMul:
		return Float(x * y), ""
	case opDiv:
		return Float(x / y), "" // division by zero gives ±Inf or NaN, as in Go
	case opMod:
		return Value{}, "operator % not defined on float"
	case opShl, opShr:
		return Value{}, "shift needs int operands, got " + b.Kind().String() + " and " + c.Kind().String()
	}
	return Value{}, "operator " + opSymbols[op] + " needs int operands, got " + b.Kind().String() + " and " + c.Kind().String()
}

func intArith(op opcode, x, y int64) (Value, string) {
	switch op {
	case opAdd:
		return Int(x + y), ""
	case opSub:
		return Int(x - y), ""
	case opMul:
		return Int(x * y), ""
	case opDiv:
		if y == 0 {
			return Value{}, "integer division by zero"
		}
		return Int(x / y), ""
	case opMod:
		if y == 0 {
			return Value{}, "integer division by zero"
		}
		return Int(x % y), ""
	case opBitAnd:
		return Int(x & y), ""
	case opBitOr:
		return Int(x | y), ""
	case opBitXor:
		return Int(x ^ y), ""
	case opAndNot:
		return Int(x &^ y), ""
	case opShl, opShr:
		if y < 0 {
			return Value{}, "negative shift count"
		}
		// Go defines shifts by 64 or more: 0, or -1 for >> of a negative.
		if op == opShl {
			return Int(x << uint64(y)), ""
		}
		return Int(x >> uint64(y)), ""
	}
	return Value{}, "unknown operator"
}

// unaryOp computes op b for -, ! and ^.
func unaryOp(op opcode, b Value) (Value, string) {
	switch {
	case op == opNeg && isInt(b):
		return Int(-b.i()), ""
	case op == opNeg && isFloat(b):
		return Float(-b.f()), ""
	case op == opNot && isBool(b):
		return Bool(b.u == 0), ""
	case op == opBitNot && isInt(b):
		return Int(^b.i()), ""
	}
	return Value{}, "operator " + opSymbols[op] + " not defined on " + b.Kind().String()
}

// less computes b < c (or b <= c when orEqual) on numbers (an int and a
// float compare as floats) and on strings (bytewise, as in Go).
func less(op opcode, b, c Value) (bool, string) {
	orEqual := op == opLe
	if x, ok := b.Number(); ok {
		if y, ok := c.Number(); ok {
			if isInt(b) && isInt(c) {
				if orEqual {
					return b.i() <= c.i(), ""
				}
				return b.i() < c.i(), ""
			}
			if orEqual {
				return x <= y, ""
			}
			return x < y, ""
		}
	}
	if b.kind() == KindString && c.kind() == KindString {
		cmp := strings.Compare(b.str(), c.str())
		return cmp < 0 || (orEqual && cmp == 0), ""
	}
	return false, "cannot compare " + b.Kind().String() + " " + opSymbols[op] + " " + c.Kind().String()
}
