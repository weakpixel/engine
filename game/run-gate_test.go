package game

import (
	"testing"
	"time"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/tween"
)

// TestRunModes holds the rows of the table in
// doc/guide/engine/engine.md#what-runs-when for the engine-wide controls:
// a change to modeOf is a change to that table, in the same PR.
func TestRunModes(t *testing.T) {
	type modes [numStages]runMode // input, simulate, camera, post
	tests := []struct {
		name                       string
		toolPaused, starting, held bool
		want                       modes
	}{
		{"normal", false, false, false, modes{runAll, runAll, runAll, runAll}},
		{"hold", false, false, true, modes{runAll, runNone, runAll, runAll}},
		{"startup screen", false, true, false, modes{runEngine, runNone, runNone, runNone}},
		{"tool pause", true, false, false, modes{runEdit, runEdit, runEdit, runEdit}},
		{"tool pause and hold", true, false, true, modes{runEdit, runNone, runEdit, runEdit}},
		{"tool pause and startup screen", true, true, false, modes{runEdit, runEdit, runEdit, runEdit}},
		{"startup screen and hold", false, true, true, modes{runEngine, runNone, runNone, runNone}},
		{"all three", true, true, true, modes{runEdit, runNone, runEdit, runEdit}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got modes
			for st := range numStages {
				got[st] = modeOf(st, tt.toolPaused, tt.starting, tt.held)
			}
			if got != tt.want {
				t.Fatalf("modes %v, want %v", got, tt.want)
			}
		})
	}
}

// stageCounter counts the ticks it ran in each game stage and records the
// last delta it saw. With edit set it is an EditRunner.
type stageCounter struct {
	ran   [numStages]int
	delta time.Duration
	edit  bool
}

type stageCounterRunner struct {
	c  *stageCounter
	st Stage
}

func (r stageCounterRunner) Run(ctx *system.Context) {
	r.c.ran[r.st]++
	r.c.delta = ctx.Time.Delta
}

func (r stageCounterRunner) RunsWhilePaused() bool { return r.c.edit }

func addCounter(add func(Stage, ...system.Runner), edit bool) *stageCounter {
	c := &stageCounter{edit: edit}
	for st := range numStages {
		add(st, stageCounterRunner{c: c, st: st})
	}
	return c
}

// TestWhatRunsWhen drives a real Engine through the rows of the table in
// doc/guide/engine/engine.md#what-runs-when and counts which game systems
// ran for one tick.
func TestWhatRunsWhen(t *testing.T) {
	all := [numStages]int{1, 1, 1, 1}
	none := [numStages]int{}
	simOff := [numStages]int{1, 0, 1, 1}
	inputOff := [numStages]int{0, 1, 1, 1}
	tests := []struct {
		name  string
		cfg   func(*Config)
		setup func(*Engine) // after the warm-up tick, before the counted one
		plain [numStages]int
		edit  [numStages]int
		zero  bool // the counted tick saw Delta == 0
		still bool // the engine's tweens did not run (camera stage)
	}{
		{name: "normal", plain: all, edit: all},
		{name: "covered scene", setup: func(e *Engine) {
			e.Push(NewScene("pause", SceneOptions{}))
		}, plain: none, edit: none},
		{name: "InputBelow false", setup: func(e *Engine) {
			e.Push(NewScene("overlay", SceneOptions{UpdateBelow: true}))
		}, plain: inputOff, edit: inputOff},
		{name: "hold", setup: func(e *Engine) { e.Hold() }, plain: simOff, edit: simOff},
		{name: "startup screen", cfg: func(c *Config) {
			c.Startup = &StartupConfig{MinDuration: time.Hour}
		}, plain: none, edit: none, still: true},
		{name: "tool pause", cfg: func(c *Config) {
			c.Tool = &testTool{script: []TickMode{TickRun, TickPause}}
		}, plain: none, edit: all, still: true},
		{name: "tool pause and hold", cfg: func(c *Config) {
			c.Tool = &testTool{script: []TickMode{TickRun, TickPause}}
		}, setup: func(e *Engine) { e.Hold() }, plain: none, edit: [numStages]int{1, 0, 1, 1}, still: true},
		{name: "tool step", cfg: func(c *Config) {
			c.Tool = &testTool{script: []TickMode{TickRun, TickStep}}
		}, plain: all, edit: all},
		{name: "time scale 0", setup: func(e *Engine) { e.SetTimeScale(0) }, plain: all, edit: all, zero: true, still: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Config{}
			if tt.cfg != nil {
				tt.cfg(&cfg)
			}
			e := newCameraEngine(t, cfg)
			plain := addCounter(e.AddRunner, false)
			edit := addCounter(e.AddRunner, true)
			update(t, e, 1)
			if tt.setup != nil {
				tt.setup(e)
			}
			en := ecs.NewEntity1(e.World(), gfx.Transform{})
			tween.To(e.Tweens(), en, tween.Pos, gfx.Vec2{X: 100}, 1)
			plain.ran, edit.ran = [numStages]int{}, [numStages]int{}
			update(t, e, 1)
			if moved := ecs.GetComp[gfx.Transform](e.World(), en).Pos.X != 0; moved == tt.still {
				t.Fatalf("tweens moved %v, want %v", moved, !tt.still)
			}
			if plain.ran != tt.plain || edit.ran != tt.edit {
				t.Fatalf("ran: plain %v, EditRunner %v; want %v, %v", plain.ran, edit.ran, tt.plain, tt.edit)
			}
			if tt.zero && plain.delta != 0 {
				t.Fatalf("Delta %v at time scale 0, want 0", plain.delta)
			}
		})
	}
}

// TestHoldTakenInInputAppliesSameTick: the simulate stage reads the hold
// when it runs, so a Hold taken in StageInput holds StageSimulate of the
// same tick.
func TestHoldTakenInInputAppliesSameTick(t *testing.T) {
	e := newCameraEngine(t, Config{})
	held := false
	e.AddSystem(StageInput, func(*system.Context) {
		if !held {
			held = true
			e.Hold()
		}
	})
	sim := 0
	e.AddSystem(StageSimulate, func(*system.Context) { sim++ })
	update(t, e, 2)
	if sim != 0 {
		t.Fatalf("simulate ran %d times after a Hold in the input stage, want 0", sim)
	}
}

// TestToolPausedHeldTickNoAllocs: a tick under a Tool pause and a Hold
// allocates nothing.
func TestToolPausedHeldTickNoAllocs(t *testing.T) {
	tool := &testTool{}
	e := newCameraEngine(t, Config{Tool: tool})
	addCounter(e.AddRunner, true)
	addCounter(e.AddRunner, false)
	e.Hold()
	update(t, e, 3)
	tool.script = make([]TickMode, 200)
	for i := range tool.script {
		tool.script[i] = TickPause
	}
	if got := testing.AllocsPerRun(50, func() { e.Update() }); got > 0 {
		t.Fatalf("paused, held tick allocates %v", got)
	}
}
