package game

import "github.com/weakpixel/ecs/system"

// runMode is what one game stage runs in one tick. The rules are the table
// in doc/guide/engine/engine.md#what-runs-when; TestRunModes holds the same
// rows, so a change to one is a change to the other.
type runMode uint8

const (
	// runAll runs the stage's engine runners, then the active scenes'.
	runAll runMode = iota
	// runEdit runs only the active scenes' EditRunners (a Tool pause).
	runEdit
	// runEngine runs only the stage's engine runners: the input system,
	// while the startup screen is up, so device state stays current for the
	// skip press.
	runEngine
	// runNone runs nothing (Engine.Hold, for StageSimulate).
	runNone
)

// modeOf decides what stage st runs. Hold wins over a Tool pause, and a Tool
// pause over the startup screen, which keeps only the engine's input system
// (tweens and the follow camera stop with the game). It is pure, so the whole table is tested
// without an Engine.
func modeOf(st Stage, toolPaused, starting, held bool) runMode {
	switch {
	case held && st == StageSimulate:
		return runNone
	case toolPaused:
		return runEdit
	case starting && st == StageInput:
		return runEngine
	case starting:
		return runNone
	}
	return runAll
}

// stageRunner is the one runner in each game stage slot of the schedule. It
// runs the slot's engine runners (the input system; tweens and the follow
// camera) and then the active scenes' runners, bottom to top, as modeOf
// says. The scene lists are rebuilt only when the stack changes (see
// rebuildActive), so a tick costs one switch per stage and allocates
// nothing. The mode is read when the stage runs, not once per tick, so a
// Hold taken in an earlier stage applies to StageSimulate of the same tick.
//
// The engine runners get the schedule's system.Context; the game's runners
// get a game Context with their scene.
type stageRunner struct {
	e      *Engine
	st     Stage
	engine []system.Runner
	// ctx is the game Context of the stage, with the scaled delta. real and
	// realSys are the game and ECS contexts with the unscaled delta, for
	// the runners of a PauseTime scene and above. They live here, not on
	// the stack: passed to an interface method, a local would escape and
	// allocate every tick.
	ctx     Context
	real    Context
	realSys system.Context
}

// Init initializes the engine runners, then the root's runners, in order.
// The schedule only knows the stageRunner; scenes initialize their runners
// when pushed.
func (r *stageRunner) Init(sys *system.Context) {
	for _, er := range r.engine {
		if in, ok := er.(system.Initializer); ok {
			in.Init(sys)
		}
	}
	r.e.fillContext(&r.ctx, sys)
	r.ctx.Scene = r.e.root
	for _, sr := range r.e.root.runners[r.st] {
		if in, ok := sr.(Initializer); ok {
			in.Init(&r.ctx)
		}
	}
}

func (r *stageRunner) Run(sys *system.Context) {
	e := r.e
	switch modeOf(r.st, e.toolPaused, e.starting, e.holds > 0) {
	case runNone:
	case runEngine:
		for _, er := range r.engine {
			er.Run(sys)
		}
	case runEdit:
		r.runScenes(sys, e.editing[r.st], e.editingScene[r.st], e.realEditFrom[r.st])
	default:
		for _, er := range r.engine {
			er.Run(sys)
		}
		r.runScenes(sys, e.active[r.st], e.activeScene[r.st], e.realFrom[r.st])
	}
}

// runScenes runs rs, each with its scene from scenes; from the index from
// on, the runners see the unscaled tick (a PauseTime scene and those above
// it).
func (r *stageRunner) runScenes(sys *system.Context, rs []Runner, scenes []*Scene, from int) {
	ctx := &r.ctx
	r.e.fillContext(ctx, sys)
	for i, sr := range rs {
		if i == from {
			// Copies: the stage's own contexts keep the scaled delta.
			r.realSys = *sys
			r.realSys.Time.Delta = r.e.clock.Unscaled
			r.e.fillContext(&r.real, &r.realSys)
			ctx = &r.real
		}
		ctx.Scene = scenes[i]
		sr.Run(ctx)
	}
}
