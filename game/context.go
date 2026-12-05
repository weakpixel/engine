package game

import (
	"time"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
)

// Context is what the Engine hands to every game system: the systems added
// with [Engine.AddSystem], [Engine.AddRunner], [Scene.AddSystem] and
// [Scene.AddRunner]. It carries the World, the stage's deferred commands, the
// tick's time, the Engine and the scene the system belongs to, so a system
// needs no constructor argument and no field to reach them.
//
// Rule for new fields: only what the Engine owns and refreshes for every
// call. State owned by the game (settings, score) lives in World resources.
//
// Lifetime: the Engine reuses one Context per game stage, which is what keeps
// a tick free of allocations. The pointer is valid only for the duration of
// the call it is passed to. Systems must not keep it, or its Commands or
// Time, after returning; keep ctx.Engine, ctx.Scene or ctx.World if they are
// needed later.
//
// The Engine's own systems, the extract and audio runners ([Engine.AddExtract],
// [Engine.AddAudioRunner]) and runners added through [Wrap] get the ECS's
// system.Context instead; [EngineOf] reaches the Engine from there.
type Context struct {
	// World is the Engine's World.
	World *ecs.World
	// Commands is the World's deferred-change buffer (system.CommandsOf).
	// The Engine applies it at the end of every stage.
	Commands *system.Commands
	// Time describes the current tick, as this system sees it.
	Time Time
	// Engine is the Engine that runs the system.
	Engine *Engine
	// Scene is the scene the system belongs to: [Engine.Root] for the
	// systems added to the Engine, the pushed scene for a scene's own.
	Scene *Scene

	// sys is the ECS context of the same call, for runners added through
	// Wrap. It points into the stage runner, so passing it on allocates
	// nothing.
	sys *system.Context
}

// Time is the timing of one tick as a game system sees it.
type Time struct {
	// Delta is the length of the tick in game time: the fixed tick times
	// the time scale. The systems of a scene with SceneOptions.PauseTime,
	// and of the scenes above it, see the unscaled tick instead, so a pause
	// menu keeps animating while the game stands still.
	Delta time.Duration
	// Dt is Delta in seconds, the factor most systems multiply speeds by.
	Dt float32
	// Unscaled is the fixed length of a tick, 1s/TPS, whatever the scale.
	Unscaled time.Duration
	// Tick is the index of the current tick: 0 for the first, then 1, 2,
	// and so on.
	Tick uint64
}

// System is one unit of game logic: a plain function. It runs on the
// Engine's goroutine. Structural changes made while a view is iterating
// panic in package ecs, so queue them with ctx.Commands or [Context.Spawn].
// See [Context] for the lifetime of ctx.
type System func(ctx *Context)

// Run calls f(ctx). It makes every System a [Runner].
func (f System) Run(ctx *Context) { f(ctx) }

// Runner is a game system that keeps state (prebuilt views, loaded handles)
// in a struct:
//
//	type Movement struct{ view ecs.View2[gfx.Transform, Velocity] }
//	func (m *Movement) Run(ctx *game.Context) { ... }
//
// A [System] is itself a Runner, so plain functions and structs mix freely.
// Runners of the ECS's own type (system.Runner) go through [Wrap].
type Runner interface {
	Run(ctx *Context)
}

// Initializer is an optional interface for a [Runner] that needs one-time
// setup: building views, loading assets, setting resources, queueing initial
// spawns. The Engine calls Init once per runner value: for the root's
// runners before the first tick, for a scene's when the scene is first
// pushed. ctx.Scene is the scene being set up.
type Initializer interface {
	Init(ctx *Context)
}

// Spawn queues creating an entity with values, like ctx.Commands.Spawn,
// makes ctx.Scene own it (popping the scene deletes it if it is still
// alive; owning has no effect for the root scene, which is never popped)
// and returns it. The entity is reserved now (ecs.World.ReserveEntity) and
// exists after the stage, so the caller may keep it or queue more changes
// for it, but not read it before; a Despawn queued before the stage ends
// cancels the spawn. The values are not copied, so the caller must not
// change the slice's contents before the stage ends. The call allocates
// (the variadic slice and the queued command).
func (c *Context) Spawn(values ...any) ecs.Entity {
	s := c.Scene
	e := c.World.ReserveEntity()
	c.Commands.Do(func(w *ecs.World) {
		if w.IsReserved(e) {
			w.SpawnReserved(e, values...)
			s.Own(e)
		}
	})
	return e
}

// Wrap makes a system.Runner from package ecs/system a [Runner], so it can be
// added to a stage with [Engine.AddRunner] or [Scene.AddRunner]. Use it for
// the systems of engine packages below game (physics, collision, animbody,
// hierarchy, particles, ...) and for Lua systems
// (github.com/weakpixel/contrib/lua). The wrapped runner gets the ECS's
// system.Context of the same call, with the same Time.Delta, and keeps its
// system.Initializer and [EditRunner].
//
// Panics with "game: nil system" for a nil r.
func Wrap(r system.Runner) Runner {
	if r == nil {
		panicf("nil system")
	}
	return worldRunner{r}
}

// worldRunner is the Runner that Wrap returns. It is a value, not a pointer:
// it holds only the interface, and the Engine stores it once, when it is
// added.
type worldRunner struct{ inner system.Runner }

func (w worldRunner) Run(ctx *Context) { w.inner.Run(ctx.sys) }

// Init forwards to the wrapped runner's system.Initializer, if it has one.
func (w worldRunner) Init(ctx *Context) {
	if in, ok := w.inner.(system.Initializer); ok {
		in.Init(ctx.sys)
	}
}

// RunsWhilePaused forwards to the wrapped runner's EditRunner, if it has one.
func (w worldRunner) RunsWhilePaused() bool {
	er, ok := w.inner.(EditRunner)
	return ok && er.RunsWhilePaused()
}

// fillContext sets c from the ECS context of a stage run or an Init call.
// Scene is left to the caller.
func (e *Engine) fillContext(c *Context, sys *system.Context) {
	c.World = sys.World
	c.Commands = sys.Commands
	c.Engine = e
	c.Time = Time{
		Delta:    sys.Time.Delta,
		Dt:       float32(sys.Time.Delta.Seconds()),
		Unscaled: e.clock.Unscaled,
		Tick:     sys.Time.Tick,
	}
	c.sys = sys
}
