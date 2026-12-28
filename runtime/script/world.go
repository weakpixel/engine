package script

import (
	"fmt"
	"reflect"
	"slices"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/goscript"
)

func reflectTypeOf(v any) reflect.Type { return reflect.TypeOf(v) }

// worldMethods are the methods of the world global. Structural changes
// queue on the stage's commands, like ctx.Spawn and ctx.Commands in Go, so
// a query loop never sees them half applied.
// worldMethodTypes are the signatures of the world's methods, for the
// compiler's checks.
func (rt *Runtime) worldMethodTypes() map[string]goscript.Signature {
	entity := goscript.HostValueType(rt.entityType)
	values := []goscript.ValueType{{}}
	return map[string]goscript.Signature{
		"Spawn":   {Params: values, Variadic: true, Results: []goscript.ValueType{entity}},
		"Despawn": {Params: []goscript.ValueType{entity}},
		"Remove":  {Params: []goscript.ValueType{entity, {}}, Variadic: true},
		"Alive":   {Params: []goscript.ValueType{{}}, Results: []goscript.ValueType{{Kind: goscript.KindBool}}},
		"Query":   {Params: values, Variadic: true, Results: []goscript.ValueType{goscript.HostValueType(rt.queryType)}},
	}
}

func (rt *Runtime) worldMethods() map[string]func(*goscript.Call) error {
	return map[string]func(*goscript.Call) error{
		// Spawn(values...) queues a new entity with the given components
		// (literals or references, copied now), makes the calling
		// system's scene own it and returns it. The entity exists after
		// the stage; until then its fields read as stale.
		"Spawn": func(c *goscript.Call) error {
			ctx, err := rt.context("world.Spawn")
			if err != nil {
				return err
			}
			args := c.Args()[1:]
			values := make([]any, len(args))
			for i, a := range args {
				st, ok := rt.componentOf(a)
				if !ok {
					return fmt.Errorf("world.Spawn: argument %d: want a component, got %s", i+1, kindName(a))
				}
				p, _, err := st.ptr(c.VM(), a)
				if err != nil {
					return fmt.Errorf("world.Spawn: argument %d: %w", i+1, err)
				}
				values[i] = st.box(p)
			}
			c.Return(rt.EntityValue(ctx.Spawn(values...)))
			return nil
		},
		// Despawn(e) queues deleting e; a dead e is ignored.
		"Despawn": func(c *goscript.Call) error {
			ctx, err := rt.context("world.Despawn")
			if err != nil {
				return err
			}
			e, err := rt.entityArg(c, 1)
			if err != nil {
				return fmt.Errorf("world.Despawn: %w", err)
			}
			ctx.Commands.Do(func(w *ecs.World) {
				if w.IsAlive(e) {
					w.DeleteEntity(e)
				}
			})
			return nil
		},
		// Remove(e, types...) queues removing components from e.
		"Remove": func(c *goscript.Call) error {
			ctx, err := rt.context("world.Remove")
			if err != nil {
				return err
			}
			e, err := rt.entityArg(c, 1)
			if err != nil {
				return fmt.Errorf("world.Remove: %w", err)
			}
			ids, err := rt.componentIDs("world.Remove", c.Args()[2:], 2)
			if err != nil {
				return err
			}
			ctx.Commands.Do(func(w *ecs.World) {
				if w.IsAlive(e) {
					w.RemoveComp(e, ids...)
				}
			})
			return nil
		},
		// Alive(e) reports whether e is a live entity; nil is not.
		"Alive": func(c *goscript.Call) error {
			if c.Arg(1).IsNil() {
				c.Return(goscript.Bool(false))
				return nil
			}
			e, err := rt.entityArg(c, 1)
			if err != nil {
				return fmt.Errorf("world.Alive: %w", err)
			}
			c.Return(goscript.Bool(rt.world.IsAlive(e)))
			return nil
		},
		// Query(types...) returns the query over the entities having every
		// listed component.
		"Query": func(c *goscript.Call) error {
			var key queryKey
			if err := rt.addToKey(&key, "world.Query", c.Args()[1:], false); err != nil {
				return err
			}
			c.Return(rt.queryValue(key))
			return nil
		},
	}
}

// componentOf returns the component type of a component value.
func (rt *Runtime) componentOf(v goscript.Value) (*structType, bool) {
	t, ok := goscript.HostTypeOf(v)
	if !ok {
		return nil, false
	}
	st := rt.byScriptType[t]
	return st, st != nil && st.comp
}

// componentIDs returns the component IDs of type values (comp.Sprite).
// first is the argument number of args[0], for messages.
func (rt *Runtime) componentIDs(op string, args []goscript.Value, first int) ([]ecs.ComponentID, error) {
	ids := make([]ecs.ComponentID, len(args))
	for i, a := range args {
		id, err := rt.componentID(a)
		if err != nil {
			return nil, fmt.Errorf("%s: argument %d: %w", op, first+i, err)
		}
		ids[i] = id
	}
	return ids, nil
}

// componentID returns the ID of the component type a type value names.
func (rt *Runtime) componentID(v goscript.Value) (ecs.ComponentID, error) {
	t, ok := goscript.TypeOf(v)
	if !ok {
		return 0, fmt.Errorf("want a component type such as comp.Sprite, got %s", kindName(v))
	}
	st := rt.byScriptType[t]
	if st == nil || !st.comp {
		return 0, fmt.Errorf("%s is not a component type", t.Name)
	}
	return st.id, nil
}

// sortedInsert adds id to ids[:n] keeping it sorted; it reports false for
// a duplicate.
func sortedInsert(ids []ecs.ComponentID, n int, id ecs.ComponentID) bool {
	i, found := slices.BinarySearch(ids[:n], id)
	if found {
		return false
	}
	copy(ids[i+1:n+1], ids[i:n])
	ids[i] = id
	return true
}
