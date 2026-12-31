package goscript

import (
	"math"
	"strconv"
	"strings"
	"unsafe"
)

// Kind is the dynamic type of a [Value].
type Kind uint8

// The kinds of values. The zero Value is KindNil.
const (
	KindNil Kind = iota
	KindBool
	KindInt
	KindFloat
	KindString
	KindFunc
	KindList
	KindDict
	KindStruct // a script struct
	KindHost   // a value of a host-defined [Type]
	// kindBuiltin is a builtin function such as len or print. Scripts see
	// it as a function; it never leaves the package.
	kindBuiltin
	// kindCell is the box of a local that a closure captures. It lives
	// only in the register of that local and in closures' upvalues;
	// scripts never see it.
	kindCell

	numKinds
)

var kindNames = [numKinds]string{"nil", "bool", "int", "float", "string", "func", "list", "dict", "struct", "host", "func", "cell"}

// String returns the kind's name as scripts and error messages spell it.
func (k Kind) String() string {
	if k < numKinds {
		return kindNames[k]
	}
	return "Kind(" + strconv.Itoa(int(k)) + ")"
}

// Value is one script value. It is two machine words, so it is copied, stored
// in registers and passed to and from the host without allocating.
//
// Layout (why: a single NaN-boxed uint64 would hide pointers from Go's
// garbage collector, so the pointer gets its own word):
//
//   - nil: p == nil, u == 0. The zero Value is nil.
//   - bool, int, float, builtin: p points at the kind's entry of scalarTags
//     (a static sentinel, so the GC ignores it) and u holds the bits.
//   - string: p is the string's data pointer (or emptyString for ""), u the
//     length. u's top bit is clear.
//   - inline host values: p points at the type's entry of hostTags, u holds
//     the bits the host chose (a float32 vector, a packed color).
//   - heap objects (functions, lists, dicts, structs, cells, host objects):
//     p points at the object, u is heapTag | kind, plus for host objects
//     the host type's index in bits 8 to 23 and 32 bits of host data in
//     bits 24 to 55 (see Type.Ref).
//
// Kind tells them apart in this order: p == nil, p inside scalarTags, p
// inside hostTags, u's top bit; what is left is a string.
type Value struct {
	p unsafe.Pointer
	u uint64
}

// scalarTags are the sentinels of the inline kinds: &scalarTags[k] marks
// kind k. They are never read or written.
var scalarTags [numKinds]byte

// emptyString is the data pointer of "", whose own data pointer may be nil
// and would then read as nil.
var emptyString byte

const heapTag = 1 << 63

func scalar(k Kind, bits uint64) Value {
	return Value{p: unsafe.Pointer(&scalarTags[k]), u: bits}
}

// scalarKind returns the kind whose sentinel p is, and false when p is not a
// sentinel. The comparison goes through uintptr only to compute an offset;
// no pointer is made from it.
func scalarKind(p unsafe.Pointer) (Kind, bool) {
	off := uintptr(p) - uintptr(unsafe.Pointer(&scalarTags[0]))
	if off < uintptr(numKinds) {
		return Kind(off), true
	}
	return 0, false
}

// Nil returns the nil Value (the zero Value).
func Nil() Value { return Value{} }

// Bool returns a bool Value.
func Bool(b bool) Value {
	if b {
		return scalar(KindBool, 1)
	}
	return scalar(KindBool, 0)
}

// Int returns an int Value (int64, like the script type int).
func Int(i int64) Value { return scalar(KindInt, uint64(i)) }

// Float returns a float Value (float64).
func Float(f float64) Value { return scalar(KindFloat, math.Float64bits(f)) }

// String returns a string Value. It does not copy s: the Value keeps s's
// bytes alive, which is safe because Go strings are immutable.
func String(s string) Value {
	if len(s) == 0 {
		return Value{p: unsafe.Pointer(&emptyString), u: 0}
	}
	return Value{p: unsafe.Pointer(unsafe.StringData(s)), u: uint64(len(s))}
}

func builtinValue(id builtinID) Value { return scalar(kindBuiltin, uint64(id)) }

func funcValue(f *Func) Value { return Value{p: unsafe.Pointer(f), u: heapTag | uint64(KindFunc)} }

func heapValue(p unsafe.Pointer, k Kind) Value { return Value{p: p, u: heapTag | uint64(k)} }

// Kind returns v's dynamic type. Builtin functions report KindFunc.
func (v Value) Kind() Kind {
	k := v.kind()
	if k == kindBuiltin {
		return KindFunc
	}
	return k
}

