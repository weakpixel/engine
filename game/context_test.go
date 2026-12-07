package game

import (
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
)

// sceneProbe records the scene and engine of its Init and its last Run.
type sceneProbe struct {
	initScene, runScene *Scene
	runEngine           *Engine
	runs                int
}

func (p *sceneProbe) Init(ctx *Context) { p.initScene = ctx.Scene }
func (p *sceneProbe) Run(ctx *Context) {
	p.runScene, p.runEngine = ctx.Scene, ctx.Engine
	p.runs++
}

// TestContextScene: every game system sees the scene it was added to, in
// Init and in Run, for the root, a pushed scene and a stack where the root
// keeps updating under it.
func TestContextScene(t *testing.T) {
	e := newCameraEngine(t, Config{})
	root := &sceneProbe{}
	e.AddRunner(StageSimulate, "root probe", root)
	over := NewScene("over", SceneOptions{UpdateBelow: true})
	top := &sceneProbe{}
	over.AddRunner(StageSimulate, "top probe", top)
	update(t, e, 1)
	if root.initScene != e.Root() || root.runScene != e.Root() || root.runEngine != e {
		t.Fatalf("root runner: Init scene %v, Run scene %v, engine %p", root.initScene, root.runScene, root.runEngine)
	}

	e.Push(over)
	update(t, e, 1)
	if top.initScene != over || top.runScene != over || top.runEngine != e {
		t.Errorf("pushed runner: Init scene %v, Run scene %v", top.initScene, top.runScene)
	}
	if root.runScene != e.Root() || root.runs != 2 {
		t.Errorf("root runner under an UpdateBelow scene: scene %v, runs %d; want root, 2", root.runScene, root.runs)
	}
}

// TestContextEditScene: under a Tool pause, an EditRunner of a pushed scene
// still sees its own scene.
func TestContextEditScene(t *testing.T) {
	tool := &testTool{}
	e := newCameraEngine(t, Config{Tool: tool})
	s := NewScene("edited", SceneOptions{})
	var seen *Scene
	s.AddRunner(StageSimulate, "edit probe", editProbe{&seen})
	e.Push(s)
	tool.script = []TickMode{TickPause, TickPause}
	update(t, e, 2)
	if seen != s {
		t.Fatalf("edit runner saw scene %v, want %v", seen, s)
	}
}

type editProbe struct{ seen **Scene }

func (p editProbe) Run(ctx *Context)      { *p.seen = ctx.Scene }
func (p editProbe) RunsWhilePaused() bool { return true }

