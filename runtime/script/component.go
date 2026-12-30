package script

import (
	"fmt"
	"reflect"
	"sync"
	"unsafe"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/xmath"
)

// structType is the script type of a Go struct type reachable from a
// component or resource: the component itself, or a struct-typed field
// inside one. A value of it is a reference into the memory of the struct
// (an ECS column row, a resource, a field of either, or a literal's own
// allocation), so reading and writing a field is a type check, an epoch
// check and a load or store at a fixed offset: no reflection and no
// allocation per access. The fields are built once from reflect.
//
// The types are process-wide and cached by Go type, because goscript host
// types are a process-wide table; their hooks reach the runtime of the
// call through the VM.
type structType struct {
	t     *goscript.Type
	rtype reflect.Type
	// named is set for component and resource types, which scripts name
	// (comp.Transform); nested structs are reachable by field access only.
	named bool
	// comp and id are set for component types.
	comp bool
	id   ecs.ComponentID
	// fields is the root of the field values of a component type
	// (comp.Transform.Pos, see tweenField); nil until a script selects one.
	// Guarded by tweenFields.
	fields *tweenField
}

var structTypes = struct {
	sync.Mutex
	byType map[reflect.Type]*structType
}{byType: map[reflect.Type]*structType{}}

// structTypeOf returns the script type of the Go struct type rt, building
// it (and the types of its nested structs) on first use. name is the
// script name for a named type ("comp.Transform"); "" for a nested struct,
// which gets its Go name.
func structTypeOf(rt reflect.Type, name string) *structType {
	structTypes.Lock()
	defer structTypes.Unlock()
	return structTypeLocked(rt, name)
}

func structTypeLocked(rt reflect.Type, name string) *structType {
	if st := structTypes.byType[rt]; st != nil {
		return st
	}
	tname := name
	if tname == "" {
		tname = rt.String()
	}
	st := &structType{t: &goscript.Type{Name: tname}, rtype: rt, named: name != ""}
	structTypes.byType[rt] = st // before the fields: a struct may nest itself through a pointer, which is skipped, but keep it safe
	st.t.Fields = map[string]goscript.Field{}
	for i := range rt.NumField() {
		f := rt.Field(i)
		if !f.IsExported() || f.Anonymous {
			continue
		}
		fa := fieldAccess(st, f)
		fa.Type = fieldValueType(f.Type)
		st.t.Fields[f.Name] = fa
	}
	st.addComponentMethods()
	st.t.New = st.newValue
	st.t.String = func(v goscript.Value) string { return tname }
	return st
}

// ref returns a reference to the struct at p made in the call with epoch
// (0: never stale).
func (st *structType) ref(p unsafe.Pointer, epoch uint32) goscript.Value {
	return st.t.Ref(p, epoch)
}

// ptr returns the address v refers to. It fails for a value of another
// type and for a reference kept from an earlier call.
func (st *structType) ptr(vm *goscript.VM, v goscript.Value) (unsafe.Pointer, uint32, error) {
	p, epoch, ok := st.t.Deref(v)
	if !ok {
		return nil, 0, fmt.Errorf("cannot use %s as %s", kindName(v), st.t.Name)
	}
	if epoch != 0 {
		if rt := runtimeOf(vm); rt == nil || rt.epoch != epoch {
			return nil, 0, fmt.Errorf("stale reference to %s: references to components and resources are valid only during the call that read them", st.t.Name)
		}
	}
	return p, epoch, nil
}

// box returns a copy of the struct at p as an any holding the Go value,
// for ecs.World.SetComp and NewEntity. It allocates.
func (st *structType) box(p unsafe.Pointer) any {
	return reflect.NewAt(st.rtype, p).Elem().Interface()
}

// copyTo copies the struct at src to dst.
func (st *structType) copyTo(dst, src unsafe.Pointer) {
	reflect.NewAt(st.rtype, dst).Elem().Set(reflect.NewAt(st.rtype, src).Elem())
}