// kind is Kind without folding builtins into KindFunc.
func (v Value) kind() Kind {
	if v.p == nil {
		return KindNil
	}
	if k, ok := scalarKind(v.p); ok {
		return k
	}
	if _, ok := hostTagIndex(v.p); ok {
		return KindHost
	}
	if v.u&heapTag != 0 {
		return Kind(v.u & 0xFF)
	}
	return KindString
}

// IsNil reports whether v is nil.
func (v Value) IsNil() bool { return v.p == nil }

// AsBool returns v's bool and true, or false and false when v is not a bool.
func (v Value) AsBool() (b, ok bool) {
	if v.p != unsafe.Pointer(&scalarTags[KindBool]) {
		return false, false
	}
	return v.u != 0, true
}

// AsInt returns v's int and true, or 0 and false when v is not an int. A
// float is not converted.
func (v Value) AsInt() (int64, bool) {
	if v.p != unsafe.Pointer(&scalarTags[KindInt]) {
		return 0, false
	}
	return int64(v.u), true
}

// AsFloat returns v's float and true, or 0 and false when v is not a float.
// An int is not converted; use [Value.Number] for either.
func (v Value) AsFloat() (float64, bool) {
	if v.p != unsafe.Pointer(&scalarTags[KindFloat]) {
		return 0, false
	}
	return math.Float64frombits(v.u), true
}

// Number returns v as a float64 when v is an int or a float.
func (v Value) Number() (float64, bool) {
	switch v.p {
	case unsafe.Pointer(&scalarTags[KindInt]):
		return float64(int64(v.u)), true
	case unsafe.Pointer(&scalarTags[KindFloat]):
		return math.Float64frombits(v.u), true
	}
	return 0, false
}

// AsString returns v's string and true, or "" and false when v is not a
// string. It does not copy.
func (v Value) AsString() (string, bool) {
	if v.kind() != KindString {
		return "", false
	}
	return v.str(), true
}

// str returns the string of a Value known to be a string.
func (v Value) str() string {
	if v.u == 0 {
		return ""
	}
	return unsafe.String((*byte)(v.p), int(v.u))
}

// fn returns the function of a Value known to be KindFunc.
func (v Value) fn() *Func { return (*Func)(v.p) }

// i, f return the payload of a Value known to be an int or a float.
func (v Value) i() int64   { return int64(v.u) }
func (v Value) f() float64 { return math.Float64frombits(v.u) }

// String formats v the way the script builtin print does: nil, true/false,
// Go's formatting of int64 and float64 ('g', shortest), strings as they are,
// functions as func name, lists as [a b], dicts as map[k:v], structs as
// T{F: v}, host values by their type's String. It allocates.
func (v Value) String() string {
	var b strings.Builder
	formatValue(&b, v, 0)
	return b.String()
}

// scalarString formats the kinds that have no elements.
func (v Value) scalarString() string {
	switch v.kind() {
	case KindNil:
		return "nil"
	case KindBool:
		if v.u != 0 {
			return "true"
		}
		return "false"
	case KindInt:
		return strconv.FormatInt(v.i(), 10)
	case KindFloat:
		return strconv.FormatFloat(v.f(), 'g', -1, 64)
	case KindString:
		return v.str()
	case KindFunc:
		return "func " + v.fn().Name()
	case kindBuiltin:
		return "func " + builtinID(v.u).String()
	}
	return "?"
}

// Equal reports whether a == b under the script's == operator: same kind
// and same value; an int and a float compare by numeric value, like Go's
// untyped constants; strings by content; functions by identity.
func Equal(a, b Value) bool {
	ka, kb := a.kind(), b.kind()
	if ka != kb {
		if (ka == KindInt && kb == KindFloat) || (ka == KindFloat && kb == KindInt) {
			x, _ := a.Number()
			y, _ := b.Number()
			return x == y
		}
		return false
	}
	switch ka {
	case KindNil:
		return true
	case KindFloat:
		return a.f() == b.f() // NaN != NaN, -0 == +0, as in Go
	case KindString:
		return a.u == b.u && (a.p == b.p || a.str() == b.str())
	case KindHost:
		t := hostTypeOf(a)
		if t.Equal != nil {
			return hostTypeOf(b) == t && t.Equal(a, b)
		}
		// Not a test of heapTag: an inline value uses all 64 bits itself, so
		// that bit can be set in it too (a Vec2 with a negative Y).
		if !t.Inline {
			// Heap host values are equal when they point at the same memory
			// as the same type; the host's extra bits (an epoch) do not
			// count.
			return a.p == b.p && a.u&^hostExtraMask == b.u&^hostExtraMask
		}
	}
	// Bools, ints, builtins and inline host values compare by bits; heap
	// objects (lists, dicts, structs, functions) by identity.
	return a.p == b.p && a.u == b.u
}
