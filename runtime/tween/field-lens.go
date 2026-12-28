package tween

import (
	"fmt"
	"reflect"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/internal/fieldpath"
)

// FieldLens selects a field by data instead of by Go code: a component,
// given by its ID and Go type, and a dotted path to a field inside it
// ("Pos", "Local.Pos"). Scripts and other data-driven callers use it where
// they cannot write a typed [Lens] (Go code cannot instantiate a generic
// lens for a type it learns at run time). Start its tweens with [ToField]
// and [FromField]; every Builder option and control function works as for
// a typed lens.
//
// Unlike [Lens], a FieldLens uses reflection once, in [NewFieldLens], to
// find the field's offset, and then reaches the field through that offset
// with unsafe pointer arithmetic: per row and tick it costs one
// ecs.World.GetCompOrNil and a pointer add. The offset is only valid for
// the component type it was resolved in, so every lookup also checks that
// the row has that type.
//
// Each call of NewFieldLens makes a new lens with its own pool and its own
// overwrite rule; keep one FieldLens per field (callers that build lenses
// on demand cache them by component and path).
type FieldLens[V any] struct {
	lens[V]
	comp   ecs.ComponentID
	rowPtr reflect.Type // *T of the component T
	offset uintptr
	name   string // "Transform.Pos", for messages
}

// NewFieldLens returns the lens for the field at path in the component
// type t, whose component ID is comp (ecs.RegisterComp of t). The field
// must have type V; lerp interpolates it as for [NewLens].
//
// Errors: a path that does not name an exported field reachable without a
// pointer (see fieldpath rules: each step an exported, non-embedded struct
// field), or a field of another type than V.
//
// Panics with "tween: nil lens function" if lerp is nil. Using the lens
// with a comp that is not t's ID panics on first use with "tween: field
// lens <name> used on a component of type <type>".
func NewFieldLens[V any](comp ecs.ComponentID, t reflect.Type, path string, lerp func(a, b V, t float32) V) (*FieldLens[V], error) {
	if lerp == nil {
		panic("tween: nil lens function")
	}
	f, err := fieldpath.Resolve(t, path)
	if err != nil {
		return nil, err
	}
	if want := reflect.TypeFor[V](); f.Type != want {
		return nil, fmt.Errorf("tween: field %s.%s is %s, not %s", t.Name(), path, f.Type, want)
	}
	return &FieldLens[V]{
		lens:   lens[V]{id: lensIDs.Add(1), lerp: lerp},
		comp:   comp,
		rowPtr: reflect.PointerTo(t),
		offset: f.Offset,
		name:   t.Name() + "." + path,
	}, nil
}

// String returns the component and path the lens selects, "Transform.Pos".
func (l *FieldLens[V]) String() string { return l.name }

// fieldOf returns the function a pool calls to find the field on an
// entity: the component row by ID, then the field at the lens's offset.
func (l *FieldLens[V]) fieldOf(w *ecs.World) func(ecs.Entity) *V {
	comp, rowPtr, offset := l.comp, l.rowPtr, l.offset
	return func(e ecs.Entity) *V {
		row := w.GetCompOrNil(e, comp)
		if row == nil {
			return nil
		}
		// The offset is only meaningful inside the type it was resolved
		// in. Comparing the row's dynamic type costs a word compare and
		// turns a wrong comp into a panic instead of a write into another
		// type's memory.
		if reflect.TypeOf(row) != rowPtr {
			panic(fmt.Sprintf("tween: field lens %s used on a component of type %s", l.name, reflect.TypeOf(row).Elem()))
		}
		return fieldpath.At[V](fieldpath.Pointer(row), offset)
	}
}

// ToField is [To] for a [FieldLens]: it starts a tween of the field lens
// selects on e, from its current value to to, over seconds. The overwrite
// rule, the options and the costs are those of To.
//
// Panics with "tween: nil lens" if lens is nil.
func ToField[V any](tw *Tweens, e ecs.Entity, lens *FieldLens[V], to V, seconds float32) Builder {
	return Builder{tw: tw, id: fieldPool(tw, lens).add(tw, e, to, seconds, false)}
}

// FromField is [From] for a [FieldLens]: it tweens from from to the field's
// current value, read when the tween starts.
func FromField[V any](tw *Tweens, e ecs.Entity, lens *FieldLens[V], from V, seconds float32) Builder {
	return Builder{tw: tw, id: fieldPool(tw, lens).add(tw, e, from, seconds, true)}
}

// KillField kills every tween of lens on e (and the rest of their
// sequences), additive ones included.
func KillField[V any](tw *Tweens, e ecs.Entity, lens *FieldLens[V]) {
	fieldPool(tw, lens).each(func(c *common) {
		if c.entity == e {
			tw.Kill(c.id)
		}
	})
}

// fieldPool returns the pool of a field lens, creating it on first use.
func fieldPool[V any](tw *Tweens, lens *FieldLens[V]) *pool[V] {
	if lens == nil {
		panic("tween: nil lens")
	}
	if p := poolAt[V](tw, lens.id); p != nil {
		return p
	}
	return addPool(tw, &pool[V]{lens: &lens.lens, field: lens.fieldOf(tw.world)})
}
