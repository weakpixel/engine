package script

import (
	"fmt"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/camera"
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/runtime/physics"
	"github.com/weakpixel/engine/runtime/speech"
)

// Behaviors returns the game system that runs behaviors: the scripts of the
// entities with a [Behavior] that its scene owns ([game.Engine.SceneOf]).
// Add it to StageSimulate of the root, and of every scene whose entities
// have behaviors, where it fits against the other systems:
//
//	e.AddRunner(game.StageSimulate, "input", input)
//	e.AddRunner(game.StageSimulate, "behaviors", script.Behaviors())
//	e.AddRunner(game.StageSimulate, "physics", game.Wrap(phys))
//
// Every Run, for each behavior entity of the scene, it calls the script's
//
//   - Spawn(self) the first time it runs the entity's script, before its
//     Update;
//   - Update(self, dt) with ctx.Time.Dt;
//   - Despawn(self) once the entity is dead or lost its Behavior, at the
//     end of a Run; a dead self fails component access, so the function is
//     for the script's own bookkeeping (world.Alive(self) tells which);
//
// and before those, for the tick's collision events whose Self is such an
// entity, Enter(self, other), Stay(self, other) and Exit(self, other)
// (collision.Enter, Stay, Exit) and Impact(self, other, speed, normal)
// (physics.Impact; a script may leave out the last parameters), with other
// nil for a tile grid, and for the speech events of such an entity (a line it says, a dialogue
// box it is) Speech(self, kind, line) with the speech.EventKind and the
// line number of speech.Event. When the room director leaves or enters a
// room, RoomLeave(self, to) and RoomEnter(self, from) run, with the id of
// the other room, for the entities of that room (room.Rooms.Of) and for the
// travelers and what hangs on them. RoomLeave runs at the moment the room is
// left, outside a Run: its entities still live, also when a transition is
// about to unload them. It only runs for an entity whose script has spawned.
// When the camera goes into or out of a camera zone, ZoneEnter(self, other)
// and ZoneLeave(self, other) run for the zone, with the entity the camera
// follows as other, and for that entity, with the zone.
//
// Every function is optional. Each call runs with the entity's parameters
// ([Behavior.Params] over the script's defaults) swapped in.
//
// A script's module (its lowercase top-level vars) is shared by every
// entity that runs it, in every scene. When the file is reloaded, the next
// Run loads it again with fresh top-level vars and rebuilds each entity's
// parameters; Spawn does not run again, and bags keep their data.
//
// [Runtime.SetEnabled] turns every such runner off and on.
//
// Runtime errors go to Config.OnError with the script position and the
// entity; the entity runs again next tick. Bad parameters and overrides go
// to game.Config.OnAssetError. Init panics with "script: Install was not
// called for this Engine" when the Engine has no runtime.
func Behaviors() game.Runner { return &behaviorRunner{} }

// addHooks declares the parameter types of the functions behaviors and
// the runtime call, so a behavior's self is an Entity and dt a float
// without annotations.
func (rt *Runtime) addHooks(env *goscript.Env) {
	entity := goscript.HostValueType(rt.entityType)
	env.Hook("behavior", "Spawn", entity)
	env.Hook("behavior", "Update", entity, goscript.ValueType{Kind: goscript.KindFloat})
	env.Hook("behavior", "Despawn", entity)
	for _, event := range []string{"Enter", "Stay", "Exit"} {
		env.Hook("behavior", event, entity, entity)
	}
	env.Hook("behavior", "Impact", entity, entity, goscript.ValueType{Kind: goscript.KindFloat}, goscript.HostValueType(Vec2Type))
	id := goscript.ValueType{Kind: goscript.KindString}
	env.Hook("behavior", "RoomEnter", entity, id)
	env.Hook("behavior", "RoomLeave", entity, id)
	env.Hook("behavior", "ZoneEnter", entity, entity)
	env.Hook("behavior", "ZoneLeave", entity, entity)
	env.Hook("behavior", "Speech", entity, goscript.ValueType{}, goscript.ValueType{Kind: goscript.KindInt})
}

// behaviorRunner is the game.Runner of one scene's behaviors.
type behaviorRunner struct {
	rt    *Runtime
	query ecs.Query
	// instances are the entities this runner has spawned, for Despawn.
	instances []*instance
	// revision is the World's structural revision at the last Despawn
	// sweep: without a structural change no behavior can have gone.
	revision uint64

	enter  *system.EventReader[collision.Enter]
	stay   *system.EventReader[collision.Stay]
	exit   *system.EventReader[collision.Exit]
	impact *system.EventReader[physics.Impact]
	speech *system.EventReader[speech.Event]

	// entries counts the rooms entered that the behaviors were told of
	// (room.Rooms.LastEntered).
	entries uint64
	// zone is the camera zone the behaviors were told of.
	zone camera.ZoneEntered

	args [4]goscript.Value
}

