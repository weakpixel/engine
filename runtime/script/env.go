package script

import (
	"encoding/json"
	"fmt"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/internal/fieldpath"
	"github.com/weakpixel/engine/runtime/god"
)

// buildEnv makes the script environment of rt: the value types and their
// constructors, a type per component, the Entity type with a field per
// component, the world global (methods only), the res global with a
// read-only field per resource, and the Query type.
func (rt *Runtime) buildEnv() *goscript.Env {
	env := goscript.NewEnv()
	addValueFuncs(env)

	rt.byScriptType = map[*goscript.Type]*structType{}
	named := map[*structType]bool{}
	nameType := func(st *structType) {
		if !named[st] {
			named[st] = true
			env.Type(st.t)
		}
	}

	nameType(rectStruct)

	rt.entityType = &goscript.Type{Name: "Entity", Inline: true, Fields: map[string]goscript.Field{}}
	rt.entityType.String = func(v goscript.Value) string {
		e, _ := entityOf(rt.entityType, v)
		return fmt.Sprintf("Entity(%d:%d)", e.ID, e.Generation)
	}
	for c := range god.Components() {
		if c.RuntimeID == CID_Data {
			// A bag reads as its dict, not as a struct reference.
			rt.entityType.Fields[c.Key()] = rt.bagField()
			continue
		}
		st := componentType(c)
		if st == nil {
			continue
		}
		rt.byScriptType[st.t] = st
		nameType(st)
		rt.entityType.Fields[c.Key()] = rt.componentField(st)
	}
	env.Type(rt.entityType)

	rt.worldType = &goscript.Type{Name: "World"}
	resType := &goscript.Type{Name: "Resources", Fields: map[string]goscript.Field{}}
	for _, r := range registeredResources() {
		st := structTypeOf(r.rtype, resourceTypeName(r.key()))
		if st.t.Name == resourceTypeName(r.key()) {
			// Scripts never name a resource's type: it is reachable by
			// field access only. A Go type that is also a component keeps
			// its comp. name; the resource is still res.Key.
			rt.byScriptType[st.t] = st
			if !named[st] {
				named[st] = true
				env.FieldType(st.t)
			}
		} else if !st.comp {
			continue // the Go type was first seen nested under its Go name
		}
		resType.Fields[r.key()] = resourceField(r, st)
	}
	resType.Fields["ScriptData"] = sharedBagField()
	env.Type(resType)
	rt.resType = resType
	env.Global("res", goscript.HostValue(resType, rt))
	rt.worldType.Methods = rt.worldMethods()
	env.Type(rt.worldType)
	rt.worldValue = goscript.HostValue(rt.worldType, rt)
	env.Global("world", rt.worldValue)

	rt.queryType = &goscript.Type{Name: "Query"}
	rt.queryType.Methods = rt.queryMethods()
	rt.queryType.Range = queryRange
	rt.queryType.Next = queryNext
	rt.queryType.MethodTypes = rt.queryMethodTypes()
	rt.queryType.RangeKey = goscript.HostValueType(rt.entityType)
	rt.worldType.MethodTypes = rt.worldMethodTypes() // names the Query type
	env.Type(rt.queryType)

	addInput(env)
	rt.addTween(env)
	rt.addCamera(env)
	rt.addCollision(env)
	rt.addRooms(env)
	addSpeech(env)
	addEbiten(env)
	rt.addBindings(env)
	addHandwritten(env)
	rt.addHooks(env)
	addDocs(env)

	// The nested struct types are reachable by field access only.
	structTypes.Lock()
	for _, st := range structTypes.byType {
		if !named[st] {
			env.FieldType(st.t)
		}
	}
	structTypes.Unlock()
	return env
}

// ComponentTypeName returns the script name of the type of a component:
// "comp." followed by its key, comp.Transform or comp.mylib.Health. Scripts
// name component types under the root comp, so a third-party group cannot
// clash with an API namespace.
func ComponentTypeName(group, name string) string { return "comp." + god.ComponentKey(group, name) }

