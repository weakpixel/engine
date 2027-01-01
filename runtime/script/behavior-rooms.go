package script

import (
	"encoding/json"
	"maps"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/room"
)

// Behaviors hear of a room change at two moments. RoomLeave runs at once,
// while the room is still there: a transition unloads it before the next Run,
// and its entities with it. RoomEnter waits for the next Run, when the game
// goes on and the new room's entities have spawned.

// followRooms makes the room director call leaveRoom. A game can install the
// director after the behaviors, so every Run asks.
func (rt *Runtime) followRooms() {
	d := ecs.GetResourceOrNil[room.Rooms](rt.world)
	if d == nil || d == rt.director {
		return
	}
	rt.director = d
	rt.behaviorQuery = rt.world.Query(CID_Behavior)
	d.BeforeLeave(rt.leaveRoom)
	d.RememberComponent(behaviorKey, rt.savedParams)
}

// behaviorKey is the component key of [Behavior].
const behaviorKey = "Script"

// savedParams returns the Script component with the values that the
// parameters of e have now, for an object that its room remembers
// (room.Remember). Entity parameters are left out: the room's entities are
// new when it loads again. So is an asset that has no key of a parameter,
// such as one read from a component.
func (rt *Runtime) savedParams(e ecs.Entity) (json.RawMessage, error) {
	b := ecs.GetCompOrNil[Behavior](rt.world, e)
	if b == nil {
		return nil, nil
	}
	params := maps.Clone(b.Params)
	if params == nil {
		params = map[string]any{}
	}
	if inst := b.inst; inst != nil && inst.entity == e && inst.script != nil && inst.version == inst.script.version {
		for i, p := range inst.script.params {
			if v := rt.paramOverride(p.Type, inst.params[i]); v != nil {
				params[p.Name] = v
			}
		}
	}
	if len(params) == 0 {
		return nil, nil
	}
	return json.Marshal(map[string]any{"Params": params})
}

// paramOverride is the value v of a parameter of type t as Params holds it,
// nil for one that Params cannot hold.
func (rt *Runtime) paramOverride(t ParamType, v goscript.Value) any {
	if !t.IsAsset() {
		return paramJSON(v)
	}
	h := handleTypeNamed(string(t))
	for k, r := range rt.keyAssets {
		if k.h == h && goscript.Equal(h.refValue(r), v) {
			return k.key
		}
	}
	return nil
}

// leaveRoom calls RoomLeave for every behavior entity that travels or belongs
// to the room left, whatever its scene. One whose script never ran has
// nothing to end, so it is not called.
func (rt *Runtime) leaveRoom(ev room.Left) {
	if rt.disabled {
		return
	}
	cur := rt.behaviorQuery.Cursor()
	for cur.Next() {
		e := cur.Entity()
		b := cur.Comp(0).(*Behavior)
		inst := b.inst
		if inst == nil || inst.entity != e || !(rt.director.Travels(e) || rt.director.Of(e) == ev.Room) {
			continue
		}
		s := inst.script
		if s == nil || s.mod == nil || s.roomLeave == nil {
			continue
		}
		if inst.version != s.version {
			// Reloaded since the entity ran, in a scene that is paused.
			inst.version = s.version
			rt.buildParams(inst, b)
		}
		args := [2]goscript.Value{entityValue(rt.entityType, e), goscript.String(ev.To)}
		rt.callBehavior(rt.callbackContext(rt.engine.SceneOf(e)), inst, s.roomLeave, args[:])
	}
}

// roomEntered returns the last room entered since the last call, or nil. It
// asks the director instead of reading the events, because those of a
// transition are gone when it stops holding StageSimulate.
func (r *behaviorRunner) roomEntered() *room.Entered {
	d := ecs.GetResourceOrNil[room.Rooms](r.rt.world)
	if d == nil {
		return nil
	}
	ev, n := d.LastEntered()
	if n == r.entries {
		return nil
	}
	r.entries = n
	return &ev
}

// enterRoom calls RoomEnter for every behavior entity of the scene that
// travels or belongs to the room entered.
func (r *behaviorRunner) enterRoom(ctx *game.Context, ev *room.Entered) {
	d := ecs.GetResource[room.Rooms](r.rt.world)
	cur := r.query.Cursor()
	for cur.Next() {
		if e := cur.Entity(); d.Travels(e) || d.Of(e) == ev.Room {
			r.args[1] = goscript.String(ev.From)
			r.handle(ctx, e, func(s *behaviorScript) *goscript.Func { return s.roomEnter }, 2)
		}
	}
}
