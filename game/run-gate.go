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
type stageRunner struct {
	e      *Engine
	st     Stage
	engine []system.Runner
	// real is the stage's context with the unscaled delta, for the runners
	// of a PauseTime scene and above. It lives here, not on the stack:
	// passed to an interface method, a local copy would escape and
	// allocate every tick.
	real system.Context
}

// Init initializes the engine runners, then the root's runners, in order.
// The schedule only knows the stageRunner; scenes initialize their runners
// when pushed.
func (r *stageRunner) Init(ctx *system.Context) {
	for _, er := range r.engine {
		if in, ok := er.(system.Initializer); ok {
			in.Init(ctx)
		}
	}
	for _, sr := range r.e.root.runners[r.st] {
		if in, ok := sr.(system.Initializer); ok {
			in.Init(ctx)
		}
	}
}

func (r *stageRunner) Run(ctx *system.Context) {
	e := r.e
	switch modeOf(r.st, e.toolPaused, e.starting, e.holds > 0) {
	case runNone:
	case runEngine:
		for _, er := range r.engine {
			er.Run(ctx)
		}
	case runEdit:
		r.runScenes(ctx, e.editing[r.st], e.realEditFrom[r.st])
	default:
		for _, er := range r.engine {
			er.Run(ctx)
		}
		r.runScenes(ctx, e.active[r.st], e.realFrom[r.st])
	}
}

// runScenes runs rs; from the index from on, the runners see the unscaled
// tick (a PauseTime scene and those above it).
func (r *stageRunner) runScenes(ctx *system.Context, rs []system.Runner, from int) {
	for i, sr := range rs {
		if i == from {
			// A copy: the stage's own ctx keeps the scaled delta.
			r.real = *ctx
			r.real.Time.Delta = r.e.clock.Unscaled
			ctx = &r.real
		}
		sr.Run(ctx)
	}
}