// newValue makes the value of a literal, comp.Transform{Pos: p}: a new Go
// struct of the type with the given fields. It allocates the struct.
func (st *structType) newValue(c *goscript.Call) error {
	p := reflect.New(st.rtype).UnsafePointer()
	v := st.ref(p, 0)
	args := c.Args()
	for i := 0; i+1 < len(args); i += 2 {
		name, _ := c.String(i)
		f := st.t.Fields[name]
		if f.Set == nil {
			return fmt.Errorf("field %s.%s cannot be set from a script", st.t.Name, name)
		}
		if _, err := f.Set(c.VM(), v, args[i+1]); err != nil {
			return fmt.Errorf("%s{%s: ...}: %w", st.t.Name, name, err)
		}
	}
	c.Return(v)
	return nil
}

var (
	vec2RType   = reflect.TypeFor[xmath.Vec2]()
	colorRType  = reflect.TypeFor[gfx.Color]()
	entityRType = reflect.TypeFor[ecs.Entity]()
)

// fieldValueType is the type the compiler checks uses of a field of Go
// type t against. Entities (whose script type belongs to each runtime),
// asset handles (set from keys too) and optional fields (nil or a value)
// stay any.
func fieldValueType(t reflect.Type) goscript.ValueType {
	switch {
	case t == vec2RType:
		return goscript.HostValueType(Vec2Type)
	case t == colorRType:
		return goscript.HostValueType(ColorType)
	case t == entityRType, handleTypeOf(t) != nil:
		return goscript.ValueType{}
	case t.Kind() == reflect.Struct:
		return goscript.HostValueType(structTypeLocked(t, "").t)
	}
	switch t.Kind() {
	case reflect.Bool:
		return goscript.ValueType{Kind: goscript.KindBool}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return goscript.ValueType{Kind: goscript.KindInt}
	case reflect.Float32, reflect.Float64:
		return goscript.ValueType{Kind: goscript.KindFloat}
	case reflect.String:
		return goscript.ValueType{Kind: goscript.KindString}
	}
	return goscript.ValueType{}
}