// instance is the runner's state for one entity.
type instance struct {
	entity ecs.Entity
	script *behaviorScript
	// version is the module version params were built for.
	version uint32
	// params are the entity's parameter values, swapped into the module
	// around each call.
	params []goscript.Value
}

// behaviorScript is one script file run as a behavior: its module and
// entry points, shared by every entity and runner of the runtime.
type behaviorScript struct {
	h       gfx.ScriptHandle
	key     string
	version uint32 // of the loaded module; 0: none
	tick    uint64 // when the version was last checked, plus one
	mod     *goscript.Module
	params  []Param

	spawn, update, despawn    *goscript.Func
	enter, stay, exit, impact *goscript.Func
	speech                    *goscript.Func
	roomEnter, roomLeave      *goscript.Func
	zoneEnter, zoneLeave      *goscript.Func
}

// Init finds the runtime and builds the query and event readers.
func (r *behaviorRunner) Init(ctx *game.Context) {
	r.rt = Of(ctx.World)
	if r.rt == nil {
		panic(errNotInstalled.Error())
	}
	r.query = ctx.World.Query(CID_Behavior)
	r.enter = system.NewEventReader[collision.Enter](ctx.World)
	r.stay = system.NewEventReader[collision.Stay](ctx.World)
	r.exit = system.NewEventReader[collision.Exit](ctx.World)
	r.impact = system.NewEventReader[physics.Impact](ctx.World)
	r.speech = system.NewEventReader[speech.Event](ctx.World)
	r.roomEntered() // those before the runner ran are not news
}

// Run dispatches the events, then calls Update, then Despawn. With the
// runtime disabled (Runtime.SetEnabled) it only drops the tick's events.
func (r *behaviorRunner) Run(ctx *game.Context) {
	if r.rt == nil {
		return
	}
	r.rt.pollLibraries()
	r.rt.followRooms()
	if r.rt.disabled {
		r.dropEvents()
		return
	}
	r.events(ctx)
	cur := r.query.Cursor()
	for cur.Next() {
		e := cur.Entity()
		if ctx.Engine.SceneOf(e) != ctx.Scene {
			continue
		}
		b := cur.Comp(0).(*Behavior)
		inst := r.instanceOf(ctx, e, b)
		if inst == nil || inst.script.update == nil {
			continue
		}
		r.args[0] = entityValue(r.rt.entityType, e)
		r.args[1] = goscript.Float(float64(ctx.Time.Dt))
		r.rt.callBehavior(ctx, inst, inst.script.update, r.args[:2])
	}
	r.sweep(ctx)
}

// events calls the handlers of the tick's room, camera zone, collision, physics and
// speech events.
func (r *behaviorRunner) events(ctx *game.Context) {
	if ev := r.roomEntered(); ev != nil {
		r.enterRoom(ctx, ev)
	}
	r.followZone(ctx)
	for ev := range r.enter.Read() {
		r.handlePair(ctx, ev.Self, ev.Other, func(s *behaviorScript) *goscript.Func { return s.enter })
	}
	for ev := range r.stay.Read() {
		r.handlePair(ctx, ev.Self, ev.Other, func(s *behaviorScript) *goscript.Func { return s.stay })
	}
	for ev := range r.exit.Read() {
		r.handlePair(ctx, ev.Self, ev.Other, func(s *behaviorScript) *goscript.Func { return s.exit })
	}
	for ev := range r.impact.Read() {
		r.handleImpact(ctx, &ev)
	}
	for ev := range r.speech.Read() {
		r.args[1] = goscript.Int(int64(ev.Kind))
		r.args[2] = goscript.Int(int64(ev.Line))
		r.handle(ctx, ev.Entity, func(s *behaviorScript) *goscript.Func { return s.speech }, 3)
	}
}

// dropEvents reads the tick's events without handling them, so that
// turning scripts on again does not deliver stale ones. The camera zone is
// no event here: followZone compares it when scripts run again.
func (r *behaviorRunner) dropEvents() {
	for range r.enter.Read() {
	}
	for range r.stay.Read() {
	}
	for range r.exit.Read() {
	}
	for range r.impact.Read() {
	}
	for range r.speech.Read() {
	}
	r.roomEntered()
}

// handlePair calls a handler of two entities, Enter(self, other) and the
// like.
func (r *behaviorRunner) handlePair(ctx *game.Context, self, other ecs.Entity, pick func(*behaviorScript) *goscript.Func) {
	r.args[1] = r.rt.EntityValue(other) // nil for a tile grid
	r.handle(ctx, self, pick, 2)
}

