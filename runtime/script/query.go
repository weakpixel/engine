package script

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/goscript"
)

// maxQueryComps bounds the components a query requires, and separately
// those it excludes, so its cache key is a fixed-size comparable value
// that a lookup builds without allocating.
const maxQueryComps = 8

// queryKey identifies a query: its required and excluded component IDs,
// sorted. The yield is only the entity, so the order the script listed the
// components in does not matter, and With is the same as listing a type in
// Query.
type queryKey struct {
	req, without   [maxQueryComps]ecs.ComponentID
	nreq, nwithout uint8
}

// query is a cached ECS query of a runtime. Its script value is a
// reference that never goes stale: queries live as long as the runtime.
type query struct {
	key queryKey
	q   ecs.Query
}

// addToKey adds the component types in args to key's required set, or its
// excluded set when without is set.
func (rt *Runtime) addToKey(key *queryKey, op string, args []goscript.Value, without bool) error {
	for i, a := range args {
		id, err := rt.componentID(a)
		if err != nil {
			return fmt.Errorf("%s: argument %d: %w", op, i+1, err)
		}
		ids, n := &key.req, &key.nreq
		if without {
			ids, n = &key.without, &key.nwithout
		}
		if int(*n) == maxQueryComps {
			return fmt.Errorf("%s: a query takes at most %d components in Query and With, and %d in Without", op, maxQueryComps, maxQueryComps)
		}
		other := key.without[:key.nwithout]
		if without {
			other = key.req[:key.nreq]
		}
		for _, o := range other {
			if o == id {
				return fmt.Errorf("%s: argument %d: component both required and excluded", op, i+1)
			}
		}
		if !sortedInsert(ids[:], int(*n), id) {
			return fmt.Errorf("%s: argument %d: component listed twice", op, i+1)
		}
		*n++
	}
	return nil
}

// queryValue returns the query of key, built on first use. After that the
// lookup is a map access with a fixed-size key: no allocation, so writing
// world.Query(...) inline in Update costs nothing per tick.
func (rt *Runtime) queryValue(key queryKey) goscript.Value {
	q := rt.queries[key]
	if q == nil {
		q = &query{key: key, q: rt.world.Query(key.req[:key.nreq]...)}
		if key.nwithout > 0 {
			q.q = q.q.Without(key.without[:key.nwithout]...)
		}
		rt.queries[key] = q
	}
	return rt.queryType.Ref(unsafe.Pointer(q), 0)
}

func (rt *Runtime) queryOf(v goscript.Value) *query {
	p, _, _ := rt.queryType.Deref(v)
	return (*query)(p)
}

// queryMethods are With and Without, which return the narrowed query.
// queryMethodTypes are the signatures of a query's methods, for the
// compiler's checks.
func (rt *Runtime) queryMethodTypes() map[string]goscript.Signature {
	narrow := goscript.Signature{Params: []goscript.ValueType{{}}, Variadic: true, Results: []goscript.ValueType{goscript.HostValueType(rt.queryType)}}
	return map[string]goscript.Signature{"With": narrow, "Without": narrow}
}

func (rt *Runtime) queryMethods() map[string]func(*goscript.Call) error {
	narrow := func(op string, without bool) func(*goscript.Call) error {
		return func(c *goscript.Call) error {
			key := rt.queryOf(c.Arg(0)).key
			if err := rt.addToKey(&key, op, c.Args()[1:], without); err != nil {
				return err
			}
			c.Return(rt.queryValue(key))
			return nil
		}
	}
	return map[string]func(*goscript.Call) error{
		"With":    narrow("Query.With", false),
		"Without": narrow("Query.Without", true),
	}
}

// queryRange starts `for e := range q`: it takes a cursor slot of the
// running call. The slots are reused from call to call, and a loop that
// runs to its end gives its slot back, so steady-state loops allocate
// nothing. The state is the slot (loopState).
func queryRange(vm *goscript.VM, v goscript.Value) (goscript.Value, error) {
	rt := runtimeOf(vm)
	q := rt.queryOf(v)
	if rt.ncursor == len(rt.cursors) {
		rt.cursors = append(rt.cursors, ecs.QueryCursor{})
	}
	rt.cursors[rt.ncursor] = q.q.Cursor()
	rt.ncursor++
	return goscript.Int(rt.loopState(rt.ncursor - 1)), nil
}

// loopState packs the slot of a loop with the number of times game ticks ran
// inside a script call ([Runtime.Outside]), so a loop that was open across
// such ticks is found: the scripts of those ticks reused its slot.
func (rt *Runtime) loopState(slot int) int64 { return int64(rt.outside)<<32 | int64(slot) }

// errLoopTicked is the error of a loop whose body ran ticks of the game.
var errLoopTicked = errors.New("the loop's body ran ticks of the game, which may have changed what it loops over: collect the entities in a list first")

// loopSlot returns the slot of a loop, or an error when ticks ran since it
// started.
func (rt *Runtime) loopSlot(state int64) (int, error) {
	if uint32(state>>32) != rt.outside {
		return 0, errLoopTicked
	}
	return int(uint32(state)), nil
}

// queryNext yields the next entity of the loop's cursor.
func queryNext(vm *goscript.VM, _ goscript.Value, state *goscript.Value) (goscript.Value, goscript.Value, bool, error) {
	rt := runtimeOf(vm)
	packed, _ := state.AsInt()
	slot, err := rt.loopSlot(packed)
	if err != nil {
		return goscript.Value{}, goscript.Value{}, false, err
	}
	cur := &rt.cursors[slot]
	if !cur.Next() {
		if slot == rt.ncursor-1 {
			rt.ncursor--
		}
		return goscript.Value{}, goscript.Value{}, false, nil
	}
	return entityValue(rt.entityType, cur.Entity()), goscript.Value{}, true, nil
}
