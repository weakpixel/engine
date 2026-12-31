package script

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/god"
)

// scriptResource is a resource that a script library declares with the
// marker +game:resource. Its value belongs to the runtime, not to the ECS
// World: the World keys resources by a Go type known at compile time, and no
// Go code could name a type built from a script. It lives as long as the
// runtime, so it outlasts reloads and unmounts of the library.
type scriptResource struct {
	// library is the import path of the library that declares it.
	library string
	// value points to the struct scripts read and write. Its address never
	// changes, because the res field holds it.
	value reflect.Value
	// start is the struct as the library left it when it first loaded: the
	// defaults, and what init functions wrote. loaded is set from then on.
	start  reflect.Value
	loaded bool
}

// resourceStruct builds the Go type of a declared resource. The prefix, which
// no component key can have, keeps it apart from the type of a component with
// the same key and fields, which would else be the same type.
func resourceStruct(s god.ComponentSchema) (reflect.Type, error) {
	return god.SchemaComponentType("resource:"+s.Key(), s.Schema)
}

// addResource creates the resource s of the library at import path lib with
// its default values and makes it res.<key> for the scripts compiled from
// now on. A key has one owner: it fails for one that Go code or another
// library has, also with the same fields.
func (rt *Runtime) addResource(lib string, s god.ComponentSchema) error {
	key := s.Key()
	if slices.Contains(reservedResourceNames, s.Name) {
		return fmt.Errorf("the name %s is reserved", s.Name)
	}
	if other := rt.resources[key]; other != nil {
		return fmt.Errorf("library %s declares it already", other.library)
	}
	if _, taken := rt.resType.Fields[key]; taken { // only this goroutine adds fields
		return errors.New("the engine or the game's Go code has a resource of that name")
	}
	t, err := resourceStruct(s)
	if err != nil {
		return err
	}
	value := reflect.New(t)
	if err := json.Unmarshal(s.Schema.InitialValue(), value.Interface()); err != nil {
		return fmt.Errorf("its defaults: %w", err)
	}
	if rt.resources == nil {
		rt.resources = map[string]*scriptResource{}
	}
	rt.resources[key] = &scriptResource{library: lib, value: value, start: copyOf(value.Elem())}

	st := structTypeOf(t, resourceTypeName(key))
	rt.byScriptType[st.t] = st
	rt.env.FieldType(st.t)
	p := value.UnsafePointer()
	rt.env.AddField(rt.resType, key, goscript.Field{
		Get: func(vm *goscript.VM, _ goscript.Value) (goscript.Value, error) {
			return st.ref(p, runtimeOf(vm).epoch), nil
		},
		Type: goscript.HostValueType(st.t),
	})
	return nil
}

// keepResourceStart records the values of the resources of the library at
// import path lib after its init functions ran for the first time; a later
// mount finds values that the game changed.
func (rt *Runtime) keepResourceStart(lib string) {
	for _, r := range rt.resources {
		if r.library == lib && !r.loaded {
			r.start, r.loaded = copyOf(r.value.Elem()), true
		}
	}
}

// copyOf returns a settable copy of the struct v. Fields of a declared
// resource are plain values, so the copy shares nothing with v.
func copyOf(v reflect.Value) reflect.Value {
	c := reflect.New(v.Type()).Elem()
	c.Set(v)
	return c
}

// ResourceValues are the values of the resources that script libraries
// declare, at one moment. Get them from [Runtime.ResourceValues].
type ResourceValues struct{ byKey map[string]reflect.Value }

// ResourceValues returns a copy of the values of every resource that a
// script library declares with +game:resource. Resources of Go code,
// res.ScriptData and the vars of libraries are not in it. The level editor
// takes it at Play and gives it back at Stop. It allocates.
func (rt *Runtime) ResourceValues() ResourceValues {
	out := ResourceValues{byKey: make(map[string]reflect.Value, len(rt.resources))}
	for key, r := range rt.resources {
		out.byKey[key] = copyOf(r.value.Elem())
	}
	return out
}

// SetResourceValues writes back the values that [Runtime.ResourceValues] of
// the same runtime returned. A resource declared since then, by a library
// whose package mounted later, gets the values it had when its library
// loaded. Call it between script calls.
func (rt *Runtime) SetResourceValues(vs ResourceValues) {
	for key, r := range rt.resources {
		v, ok := vs.byKey[key]
		if !ok {
			v = r.start
		}
		r.value.Elem().Set(v)
	}
}