// handleImpact calls Impact(self, other, speed, normal), with as many of
// the arguments as the script's function takes.
func (r *behaviorRunner) handleImpact(ctx *game.Context, ev *physics.Impact) {
	inst := r.target(ctx, ev.Self)
	if inst == nil || inst.script.impact == nil {
		return
	}
	f := inst.script.impact
	n := len(r.args)
	if !f.Variadic() {
		n = min(n, f.NumParams())
	}
	r.args[0] = entityValue(r.rt.entityType, ev.Self)
	r.args[1] = r.rt.EntityValue(ev.Other)
	r.args[2] = goscript.Float(float64(ev.Speed))
	r.args[3] = Vec2Value(ev.Normal)
	r.rt.callBehavior(ctx, inst, f, r.args[:n])
}

// handle calls the handler pick selects on self's script, if self is a
// behavior entity of the runner's scene, with self and the n-1 arguments
// the caller put in r.args[1:n].
func (r *behaviorRunner) handle(ctx *game.Context, self ecs.Entity, pick func(*behaviorScript) *goscript.Func, n int) {
	inst := r.target(ctx, self)
	if inst == nil {
		return
	}
	f := pick(inst.script)
	if f == nil {
		return
	}
	r.args[0] = entityValue(r.rt.entityType, self)
	r.rt.callBehavior(ctx, inst, f, r.args[:n])
}

// target returns the instance of self that an event goes to, or nil when
// self is not a behavior entity of the runner's scene or its script is not
// compiled.
func (r *behaviorRunner) target(ctx *game.Context, self ecs.Entity) *instance {
	if !r.rt.world.IsAlive(self) || ctx.Engine.SceneOf(self) != ctx.Scene {
		return nil
	}
	b := ecs.GetCompOrNil[Behavior](r.rt.world, self)
	if b == nil {
		return nil
	}
	return r.instanceOf(ctx, self, b)
}

// instanceOf returns the entity's instance, ready to call: made (with
// Spawn called) the first time the entity runs a script, its parameters
// rebuilt after a reload. It returns nil while the script is not compiled.
func (r *behaviorRunner) instanceOf(ctx *game.Context, e ecs.Entity, b *Behavior) *instance {
	s := r.rt.behaviorScript(ctx, b.File)
	if s == nil || s.mod == nil {
		return nil
	}
	inst := b.inst
	if inst == nil || inst.entity != e {
		// New, or a copy of another entity's component.
		inst = &instance{entity: e}
		b.inst = inst
		r.instances = append(r.instances, inst)
	}
	if inst.script == s && inst.version == s.version {
		return inst
	}
	spawn := inst.script != s
	inst.script, inst.version = s, s.version
	r.rt.buildParams(inst, b)
	if spawn && s.spawn != nil {
		r.args[0] = entityValue(r.rt.entityType, e)
		r.rt.callBehavior(ctx, inst, s.spawn, r.args[:1])
	}
	return inst
}

// sweep calls Despawn for the instances whose entity died or lost its
// Behavior, and forgets them. It only looks when the World changed
// structurally since the last sweep.
func (r *behaviorRunner) sweep(ctx *game.Context) {
	rev := r.rt.world.Revision()
	if rev == r.revision {
		return
	}
	r.revision = rev
	keep := r.instances[:0]
	for _, inst := range r.instances {
		if r.rt.world.IsAlive(inst.entity) {
			if b := ecs.GetCompOrNil[Behavior](r.rt.world, inst.entity); b != nil && b.inst == inst {
				keep = append(keep, inst)
				continue
			}
		}
		if f := inst.script.despawn; f != nil && inst.script.mod != nil {
			r.args[0] = entityValue(r.rt.entityType, inst.entity)
			r.rt.callBehavior(ctx, inst, f, r.args[:1])
		}
	}
	clear(r.instances[len(keep):])
	r.instances = keep
}

// callBehavior calls f with the entity's parameters swapped in, as an outermost
// script call, and reports an error with the entity.
func (rt *Runtime) callBehavior(ctx *game.Context, inst *instance, f *goscript.Func, args []goscript.Value) {
	mod := inst.script.mod
	outer := rt.begin(ctx)
	mod.SwapParams(inst.params)
	var res [1]goscript.Value
	_, err := f.Call(args, res[:])
	mod.SwapParams(inst.params)
	if outer {
		rt.end()
	}
	if err != nil {
		rt.onErr(fmt.Errorf("behavior %s, entity %d:%d: %w", inst.script.key, inst.entity.ID, inst.entity.Generation, err))
	}
}

