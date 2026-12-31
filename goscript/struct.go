package goscript

import "unsafe"

// structType is a script struct type, declared with `type T struct {...}`.
// It belongs to one Program.
//
// Field and method names are interned per Program (Program.names), and
// slots and methods are indexed by that id, so `x.f` costs two array loads
// when x's type comes from the same Program. A struct from another Program
// (passed through the host or a shared dict) is reached by name instead.
type structType struct {
	name   string
	prog   *Program
	fields []structField
	// slots[id] is the field slot of name id, -1 when not a field.
	slots []int16
	// methods[id] is the global index holding the method Func of name id,
	// -1 when not a method.
	methods []int32
	// zero holds each field's initial value (from its annotation).
	zero []Value
}

type structField struct {
	name string
	typ  *annotation // nil for any
}

// Struct is a script struct value. Structs are references: T{} and &T{}
// both make one, and assignment shares it.
type Struct struct {
	typ *structType
	// mod is the module that created the struct; its methods run there.
	mod    *Module
	fields []Value
}

func (v Value) strct() *Struct { return (*Struct)(v.p) }

func newStruct(t *structType, m *Module) Value {
	s := &Struct{typ: t, mod: m, fields: append([]Value(nil), t.zero...)}
	return heapValue(unsafe.Pointer(s), KindStruct)
}

// copyStruct returns a shallow copy of s, for a value receiver.
func copyStruct(s *Struct) Value {
	c := &Struct{typ: s.typ, mod: s.mod, fields: append([]Value(nil), s.fields...)}
	return heapValue(unsafe.Pointer(c), KindStruct)
}

// fieldSlot returns the slot of field name id (with its name for structs of
// another Program), or -1.
func (t *structType) fieldSlot(prog *Program, id int) int {
	if t.prog == prog {
		if id < len(t.slots) {
			return int(t.slots[id])
		}
		return -1
	}
	name := prog.names[id]
	for i, f := range t.fields {
		if f.name == name {
			return i
		}
	}
	return -1
}

// methodGlobal returns the global index (in the struct's own module) of
// method name id, or -1.
func (t *structType) methodGlobal(prog *Program, id int) int {
	if t.prog == prog {
		if id < len(t.methods) {
			return int(t.methods[id])
		}
		return -1
	}
	if oid, ok := t.prog.nameIDs[prog.names[id]]; ok && oid < len(t.methods) {
		return int(t.methods[oid])
	}
	return -1
}

// annotation is a checked type annotation: a parameter, a typed var or a
// struct field.
type annotation struct {
	name string
	kind Kind        // KindNil: any
	st   *structType // KindStruct
	host *Type       // KindHost
	// pointer is set for *T, whose unassigned vars and fields are nil for
	// the types that have a zero value of their own.
	pointer bool
}

// anyAnnotation is the type of x.(any): any value but nil.
var anyAnnotation = &annotation{name: "any"}

// asserts reports whether v has exactly the type of the annotation, for a
// type assertion: no int to float conversion, and nil never fits, as in
// Go.
func (a *annotation) asserts(v Value) bool {
	k := v.Kind()
	switch {
	case k == KindNil:
		return false
	case a.kind == KindNil:
		return true
	case a.kind == KindStruct:
		return k == KindStruct && v.strct().typ == a.st
	case a.kind == KindHost:
		return k == KindHost && hostTypeOf(v) == a.host
	}
	return k == a.kind
}

// check returns v converted for the annotation (an int stored as a float
// becomes a float) and true, or false when v does not fit. nil fits every
// reference type, as a nil pointer, map or slice does in Go.
func (a *annotation) check(v Value) (Value, bool) {
	k := v.Kind()
	switch a.kind {
	case KindNil:
		return v, true
	case KindFloat:
		if k == KindInt {
			return Float(float64(v.i())), true
		}
		return v, k == KindFloat
	case KindInt, KindBool, KindString:
		return v, k == a.kind
	case KindList, KindDict, KindFunc:
		return v, k == a.kind || k == KindNil
	case KindStruct:
		return v, k == KindNil || (k == KindStruct && v.strct().typ == a.st)
	case KindHost:
		if k == KindNil {
			return v, !a.host.Inline
		}
		return v, k == KindHost && hostTypeOf(v) == a.host
	}
	return v, false
}
