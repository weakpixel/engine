// Package fieldpath finds a field inside a struct type by a dotted path
// ("Local.Pos") and reaches it in memory by its byte offset. Code that names
// a component field by data, such as a tween lens a script builds or a
// keyframe track, resolves the path once with reflect and then reads and
// writes the field with a pointer add, without reflection per access.
package fieldpath

import (
	"fmt"
	"reflect"
	"strings"
	"unsafe"
)

// Field is a field found by [Resolve]: where it sits in the outer struct
// and its Go type.
type Field struct {
	// Offset is the byte offset of the field from the start of the outer
	// struct, the sum of the offsets along the path.
	Offset uintptr
	// Type is the field's Go type.
	Type reflect.Type
}

// Resolve returns the field path names in struct type t. Each step of path
// names an exported, non-embedded field; every step but the last must be a
// struct (not a pointer to one), so the field lives inside the outer
// struct's memory. Cost: one reflect lookup per step, so resolve once and
// keep the Field.
//
// Errors name the path and the step that failed: an empty path, an unknown
// or unexported field, or a step through a non-struct.
func Resolve(t reflect.Type, path string) (Field, error) {
	if t == nil || t.Kind() != reflect.Struct {
		return Field{}, fmt.Errorf("fieldpath: %v is not a struct type", t)
	}
	if path == "" {
		return Field{}, fmt.Errorf("fieldpath: empty path in %s", t)
	}
	var off uintptr
	cur, prev := t, ""
	for step := range strings.SplitSeq(path, ".") {
		if cur.Kind() != reflect.Struct {
			return Field{}, fmt.Errorf("fieldpath: %s.%s: %s is a %s, not a struct", t.Name(), path, prev, cur)
		}
		f, ok := cur.FieldByName(step)
		if !ok || !f.IsExported() || f.Anonymous || len(f.Index) != 1 {
			return Field{}, fmt.Errorf("fieldpath: %s.%s: %s has no field %s", t.Name(), path, cur.Name(), step)
		}
		off += f.Offset
		cur, prev = f.Type, step
	}
	return Field{Offset: off, Type: cur}, nil
}

// Pointer returns the pointer an any holding a pointer carries, such as
// the *T row ecs.World.GetCompOrNil returns. It reads the interface's data
// word: going through reflect would allocate. x must hold a pointer type;
// a nil x gives nil.
func Pointer(x any) unsafe.Pointer {
	return (*[2]unsafe.Pointer)(unsafe.Pointer(&x))[1]
}

// At returns the field at offset inside the struct p points to, as a *V.
// The caller guarantees that p points to the struct the offset was
// resolved in and that the field has type V.
func At[V any](p unsafe.Pointer, offset uintptr) *V {
	return (*V)(unsafe.Add(p, offset))
}
