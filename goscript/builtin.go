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
	builtinAppend
	builtinDelete
	builtinString
	builtinPanic
	builtinMaybe

	numBuiltins
)

type builtinSpec struct {
	name      string
	signature string
	doc       string
}

type collectionSpec struct {
	name string
	doc  string
	gs   string
}

// collectionSpecs supplies the generated .gs collection reference. The
// generator looks up this declaration by name, so keep its name and entries.
var collectionSpecs = [...]collectionSpec{
	{
		"The `list` type",
		"Write a list literal as `list{...}`. Lists can hold values of different kinds. Use an integer index to read or replace an item, `append` to add items, and `len` to get the item count. A `range` loop gives each item's index and value. A slice such as `items[1:3]` creates a list containing the selected items.",
		"items := list{\"one\", 2}\nitems[1] = 3\nitems = append(items, \"four\")\nfor i, item := range items {\n\tprint(i, item)\n}",
	},
	{
		"The `dict` type",
		"Write a dictionary literal as `dict{key: value, ...}`. Read or set an item with `values[key]`; a missing key returns `nil`. Use `value, ok := values[key]` when you need to tell whether a key is present, and `delete(values, key)` to remove one. A key that is an identifier also reads and writes like a field, `values.red`; assigning through such a path creates the dictionaries missing on the way, and `maybe(values.a.b)` gives nil instead of failing when a step is missing. A `range` loop gives each key and value. Nil and NaN cannot be dictionary keys.",
		`scores := dict{"red": 2, "blue": 1}
scores["red"]++
score, ok := scores["green"]
if !ok {
	score = 0
}
delete(scores, "blue")
for key, value := range scores {
	print(key, value)
}
print(score)`,
	},
}

var builtinSpecs = [numBuiltins]builtinSpec{
	{"len", "len(value) int", "Returns the byte length of a string or the number of items in a list or dict. A nil list or dict has length zero."},
	{"int", "int(value) int", "Converts an int or float to int. Float conversion truncates toward zero and errors when the value is outside the int64 range."},
	{"float", "float(value) float", "Converts an int or float to float."},
	{"min", "min(value, values...) number", "Returns the smallest of one or more int or float values. The result is an int when every argument is an int, and a float otherwise."},
	{"max", "max(value, values...) number", "Returns the largest of one or more int or float values. The result is an int when every argument is an int, and a float otherwise."},
	{"abs", "abs(value) number", "Returns the absolute value of an int or float. The result keeps the input kind."},
	{"print", "print(values...)", "Writes the values separated by spaces and a newline to the script output."},
	{"append", "append(list, values...) list", "Appends values to a list and returns that list. Appending to nil creates a list."},
	{"delete", "delete(dict, key)", "Removes key from a dict. Deleting a missing key or from a nil dict does nothing."},
	{"string", "string(value) string", "Returns a string unchanged or formats another value using its script representation."},
	{"panic", "panic(value)", "Stops the current script call with a runtime error containing the formatted value."},
	{"maybe", "maybe(x.a.b[k].c) any", "Reads a chain of fields and indexes and returns nil when any step before the last is nil, instead of failing: a missing dict entry, an absent component, a nil field. Wrong types, indexes out of range and stale entities still fail."},
}

func (b builtinID) String() string {
	if b < numBuiltins {
		return builtinSpecs[b].name
	}
	return "builtin?"
}

// callBuiltin runs builtin id on args and returns its result count (0 or 1)
// and the result. Only print and string (which format), append past a
// list's capacity and delete-free dict growth allocate.
func callBuiltin(id builtinID, args []Value, out io.Writer) (int, Value, string) {
	switch id {
	case builtinLen:
		if len(args) != 1 {
			return 0, Value{}, "len needs 1 argument"
		}
		switch a := args[0]; a.kind() {
		case KindString:
			return 1, Int(int64(a.u)), ""
		case KindList:
			return 1, Int(int64(len(a.list().items))), ""
		case KindDict:
			return 1, Int(int64(a.dict().Len())), ""
		case KindNil:
			return 1, Int(0), "" // a nil list or dict is empty, as in Go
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
	case builtinAppend:
		if len(args) == 0 {
			return 0, Value{}, "append needs a list"
		}
		var l *List
		switch a := args[0]; a.kind() {
		case KindList:
			l = a.list()
		case KindNil:
			l = &List{} // append to nil makes a list, as in Go
		default:
			return 0, Value{}, "first argument to append must be a list, got " + a.Kind().String()
		}
		l.items = append(l.items, args[1:]...)
		return 1, l.Value(), ""
	case builtinDelete:
		if len(args) != 2 {
			return 0, Value{}, "delete needs 2 arguments"
		}
		switch a := args[0]; a.kind() {
		case KindDict:
			a.dict().Delete(args[1])
		case KindNil:
		default:
			return 0, Value{}, "first argument to delete must be a dict, got " + a.Kind().String()
		}
		return 0, Value{}, ""
	case builtinString:
		if len(args) != 1 {
			return 0, Value{}, "string needs 1 argument"
		}
		if args[0].kind() == KindString {
			return 1, args[0], ""
		}
		return 1, String(args[0].String()), ""
	case builtinPanic:
		if len(args) != 1 {
			return 0, Value{}, "panic needs 1 argument"
		}
		return 0, Value{}, "panic: " + args[0].String()
	case builtinMaybe:
		// A call the compiler could not see (f := maybe; f(x)): the
		// argument is already evaluated, so it is the result.
		if len(args) != 1 {
			return 0, Value{}, "maybe needs 1 argument"
		}
		return 1, args[0], ""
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