// fieldAccess builds the Get and Set hooks of field f of st. The hooks are
// chosen per field kind here, once, so an access does no type switch on
// the Go side.
func fieldAccess(st *structType, f reflect.StructField) goscript.Field {
	off := f.Offset
	at := func(vm *goscript.VM, v goscript.Value) (unsafe.Pointer, uint32, error) {
		p, epoch, err := st.ptr(vm, v)
		return unsafe.Add(p, off), epoch, err
	}
	setErr := func(x goscript.Value, want string) error {
		return fmt.Errorf("cannot use %s as %s in field %s.%s", kindName(x), want, st.t.Name, f.Name)
	}
	typ := f.Type
	switch {
	case typ == vec2RType:
		return goscript.Field{
			Get: func(vm *goscript.VM, v goscript.Value) (goscript.Value, error) {
				p, _, err := at(vm, v)
				if err != nil {
					return goscript.Value{}, err
				}
				return Vec2Value(*(*xmath.Vec2)(p)), nil
			},
			Set: func(vm *goscript.VM, v, x goscript.Value) (goscript.Value, error) {
				p, _, err := at(vm, v)
				if err != nil {
					return v, err
				}
				vec, ok := AsVec2(x)
				if !ok {
					return v, setErr(x, "Vec2")
				}
				*(*xmath.Vec2)(p) = vec
				return v, nil
			},
		}
	case typ == colorRType:
		return goscript.Field{
			Get: func(vm *goscript.VM, v goscript.Value) (goscript.Value, error) {
				p, _, err := at(vm, v)
				if err != nil {
					return goscript.Value{}, err
				}
				return ColorValue(*(*gfx.Color)(p)), nil
			},
			Set: func(vm *goscript.VM, v, x goscript.Value) (goscript.Value, error) {
				p, _, err := at(vm, v)
				if err != nil {
					return v, err
				}
				c, ok := AsColor(x)
				if !ok {
					return v, setErr(x, "Color")
				}
				*(*gfx.Color)(p) = c
				return v, nil
			},
		}
	case typ == entityRType:
		return goscript.Field{
			Get: func(vm *goscript.VM, v goscript.Value) (goscript.Value, error) {
				p, _, err := at(vm, v)
				if err != nil {
					return goscript.Value{}, err
				}
				e := *(*ecs.Entity)(p)
				if e == (ecs.Entity{}) {
					return goscript.Value{}, nil // no entity reads as nil
				}
				return entityValue(runtimeOf(vm).entityType, e), nil
			},
			Set: func(vm *goscript.VM, v, x goscript.Value) (goscript.Value, error) {
				p, _, err := at(vm, v)
				if err != nil {
					return v, err
				}
				if x.IsNil() {
					*(*ecs.Entity)(p) = ecs.Entity{}
					return v, nil
				}
				e, ok := entityOf(runtimeOf(vm).entityType, x)
				if !ok {
					return v, setErr(x, "Entity")
				}
				*(*ecs.Entity)(p) = e
				return v, nil
			},
		}
	case handleTypeOf(typ) != nil:
		return handleField(handleTypeOf(typ), at, setErr)
	case typ.Kind() == reflect.Struct:
		nested := structTypeLocked(typ, "")
		return goscript.Field{
			Get: func(vm *goscript.VM, v goscript.Value) (goscript.Value, error) {
				p, epoch, err := at(vm, v)
				if err != nil {
					return goscript.Value{}, err
				}
				return nested.ref(p, epoch), nil
			},
			Set: func(vm *goscript.VM, v, x goscript.Value) (goscript.Value, error) {
				p, _, err := at(vm, v)
				if err != nil {
					return v, err
				}
				src, _, err := nested.ptr(vm, x)
				if err != nil {
					return v, setErr(x, nested.t.Name)
				}
				nested.copyTo(p, src)
				return v, nil
			},
		}
	}
	get, set := scalarAccess(typ)
	if typ.Kind() == reflect.Pointer {
		get, set = optionalAccess(typ.Elem())
	}
	if get == nil {
		unsupported := fmt.Errorf("field %s.%s (%s) is not reachable from scripts", st.t.Name, f.Name, typ)
		return goscript.Field{Get: func(*goscript.VM, goscript.Value) (goscript.Value, error) { return goscript.Value{}, unsupported }}
	}
	want := typ.Kind().String()
	if typ.Kind() == reflect.Pointer {
		want = typ.Elem().Kind().String() + " or nil"
	}
	return goscript.Field{
		Get: func(vm *goscript.VM, v goscript.Value) (goscript.Value, error) {
			p, _, err := at(vm, v)
			if err != nil {
				return goscript.Value{}, err
			}
			return get(p), nil
		},
		Set: func(vm *goscript.VM, v, x goscript.Value) (goscript.Value, error) {
			p, _, err := at(vm, v)
			if err != nil {
				return v, err
			}
			if !set(p, x) {
				return v, setErr(x, want)
			}
			return v, nil
		},
	}
}

// optionalAccess returns the load and store of an optional field, a
// pointer to a bool, number, string, Vec2 or Color (like the fields of
// gfx.EmitterOverride), or nils for other element types. A nil pointer
// reads as nil and storing nil clears it. Storing a value points the field
// at a new element, never into the old one: copies of a component (prefab
// spawns) share their pointers, and writing through one would change every
// copy. So a store allocates.
func optionalAccess(et reflect.Type) (get func(unsafe.Pointer) goscript.Value, set func(unsafe.Pointer, goscript.Value) bool) {
	elemGet, elemSet := elementAccess(et)
	if elemGet == nil {
		return nil, nil
	}
	get = func(p unsafe.Pointer) goscript.Value {
		elem := *(*unsafe.Pointer)(p)
		if elem == nil {
			return goscript.Value{}
		}
		return elemGet(elem)
	}
	set = func(p unsafe.Pointer, x goscript.Value) bool {
		if x.IsNil() {
			*(*unsafe.Pointer)(p) = nil
			return true
		}
		elem := reflect.New(et).UnsafePointer()
		if !elemSet(elem, x) {
			return false
		}
		*(*unsafe.Pointer)(p) = elem
		return true
	}
	return get, set
}