// behaviorScript returns the runtime's state for script h, loading its
// module when the asset has a version not loaded yet; the version is
// checked once per tick.
func (rt *Runtime) behaviorScript(ctx *game.Context, h gfx.ScriptHandle) *behaviorScript {
	if h.IsZero() {
		return nil
	}
	s := rt.behaviors[h]
	if s == nil {
		s = &behaviorScript{h: h}
		if rt.behaviors == nil {
			rt.behaviors = map[gfx.ScriptHandle]*behaviorScript{}
		}
		rt.behaviors[h] = s
	}
	if s.tick == ctx.Time.Tick+1 {
		return s
	}
	s.tick = ctx.Time.Tick + 1
	store := StoreOf(rt.engine.Assets())
	v := store.Version(h)
	if v == s.version {
		return s
	}
	sc := store.Get(h)
	if !sc.DepsDone() {
		return s // the old version runs until the new one's assets are loaded
	}
	s.version = v
	s.key = store.Key(h).Path
	rt.loadBehavior(ctx, s, sc.Program)
	return s
}

// loadBehavior loads a new version of a behavior script. A version that
// fails to initialize leaves the script without a module until the next.
func (rt *Runtime) loadBehavior(ctx *game.Context, s *behaviorScript, prog *goscript.Program) {
	s.mod = nil
	if prog == nil {
		return
	}
	if err := checkUse(s.key, prog.Package()); err != nil {
		rt.onErr(err)
		return
	}
	outer := rt.begin(ctx)
	mod, err := rt.vm.Load(prog)
	if outer {
		rt.end()
	}
	if err != nil {
		rt.onErr(fmt.Errorf("behavior %s: %w", s.key, err))
		return
	}
	params, err := paramsOf(mod)
	if err != nil {
		rt.engine.ReportAssetError(fmt.Errorf("script: %w", err))
	}
	s.mod, s.params = mod, params
	s.spawn, s.update, s.despawn = mod.Func("Spawn"), mod.Func("Update"), mod.Func("Despawn")
	s.enter, s.stay, s.exit, s.impact = mod.Func("Enter"), mod.Func("Stay"), mod.Func("Exit"), mod.Func("Impact")
	s.speech = mod.Func("Speech")
	s.roomEnter, s.roomLeave = mod.Func("RoomEnter"), mod.Func("RoomLeave")
	s.zoneEnter, s.zoneLeave = mod.Func("ZoneEnter"), mod.Func("ZoneLeave")
}

// buildParams sets the instance's parameters: the script's defaults with
// the entity's overrides (Params, and Refs for entity parameters), asset
// keys loaded as handles. Bad overrides are reported and keep the default.
func (rt *Runtime) buildParams(inst *instance, b *Behavior) {
	s := inst.script
	if len(inst.params) != len(s.params) {
		inst.params = make([]goscript.Value, len(s.params))
	}
	for i := range s.params {
		inst.params[i] = s.params[i].Default
	}
	for name, x := range b.Params {
		i := paramIndex(s.params, name)
		if i < 0 {
			rt.engine.ReportAssetError(fmt.Errorf("script: %s, entity %d:%d: override %s: the script has no parameter %s", s.key, inst.entity.ID, inst.entity.Generation, name, name))
			continue
		}
		v, err := s.params[i].convert(x)
		if err == nil && s.params[i].Type.IsAsset() {
			key, _ := v.AsString()
			v, err = rt.paramAsset(s.params[i].Type, key)
		}
		if err != nil {
			rt.engine.ReportAssetError(fmt.Errorf("script: %s, entity %d:%d: override %s: %w", s.key, inst.entity.ID, inst.entity.Generation, name, err))
			continue
		}
		inst.params[i] = v
	}
	for name, e := range b.Refs {
		i := paramIndex(s.params, name)
		switch {
		case i < 0:
			rt.engine.ReportAssetError(fmt.Errorf("script: %s, entity %d:%d: reference %s: the script has no parameter %s", s.key, inst.entity.ID, inst.entity.Generation, name, name))
		case s.params[i].Type != ParamEntity:
			rt.engine.ReportAssetError(fmt.Errorf("script: %s, entity %d:%d: reference %s: the parameter is a %s, not an Entity", s.key, inst.entity.ID, inst.entity.Generation, name, s.params[i].Type))
		case e != ecs.Entity{}:
			inst.params[i] = entityValue(rt.entityType, e)
		}
	}
}

func paramIndex(ps []Param, name string) int {
	for i := range ps {
		if ps[i].Name == name {
			return i
		}
	}
	return -1
}

// ScriptParams returns the parameters of the behavior script h as loaded
// by a behavior runner: name, type, default and editor hints. It returns
// nil until a runner has run an entity with the script.
func (rt *Runtime) ScriptParams(h gfx.ScriptHandle) []Param {
	if s := rt.behaviors[h]; s != nil && s.mod != nil {
		return s.params
	}
	return nil
}
