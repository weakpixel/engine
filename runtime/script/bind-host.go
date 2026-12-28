package script

import (
	"fmt"
	"reflect"
	"unsafe"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/script/bind"
	"github.com/weakpixel/engine/xmath"
)

// The Runtime is the bind.Host of its VM: the glue of exported functions
// reaches the running call through it.
var _ bind.Host = (*Runtime)(nil)

// Context returns the context of the running call, or an error naming fn.
func (rt *Runtime) Context(fn string) (*game.Context, error) { return rt.context(fn) }

// Entity returns the entity v holds and true when v is an Entity.
func (rt *Runtime) Entity(v goscript.Value) (ecs.Entity, bool) { return entityOf(rt.entityType, v) }

// EntityValue returns e as a script value; the zero Entity (no entity, as a
// ray that hits a tile reports it) is nil, as nil is the zero Entity for
// arguments.
func (rt *Runtime) EntityValue(e ecs.Entity) goscript.Value {
	if e == (ecs.Entity{}) {
		return goscript.Value{}
	}
	return entityValue(rt.entityType, e)
}

// Vec2 returns the vector v holds and true when v is a Vec2.
func (rt *Runtime) Vec2(v goscript.Value) (xmath.Vec2, bool) { return AsVec2(v) }

// Vec2Value returns v as a script value.
func (rt *Runtime) Vec2Value(v xmath.Vec2) goscript.Value { return Vec2Value(v) }

// Color returns the color v holds and true when v is a Color.
func (rt *Runtime) Color(v goscript.Value) (gfx.Color, bool) { return AsColor(v) }

// ColorValue returns c as a script value.
func (rt *Runtime) ColorValue(c gfx.Color) goscript.Value { return ColorValue(c) }

// Asset returns the asset of handle type h that v names: a handle, nil or
// a key, loaded on first use (see keyAsset).
func (rt *Runtime) Asset(h reflect.Type, v goscript.Value) (asset.Ref, error) {
	ht := handleTypeOf(h)
	if ht == nil {
		return asset.Ref{}, fmt.Errorf("%s is no asset handle type", h)
	}
	if key, ok := v.AsString(); ok {
		return rt.keyAsset(ht, key)
	}
	if r, ok := ht.asRef(v); ok {
		return r, nil
	}
	return asset.Ref{}, fmt.Errorf("want %s or a key, got %s", ht.Type.Name, kindName(v))
}

// AssetValue returns r as a script value of handle type h.
func (rt *Runtime) AssetValue(h reflect.Type, r asset.Ref) goscript.Value {
	ht := handleTypeOf(h)
	if ht == nil {
		panic(fmt.Sprintf("script: %s is no asset handle type", h))
	}
	return ht.refValue(r)
}

// Struct returns the address of the struct of Go type t that v refers to.
func (rt *Runtime) Struct(t reflect.Type, v goscript.Value) (unsafe.Pointer, error) {
	st := rt.goStructs[t]
	if st == nil {
		return nil, fmt.Errorf("%s is no script type: no exported function names it", t)
	}
	p, _, err := st.ptr(rt.vm, v)
	return p, err
}

// StructValue returns a value holding a copy of the struct of Go type t at
// p. It allocates the copy.
func (rt *Runtime) StructValue(t reflect.Type, p unsafe.Pointer) goscript.Value {
	st := rt.goStructs[t]
	if st == nil {
		panic(fmt.Sprintf("script: %s is no script type: no exported function names it", t))
	}
	dst := reflect.New(t).UnsafePointer()
	st.copyTo(dst, p)
	return st.ref(dst, 0)
}

// Component returns a boxed copy of the component value v refers to.
func (rt *Runtime) Component(v goscript.Value) (any, error) {
	st, ok := rt.componentOf(v)
	if !ok {
		return nil, fmt.Errorf("want a component, got %s", kindName(v))
	}
	p, _, err := st.ptr(rt.vm, v)
	if err != nil {
		return nil, err
	}
	return st.box(p), nil
}

// addBindings adds the exported Go functions (bind.Funcs) to env and makes
// the script types of the structs they pass by value. It runs in buildEnv
// before the nested struct types are registered, so those types are among
// them.
func (rt *Runtime) addBindings(env *goscript.Env) {
	rt.goStructs = map[reflect.Type]*structType{}
	rt.keyArgs = map[string][]bind.Key{}
	for _, f := range bind.Funcs() {
		for _, t := range f.Structs {
			rt.goStructs[t] = structTypeOf(t, "")
		}
		for _, k := range f.Keys {
			if handleTypeOf(k.Handle) == nil {
				panic(fmt.Sprintf("script: %s: argument %d: %s is no asset handle type scripts know", f.Name, k.Arg+1, k.Handle))
			}
		}
		if len(f.Keys) > 0 {
			rt.keyArgs[f.Name] = f.Keys
		}
		env.TypedFunc(f.Name, rt.bindSignature(f), f.Fn)
		env.Doc(f.Name, f.Doc)
	}
}

// bindSignature converts the script types of an exported function.
func (rt *Runtime) bindSignature(f bind.Func) goscript.Signature {
	sig := goscript.Signature{Variadic: f.Variadic}
	for _, p := range f.Params {
		sig.Params = append(sig.Params, rt.bindType(p))
	}
	for _, r := range f.Results {
		sig.Results = append(sig.Results, rt.bindType(r))
	}
	return sig
}

func (rt *Runtime) bindType(t bind.Type) goscript.ValueType {
	switch t.Kind {
	case bind.BoolKind:
		return goscript.ValueType{Kind: goscript.KindBool}
	case bind.IntKind:
		return goscript.ValueType{Kind: goscript.KindInt}
	case bind.FloatKind:
		return goscript.ValueType{Kind: goscript.KindFloat}
	case bind.StringKind:
		return goscript.ValueType{Kind: goscript.KindString}
	case bind.Vec2Kind:
		return goscript.HostValueType(Vec2Type)
	case bind.ColorKind:
		return goscript.HostValueType(ColorType)
	case bind.EntityKind:
		return goscript.HostValueType(rt.entityType)
	case bind.StructKind:
		if st := rt.goStructs[t.Struct]; st != nil {
			return goscript.HostValueType(st.t)
		}
	}
	return goscript.ValueType{}
}