// elementAccess is scalarAccess plus Vec2 and Color, for the elements of
// optional fields.
func elementAccess(t reflect.Type) (get func(unsafe.Pointer) goscript.Value, set func(unsafe.Pointer, goscript.Value) bool) {
	switch t {
	case vec2RType:
		return func(p unsafe.Pointer) goscript.Value { return Vec2Value(*(*xmath.Vec2)(p)) },
			func(p unsafe.Pointer, x goscript.Value) bool {
				v, ok := AsVec2(x)
				if ok {
					*(*xmath.Vec2)(p) = v
				}
				return ok
			}
	case colorRType:
		return func(p unsafe.Pointer) goscript.Value { return ColorValue(*(*gfx.Color)(p)) },
			func(p unsafe.Pointer, x goscript.Value) bool {
				c, ok := AsColor(x)
				if ok {
					*(*gfx.Color)(p) = c
				}
				return ok
			}
	}
	return scalarAccess(t)
}

// scalarAccess returns the load and store of a bool, number or string
// field of type t, or nils for any other kind. A store reports false for a
// value of the wrong kind; an int stored in a float field converts, and an
// int stored in a smaller int field wraps, as a Go conversion does.
func scalarAccess(t reflect.Type) (get func(unsafe.Pointer) goscript.Value, set func(unsafe.Pointer, goscript.Value) bool) {
	switch t.Kind() {
	case reflect.Bool:
		return func(p unsafe.Pointer) goscript.Value { return goscript.Bool(*(*bool)(p)) },
			func(p unsafe.Pointer, x goscript.Value) bool {
				b, ok := x.AsBool()
				if ok {
					*(*bool)(p) = b
				}
				return ok
			}
	case reflect.Int:
		return intAccess[int]()
	case reflect.Int8:
		return intAccess[int8]()
	case reflect.Int16:
		return intAccess[int16]()
	case reflect.Int32:
		return intAccess[int32]()
	case reflect.Int64:
		return intAccess[int64]()
	case reflect.Uint:
		return intAccess[uint]()
	case reflect.Uint8:
		return intAccess[uint8]()
	case reflect.Uint16:
		return intAccess[uint16]()
	case reflect.Uint32:
		return intAccess[uint32]()
	case reflect.Uint64:
		return intAccess[uint64]()
	case reflect.Float32:
		return floatAccess[float32]()
	case reflect.Float64:
		return floatAccess[float64]()
	case reflect.String:
		return func(p unsafe.Pointer) goscript.Value { return goscript.String(*(*string)(p)) },
			func(p unsafe.Pointer, x goscript.Value) bool {
				s, ok := x.AsString()
				if ok {
					*(*string)(p) = s
				}
				return ok
			}
	}
	return nil, nil
}

type integer interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64
}

func intAccess[T integer]() (func(unsafe.Pointer) goscript.Value, func(unsafe.Pointer, goscript.Value) bool) {
	return func(p unsafe.Pointer) goscript.Value { return goscript.Int(int64(*(*T)(p))) },
		func(p unsafe.Pointer, x goscript.Value) bool {
			n, ok := x.AsInt()
			if ok {
				*(*T)(p) = T(n)
			}
			return ok
		}
}

func floatAccess[T ~float32 | ~float64]() (func(unsafe.Pointer) goscript.Value, func(unsafe.Pointer, goscript.Value) bool) {
	return func(p unsafe.Pointer) goscript.Value { return goscript.Float(float64(*(*T)(p))) },
		func(p unsafe.Pointer, x goscript.Value) bool {
			f, ok := x.Number()
			if ok {
				*(*T)(p) = T(f)
			}
			return ok
		}
}