// resourceTypeName is the name of the script type of a resource struct, as
// messages show it. Scripts never write it: the type is field-only.
func resourceTypeName(key string) string { return "res." + key }

// componentType returns the script type of component c, or nil when its
// Go type cannot be found (a data-only component).
func componentType(c god.ComponentSchema) *structType {
	v, err := c.Decode(json.RawMessage("null"))
	if err != nil || v == nil {
		return nil
	}
	st := structTypeOf(reflectTypeOf(v), ComponentTypeName(c.Group, c.Name))
	if st.t.Name != ComponentTypeName(c.Group, c.Name) {
		return nil // the Go type was first seen nested under its Go name
	}
	st.comp, st.id = true, c.RuntimeID
	st.t.TypeSelect = st.selectField
	return st
}

// entityArg returns argument i of a method call as an entity. Argument 0
// is the receiver, so i is also the argument's number in the script.
func (rt *Runtime) entityArg(c *goscript.Call, i int) (ecs.Entity, error) {
	e, ok := entityOf(rt.entityType, c.Arg(i))
	if !ok {
		return ecs.Entity{}, fmt.Errorf("argument %d: want Entity, got %s", i, kindName(c.Arg(i)))
	}
	return e, nil
}

// componentField is the field e.group.Name of an entity.
func (rt *Runtime) componentField(st *structType) goscript.Field {
	return goscript.Field{
		Get: func(vm *goscript.VM, v goscript.Value) (goscript.Value, error) {
			e, _ := entityOf(rt.entityType, v)
			if !rt.world.IsAlive(e) {
				return goscript.Value{}, deadEntity(rt.world, e)
			}
			c := rt.world.GetCompOrNil(e, st.id)
			if c == nil {
				return goscript.Value{}, nil
			}
			return st.ref(fieldpath.Pointer(c), rt.epoch), nil
		},
		Set: func(vm *goscript.VM, v, x goscript.Value) (goscript.Value, error) {
			e, _ := entityOf(rt.entityType, v)
			if x.IsNil() {
				return v, fmt.Errorf("cannot assign nil to %s: use world.Remove(e, %s)", st.t.Name, st.t.Name)
			}
			p, _, err := st.ptr(vm, x)
			if err != nil {
				return v, err
			}
			ctx, err := rt.context("adding a component")
			if err != nil {
				return v, err
			}
			// A spawn of this stage (reserved) gets the component after it
			// is created: the commands apply in order.
			if !rt.world.IsAlive(e) && !rt.world.IsReserved(e) {
				return v, deadEntity(rt.world, e)
			}
			val := st.box(p) // a copy now: the source may change before the stage ends
			ctx.Commands.Do(func(w *ecs.World) {
				if w.IsAlive(e) {
					w.SetComp(e, val)
				}
			})
			return v, nil
		},
		Type: goscript.HostValueType(st.t),
	}
}

// deadEntity is the error of reading a component of e, which is not alive.
func deadEntity(w *ecs.World, e ecs.Entity) error {
	if w.IsReserved(e) {
		return fmt.Errorf("entity %v is spawned at the end of the stage: its components can be set but not read before", e)
	}
	return fmt.Errorf("stale entity %v: it was despawned", e)
}

// resourceField is the read-only field res.Key: the World's resource, nil
// when it is not set. It has no Set, so assigning res.Key is a compile
// error; writes to its fields go to the resource through the reference.
func resourceField(r *resourceType, st *structType) goscript.Field {
	return goscript.Field{
		Get: func(vm *goscript.VM, _ goscript.Value) (goscript.Value, error) {
			rt := runtimeOf(vm)
			p := r.get(rt.world)
			if p == nil {
				return goscript.Value{}, nil
			}
			return st.ref(p, rt.epoch), nil
		},
		Type: goscript.HostValueType(st.t),
	}
}
