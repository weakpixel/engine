package script

import (
	"fmt"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/goscript"
)

// pendingBags are the bags scripts created this tick on entities without
// one: the component is added after the stage, and until then a second
// e.script.Bag must return the same dict. Cleared when the tick changes,
// by which time the commands have applied.
type pendingBags struct {
	tick uint64
	m    map[ecs.Entity]*goscript.Dict
}

// get returns the pending bag of e on tick, if any.
func (p *pendingBags) get(tick uint64, e ecs.Entity) *goscript.Dict {
	if p.tick != tick {
		clear(p.m)
		p.tick = tick
		return nil
	}
	return p.m[e]
}

// put records d as the pending bag of e on tick.
func (p *pendingBags) put(tick uint64, e ecs.Entity, d *goscript.Dict) {
	if p.tick != tick {
		clear(p.m)
		p.tick = tick
	}
	if p.m == nil {
		p.m = map[ecs.Entity]*goscript.Dict{}
	}
	p.m[e] = d
}

// bagField is the field e.script.Bag: the entity's dict, made and added on
// first use.
func (rt *Runtime) bagField() goscript.Field {
	return goscript.Field{
		Get: func(vm *goscript.VM, v goscript.Value) (goscript.Value, error) {
			e, _ := entityOf(rt.entityType, v)
			d, err := rt.bagOf(e)
			if err != nil {
				return goscript.Value{}, err
			}
			return d.Value(), nil
		},
		Set: func(vm *goscript.VM, v, x goscript.Value) (goscript.Value, error) {
			e, _ := entityOf(rt.entityType, v)
			d, ok := x.AsDict()
			if !ok {
				return v, fmt.Errorf("cannot assign %s to script.Bag: want a dict", kindName(x))
			}
			return v, rt.setBag(e, d)
		},
	}
}

// bagOf returns the bag of e, creating it (queued) when e has none.
func (rt *Runtime) bagOf(e ecs.Entity) (*goscript.Dict, error) {
	if !rt.world.IsAlive(e) {
		return nil, fmt.Errorf("stale entity %v: it was despawned", e)
	}
	if b := ecs.GetCompOrNil[Bag](rt.world, e); b != nil {
		rt.readyBag(b)
		return b.dict, nil
	}
	ctx, err := rt.context("creating a bag")
	if err != nil {
		return nil, err
	}
	if d := rt.pending.get(ctx.Time.Tick, e); d != nil {
		return d, nil
	}
	d := goscript.NewDict()
	rt.pending.put(ctx.Time.Tick, e, d)
	queueBag(ctx.Commands, e, d)
	return d, nil
}

// readyBag gives a zero Bag (set from Go) a dict and turns the entities of
// a decoded one into the runtime's values, once.
func (rt *Runtime) readyBag(b *Bag) {
	if b.dict == nil {
		b.dict = goscript.NewDict()
	}
	if b.refs {
		b.refs = false
		rt.resolveBagRefs(b.dict.Value())
	}
}

// setBag replaces the bag of e with d: in place when e has one, else
// queued.
func (rt *Runtime) setBag(e ecs.Entity, d *goscript.Dict) error {
	if !rt.world.IsAlive(e) {
		return fmt.Errorf("stale entity %v: it was despawned", e)
	}
	if b := ecs.GetCompOrNil[Bag](rt.world, e); b != nil {
		b.dict = d
		return nil
	}
	ctx, err := rt.context("adding a bag")
	if err != nil {
		return err
	}
	rt.pending.put(ctx.Time.Tick, e, d)
	queueBag(ctx.Commands, e, d)
	return nil
}

// commander is the part of system.Commands a queued bag needs.
type commander interface{ Do(func(*ecs.World)) }

func queueBag(cmds commander, e ecs.Entity, d *goscript.Dict) {
	cmds.Do(func(w *ecs.World) {
		if w.IsAlive(e) && !ecs.HasComp[Bag](w, e) {
			ecs.SetComp(w, e, Bag{dict: d})
		}
	})
}

// sharedBagField is world.script.Bag: the Bag resource Install creates.
func sharedBagField() goscript.Field {
	return goscript.Field{
		Get: func(vm *goscript.VM, _ goscript.Value) (goscript.Value, error) {
			b := ecs.GetResourceOrNil[Bag](runtimeOf(vm).world)
			if b == nil {
				return goscript.Value{}, nil
			}
			runtimeOf(vm).readyBag(b)
			return b.dict.Value(), nil
		},
		Set: func(vm *goscript.VM, v, x goscript.Value) (goscript.Value, error) {
			d, ok := x.AsDict()
			if !ok {
				return v, fmt.Errorf("cannot assign %s to script.Bag: want a dict", kindName(x))
			}
			ecs.SetResource(runtimeOf(vm).world, &Bag{dict: d})
			return v, nil
		},
	}
}
