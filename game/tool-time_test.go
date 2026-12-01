package game

import (
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/particles/fxfile"
	"github.com/weakpixel/engine/render"
)

// TestToolPausedParticles: under a paused tool clock particles keep their
// count and place and emit nothing; they move again once it runs.
func TestToolPausedParticles(t *testing.T) {
	e := New(Config{NoAudio: true, Width: 64, Height: 32, Input: InputConfig{Source: &input.ManualSource{}},
		FS: fxFiles(fxfile.Emitter{Rate: 120, LifeMin: 10, LifeMax: 10, SpeedMin: 10, SpeedMax: 20})})
	defer e.Close()
	ent := spawnEmitter(t, e)
	update := func(n int) {
		t.Helper()
		for range n {
			if err := e.Update(); err != nil {
				t.Fatal(err)
			}
		}
	}
	update(5)
	e.ToolTime().Paused = true
	update(1)
	live := ecs.GetComp[gfx.Particles](e.World(), ent).Live
	first := *e.queue.At(0)
	update(30)
	if got := ecs.GetComp[gfx.Particles](e.World(), ent).Live; got != live {
		t.Errorf("Live = %d after 30 paused ticks, want %d", got, live)
	}
	if got := *e.queue.At(0); got != first {
		t.Errorf("a particle moved while paused: %+v, was %+v", got.Pos, first.Pos)
	}
	e.ToolTime().Paused = false
	update(5)
	if got := ecs.GetComp[gfx.Particles](e.World(), ent).Live; got <= live {
		t.Errorf("Live = %d after unfreezing, want more than %d", got, live)
	}
}

// TestToolPausedShaderTime: the clock behind the shader Time uniform stands
// still while the tool clock is paused.
func TestToolPausedShaderTime(t *testing.T) {
	e := New(Config{NoAudio: true})
	defer e.Close()
	e.Update()
	e.ToolTime().Paused = true
	at := e.clock.Elapsed
	for range 10 {
		e.Update()
	}
	if e.clock.Elapsed != at {
		t.Errorf("elapsed = %v after paused ticks, want %v", e.clock.Elapsed, at)
	}
	e.ToolTime().Paused = false
	e.Update()
	if e.clock.Elapsed <= at {
		t.Error("elapsed did not move after unfreezing")
	}
}

// shaderExtract queues one item with a shader every tick.
type shaderExtract struct{ sh gfx.ShaderHandle }

func (s *shaderExtract) Run(ctx *system.Context) {
	ecs.GetResource[render.Queue](ctx.World).Push(render.Item{Kind: render.KindRect, Shader: s.sh})
}

// TestFrameChangedToolPaused: with the tool clock paused, shader items and post
// passes change the frame only when they differ from the drawn one.
func TestFrameChangedToolPaused(t *testing.T) {
	g := &gateTool{draw: true}
	e := New(Config{NoAudio: true, Tool: g})
	defer e.Close()
	ex := &shaderExtract{sh: render.LoadShader(e.Assets().Global(), "fx/missing.kage")}
	e.AddExtract(ex)
	e.Post().Passes = []render.Pass{{Params: [4]float32{1}}}
	screen := ebiten.NewImage(8, 8)
	tick := func() {
		t.Helper()
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for !e.Assets().Global().Done() { // the shader load fails, with an asset event
		if time.Now().After(deadline) {
			t.Fatal("the shader load never ended")
		}
		tick()
		time.Sleep(time.Millisecond)
	}
	tick()
	e.Draw(screen)
	tick()
	if !e.FrameChanged() {
		t.Fatal("a running shader item and post pass report no change")
	}
	// The clock stops from the next tick on; the frame drawn after it is
	// the one that stands still.
	e.ToolTime().Paused = true
	tick()
	e.Draw(screen)
	tick()
	if e.FrameChanged() {
		t.Fatal("a paused frame that stands still reports a change")
	}
	for _, tc := range []struct {
		name   string
		change func()
		undo   func()
	}{
		{"pass params", func() { e.Post().Passes[0].Params[1] = 2 }, func() {}},
		{"pass added", func() { e.Post().Passes = append(e.Post().Passes, render.Pass{}) }, func() {}},
		{"final pass", func() { e.Post().Final = &render.Pass{} }, func() {}},
		{"final params", func() { e.Post().Final.Params[0] = 3 }, func() {}},
		{"final removed", func() { e.Post().Final = nil }, func() {}},
		{"shader item", func() { ex.sh = gfx.ShaderHandle{} }, func() {}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.change()
			tick()
			if !e.FrameChanged() {
				t.Errorf("a changed %s is not reported", tc.name)
			}
			e.Draw(screen)
			tick()
			if e.FrameChanged() {
				t.Errorf("still changed after drawing the new %s", tc.name)
			}
		})
	}
}

// TestToolPausedTickNoAllocs: a paused tick with particles, and FrameChanged on
// it, allocate nothing (hot paths are 0 allocs/op).
func TestToolPausedTickNoAllocs(t *testing.T) {
	if testing.CoverMode() != "" || raceEnabled {
		t.Skip("instrumentation allocates")
	}
	g := &gateTool{draw: true}
	e := New(Config{NoAudio: true, Tool: g, Width: 64, Height: 32, Input: InputConfig{Source: &input.ManualSource{}},
		FS: fxFiles(fxfile.Emitter{Rate: 600, LifeMin: 5, LifeMax: 5, SpeedMax: 20, Max: 300})})
	defer e.Close()
	spawnEmitter(t, e)
	e.Post().Passes = []render.Pass{{Params: [4]float32{1}}}
	for range 60 {
		e.Update()
	}
	e.ToolTime().Paused = true
	screen := ebiten.NewImage(8, 8)
	e.Update()
	e.Draw(screen)
	if n := testing.AllocsPerRun(20, func() {
		e.Update()
		e.FrameChanged()
	}); n != 0 {
		t.Fatalf("allocs per paused tick = %v, want 0", n)
	}
}

// TestToolTimeStepAndScale: Step runs paused ticks at the tool scale and is
// counted down; the tool scale multiplies the game's.
func TestToolTimeStepAndScale(t *testing.T) {
	e := timeEngine(t, Config{})
	an := spawnAnimated(t, e)
	tt := e.ToolTime()
	tt.Paused, tt.Step, tt.Scale = true, 2, 2
	update(t, e, 5)
	if got := animTime(e, an); got != 4*testTick || tt.Step != 0 {
		t.Fatalf("Animator.Time = %v, Step = %d after two steps at scale 2; want %v and 0", got, tt.Step, 4*testTick)
	}
	tt.Paused = false
	e.SetTimeScale(0.25)
	update(t, e, 2)
	if got := e.Time().Scale; got != 0.5 {
		t.Errorf("effective scale = %v, want 0.25 x 2", got)
	}
	if e.TimeScale() != 0.25 {
		t.Errorf("TimeScale = %v, want the game's 0.25", e.TimeScale())
	}
}