// TestContextSpawn: ctx.Spawn returns the entity it creates at the end of
// the stage, and the scene owns it, so popping the scene deletes it. A
// Despawn queued in the same stage cancels a spawn.
func TestContextSpawn(t *testing.T) {
	e := newCameraEngine(t, Config{})
	s := NewScene("level", SceneOptions{})
	var spawned bool
	var returned, cancelled ecs.Entity
	s.AddSystem(StageSimulate, "spawn once", func(ctx *Context) {
		if !spawned {
			spawned = true
			returned = ctx.Spawn(gfx.Transform{Pos: gfx.Vec2{X: 7}})
			if ctx.World.IsAlive(returned) {
				t.Error("the spawned entity is alive before the stage ends")
			}
			cancelled = ctx.Spawn(gfx.Transform{Pos: gfx.Vec2{X: 8}})
			ctx.Commands.Despawn(cancelled)
		}
	})
	e.Push(s)
	update(t, e, 1)
	view := ecs.NewView1[gfx.Transform](e.World())
	var en ecs.Entity
	n := 0
	for id, tr := range view.Each() {
		if tr.Pos.X == 7 {
			en = id
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d spawned entities, want 1", n)
	}
	if en != returned {
		t.Fatalf("ctx.Spawn returned %v, the entity is %v", returned, en)
	}
	if e.World().IsAlive(cancelled) || e.World().IsReserved(cancelled) {
		t.Fatal("a spawn despawned in its stage exists")
	}
	e.Pop()
	update(t, e, 1)
	if e.World().IsAlive(en) {
		t.Fatal("entity spawned with ctx.Spawn survived the pop of its scene")
	}
}

// TestContextTime: Dt is Delta in seconds, Unscaled the fixed tick, and the
// systems of a PauseTime scene see the unscaled tick in Delta and Dt.
func TestContextTime(t *testing.T) {
	e := timeEngine(t, Config{})
	var root, pause Time
	e.AddSystem(StageSimulate, "read time", func(ctx *Context) { root = ctx.Time })
	p := NewScene("pause", SceneOptions{UpdateBelow: true, PauseTime: true})
	p.AddSystem(StageSimulate, "read time", func(ctx *Context) { pause = ctx.Time })
	e.SetTimeScale(0.5)
	update(t, e, 2)
	if root.Delta != testTick/2 || root.Dt != float32((testTick/2).Seconds()) || root.Unscaled != testTick || root.Tick != 1 {
		t.Fatalf("root Time = %+v, want Delta %v, Dt of it, Unscaled %v, Tick 1", root, testTick/2, testTick)
	}
	e.Push(p)
	update(t, e, 1)
	if root.Delta != 0 || root.Dt != 0 {
		t.Errorf("root under PauseTime: Time = %+v, want zero Delta and Dt", root)
	}
	if pause.Delta != testTick || pause.Dt != float32(testTick.Seconds()) {
		t.Errorf("PauseTime scene: Time = %+v, want the unscaled %v", pause, testTick)
	}
}

// worldProbe is a system.Runner that records what Wrap forwards.
type worldProbe struct {
	inits, runs int
	ctx         *system.Context
	edit        bool
}

func (p *worldProbe) Init(ctx *system.Context) { p.inits++ }
func (p *worldProbe) Run(ctx *system.Context)  { p.runs++; p.ctx = ctx }
func (p *worldProbe) RunsWhilePaused() bool    { return p.edit }

// TestWorldRunner: a wrapped system.Runner gets Init once and Run every
// tick with the ECS context of the same tick, and keeps its EditRunner.
func TestWorldRunner(t *testing.T) {
	e := newCameraEngine(t, Config{})
	p := &worldProbe{edit: true}
	var delta Time
	e.AddRunner(StageSimulate, "pause probe", Wrap(p))
	e.AddRunner(StageSimulate, "read time", System(func(ctx *Context) { delta = ctx.Time }))
	update(t, e, 3)
	if p.inits != 1 || p.runs != 3 {
		t.Fatalf("Init %d, Run %d times; want 1 and 3", p.inits, p.runs)
	}
	if p.ctx.World != e.World() || p.ctx.Time.Delta != delta.Delta || p.ctx.Time.Tick != delta.Tick {
		t.Errorf("wrapped runner saw %+v, game systems %+v", p.ctx.Time, delta)
	}
	if er, ok := Wrap(p).(EditRunner); !ok || !er.RunsWhilePaused() {
		t.Error("Wrap dropped the EditRunner")
	}
	if er := Wrap(&worldProbe{}).(EditRunner); er.RunsWhilePaused() {
		t.Error("Wrap of a runner that opts out runs while paused")
	}
	if er := Wrap(system.System(func(*system.Context) {})).(EditRunner); er.RunsWhilePaused() {
		t.Error("Wrap of a plain system runs while paused")
	}
	mustPanic(t, "game: nil system", func() { Wrap(nil) })
}

// TestContextTickNoAllocs: a tick with game systems in the root and a
// PauseTime scene, and a wrapped runner, allocates nothing.
func TestContextTickNoAllocs(t *testing.T) {
	e := newCameraEngine(t, Config{})
	sum := float32(0)
	e.AddSystem(StageSimulate, "sum dt", func(ctx *Context) { sum += ctx.Time.Dt })
	e.AddRunner(StageSimulate, "world probe", Wrap(&worldProbe{}))
	p := NewScene("pause", SceneOptions{UpdateBelow: true, PauseTime: true})
	p.AddSystem(StageSimulate, "sum dt", func(ctx *Context) { sum += ctx.Time.Dt })
	p.AddRunner(StagePost, "world probe", Wrap(&worldProbe{}))
	e.Push(p)
	update(t, e, 3)
	if n := testing.AllocsPerRun(50, func() { e.Update() }); n != 0 {
		t.Fatalf("tick allocates %v", n)
	}
}
