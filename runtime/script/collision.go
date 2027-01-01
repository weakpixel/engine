package script

import (
	"fmt"
	"reflect"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/xmath"
)

// hit is one result of a collision query: the entity, and for a contact
// its normal.
type hit struct {
	e      ecs.Entity
	normal xmath.Vec2
}

// hitsType is the value collision.QueryPoint, QueryRect and Contacts
// return: an inline slot index into the runtime's result lists, ranged as
// `for e := range ...` or, for contacts, `for other, normal := range ...`.
//
// The queries are Go iterators (iter.Seq). Pulling one item at a time from
// the VM would need iter.Pull, which allocates, so a call runs the Go
// iterator to its end into a list of the running call instead. The lists
// are reused from call to call (one per open loop, like query cursors), so
// a steady-state loop allocates nothing. A result is a snapshot: what the
// loop body changes does not affect it, as the Space only changes when the
// collision system runs.
var hitsType = &goscript.Type{Name: "Hits", Inline: true}

func init() {
	hitsType.Range = func(*goscript.VM, goscript.Value) (goscript.Value, error) {
		return goscript.Int(0), nil
	}
	hitsType.Next = hitsNext
	hitsType.Methods = map[string]func(*goscript.Call) error{
		"Len": func(c *goscript.Call) error {
			rt := runtimeOf(c.VM())
			bits, _ := hitsType.Bits(c.Arg(0))
			slot, err := rt.loopSlot(int64(bits))
			if err != nil {
				return err
			}
			c.Return(goscript.Int(int64(len(rt.hits[slot]))))
			return nil
		},
	}
}

// newHits takes a result list of the running call and returns it empty
// with its value.
func (rt *Runtime) newHits() (*[]hit, goscript.Value) {
	if rt.nhits == len(rt.hits) {
		rt.hits = append(rt.hits, nil)
	}
	slot := rt.nhits
	rt.nhits++
	rt.hits[slot] = rt.hits[slot][:0]
	return &rt.hits[slot], hitsType.Make(uint64(rt.loopState(slot)))
}

// hitsNext yields the next result. The state is the index of the next
// item. A loop that ends gives the list back when it is the last one taken.
func hitsNext(vm *goscript.VM, v goscript.Value, state *goscript.Value) (goscript.Value, goscript.Value, bool, error) {
	rt := runtimeOf(vm)
	bits, _ := hitsType.Bits(v)
	slot, err := rt.loopSlot(int64(bits))
	if err != nil {
		return goscript.Value{}, goscript.Value{}, false, err
	}
	i, _ := state.AsInt()
	if slot >= len(rt.hits) || int(i) >= len(rt.hits[slot]) {
		if slot == rt.nhits-1 {
			rt.nhits--
		}
		return goscript.Value{}, goscript.Value{}, false, nil
	}
	*state = goscript.Int(i + 1)
	h := rt.hits[slot][i]
	return rt.EntityValue(h.e), Vec2Value(h.normal), true, nil
}

var rectRType = reflect.TypeFor[xmath.Rect]()

// overlapOptions is collision.OverlapOptions in scripts.
var overlapOptions = structTypeOf(reflect.TypeFor[collision.OverlapOptions](), "collision.OverlapOptions")

// addCollision registers the types Hits and collision.OverlapOptions, and
// collision.QueryPoint, QueryRect, Overlaps and Contacts.
func (rt *Runtime) addCollision(env *goscript.Env) {
	env.Type(hitsType)
	env.Type(overlapOptions.t)
	categories := func(c *goscript.Call, fn string, i int) (collision.Categories, error) {
		n, err := c.Int(i)
		if err != nil {
			return 0, fmt.Errorf("%s: argument %d: want collision categories (int), got %s", fn, i+1, kindName(c.Arg(i)))
		}
		return collision.Categories(n), nil
	}
	env.Func("collision.QueryPoint", func(c *goscript.Call) error {
		const fn = "collision.QueryPoint"
		p, ok := AsVec2(c.Arg(0))
		if !ok {
			return fmt.Errorf("%s: argument 1: want Vec2, got %s", fn, kindName(c.Arg(0)))
		}
		m, err := categories(c, fn, 1)
		if err != nil {
			return err
		}
		list, v := rt.newHits()
		for e := range collision.SpaceOf(rt.world).QueryPoint(p, m) {
			*list = append(*list, hit{e: e})
		}
		c.Return(v)
		return nil
	})
	env.Func("collision.QueryRect", func(c *goscript.Call) error {
		const fn = "collision.QueryRect"
		rp, err := rt.Struct(rectRType, c.Arg(0))
		if err != nil {
			return fmt.Errorf("%s: argument 1: want Rect, got %s", fn, kindName(c.Arg(0)))
		}
		r := *(*xmath.Rect)(rp)
		m, err := categories(c, fn, 1)
		if err != nil {
			return err
		}
		list, v := rt.newHits()
		for e := range collision.SpaceOf(rt.world).QueryRect(r, m) {
			*list = append(*list, hit{e: e})
		}
		c.Return(v)
		return nil
	})
	// Overlaps is registered here and not with +script:export, because its
	// options may be left out.
	env.TypedFunc("collision.Overlaps", goscript.Signature{
		Params:   []goscript.ValueType{rectKind.typ, {Kind: goscript.KindInt}, goscript.HostValueType(overlapOptions.t)},
		Results:  []goscript.ValueType{{Kind: goscript.KindBool}},
		Variadic: true,
	}, func(c *goscript.Call) error {
		const fn = "collision.Overlaps"
		if n := len(c.Args()); n != 2 && n != 3 {
			return fmt.Errorf("%s: want 2 or 3 arguments, got %d", fn, n)
		}
		area, err := rectKind.from(c.VM(), c.Arg(0))
		if err != nil {
			return fmt.Errorf("%s: argument 1: %w", fn, err)
		}
		m, err := categories(c, fn, 1)
		if err != nil {
			return err
		}
		var opts collision.OverlapOptions
		if len(c.Args()) == 3 {
			p, _, err := overlapOptions.ptr(c.VM(), c.Arg(2))
			if err != nil {
				return fmt.Errorf("%s: argument 3: %w", fn, err)
			}
			opts = *(*collision.OverlapOptions)(p)
		}
		c.Return(goscript.Bool(collision.SpaceOf(rt.world).Overlaps(area, m, opts)))
		return nil
	})
	env.Func("collision.Contacts", func(c *goscript.Call) error {
		e, ok := entityOf(rt.entityType, c.Arg(0))
		if !ok {
			return fmt.Errorf("collision.Contacts: argument 1: want Entity, got %s", kindName(c.Arg(0)))
		}
		list, v := rt.newHits()
		for _, ct := range collision.SpaceOf(rt.world).Contacts(e) {
			*list = append(*list, hit{e: ct.Other, normal: ct.Normal})
		}
		c.Return(v)
		return nil
	})
}
