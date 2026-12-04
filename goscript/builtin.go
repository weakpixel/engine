package goscript

import (
	"io"
	"math"
)

// builtinID names a builtin function of the universe scope.
type builtinID uint8

const (
	builtinLen builtinID = iota
	builtinInt
	builtinFloat
	builtinMin
	builtinMax
	builtinAbs
	builtinPrint

	numBuiltins
)

var builtinNames = [numBuiltins]string{"len", "int", "float", "min", "max", "abs", "print"}

func (b builtinID) String() string {
	if b < numBuiltins {
		return builtinNames[b]
	}
	return "builtin?"
}

// callBuiltin runs builtin id on args and returns its result count (0 or 1)
// and the result. It never allocates except in print, which formats.
func callBuiltin(id builtinID, args []Value, out io.Writer) (int, Value, string) {
	switch id {
	case builtinLen:
		if len(args) != 1 {
			return 0, Value{}, "len needs 1 argument"
		}
		if s, ok := args[0].AsString(); ok {
			return 1, Int(int64(len(s))), ""
		}
		return 0, Value{}, "invalid argument for len: " + args[0].Kind().String()
	case builtinInt:
		if len(args) != 1 {
			return 0, Value{}, "int needs 1 argument"
		}
		switch a := args[0]; a.kind() {
		case KindInt:
			return 1, a, ""
		case KindFloat:
			f := a.f()
			if math.IsNaN(f) || math.IsInf(f, 0) || f >= 1<<63 || f < -(1<<63) {
				return 0, Value{}, "int: float out of range"
			}
			return 1, Int(int64(f)), "" // truncates toward zero, like Go
		}
		return 0, Value{}, "cannot convert " + args[0].Kind().String() + " to int"
	case builtinFloat:
		if len(args) != 1 {
			return 0, Value{}, "float needs 1 argument"
		}
		if f, ok := args[0].Number(); ok {
			return 1, Float(f), ""
		}
		return 0, Value{}, "cannot convert " + args[0].Kind().String() + " to float"
	case builtinMin, builtinMax:
		return minMax(id, args)
	case builtinAbs:
		if len(args) != 1 {
			return 0, Value{}, "abs needs 1 argument"
		}
		switch a := args[0]; a.kind() {
		case KindInt:
			if a.i() < 0 {
				return 1, Int(-a.i()), ""
			}
			return 1, a, ""
		case KindFloat:
			return 1, Float(math.Abs(a.f())), ""
		}
		return 0, Value{}, "invalid argument for abs: " + args[0].Kind().String()
	case builtinPrint:
		for i, a := range args {
			if i > 0 {
				io.WriteString(out, " ")
			}
			io.WriteString(out, a.String())
		}
		io.WriteString(out, "\n")
		return 0, Value{}, ""
	}
	return 0, Value{}, "unknown builtin"
}

// minMax implements min and max over ints and floats: all ints give an int,
// any float gives a float, like Go's builtins on untyped constants.
func minMax(id builtinID, args []Value) (int, Value, string) {
	if len(args) == 0 {
		return 0, Value{}, id.String() + " needs at least 1 argument"
	}
	allInt := true
	for _, a := range args {
		switch a.kind() {
		case KindInt:
		case KindFloat:
			allInt = false
		default:
			return 0, Value{}, "invalid argument for " + id.String() + ": " + a.Kind().String()
		}
	}
	if allInt {
		best := args[0].i()
		for _, a := range args[1:] {
			if (id == builtinMin) == (a.i() < best) {
				best = a.i()
			}
		}
		return 1, Int(best), ""
	}
	best, _ := args[0].Number()
	for _, a := range args[1:] {
		x, _ := a.Number()
		if id == builtinMin {
			best = math.Min(best, x)
		} else {
			best = math.Max(best, x)
		}
	}
	return 1, Float(best), ""
}
