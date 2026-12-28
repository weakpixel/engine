package game

import (
	"time"

	"github.com/weakpixel/ecs/system"
)

// Timing records how long each stage of the schedule, and each system of
// the game stages, took. It is on while the stats overlay shows
// [StatsTiming] or the frame log is open (see [Engine.timing]); off, a tick
// skips it with one branch per stage and one per game system. It never
// allocates: every number lives in a fixed field.
//
// Times are summed over windows of one second of ticks (TPS ticks). The
// overlay shows the last finished window, so its numbers change once a
// second and can be read; the frame log shows the last tick.

// schedStages are the names of the schedule's stages, in order: the engine's
// stages around the four game stages. buildSchedule adds them in this order.
var schedStages = [...]string{
	"assets", "snapshot",
	"input", "simulate", "runtime/camera", "post",
	"runtime/hierarchy", "runtime/anim", "render-prepare", "audio",
}

// numSchedStages is the number of stages in the schedule.
const numSchedStages = len(schedStages)

// sceneRunner is one game system of a scene: the runner, the name it was
// added with, its scene and its timing. The scene's stage lists and the
// engine's active lists share the same pointer, so the timing survives
// stack changes.
type sceneRunner struct {
	run    Runner
	name   string
	scene  *Scene
	timing runnerTiming
}

// engineRunner is one of the engine's own runners in a game stage (the
// input system, tweens, the follow camera), with a name for the timing page.
type engineRunner struct {
	run    system.Runner
	name   string
	timing runnerTiming
}

// runnerTiming sums the durations of one stage, system or Draw over a
// window. A sample from a new window first moves the current sums to last,
// so no pass over every runner is needed when a window ends: a runner that
// did not run keeps its old window, which [runnerTiming.closed] tells apart.
type runnerTiming struct {
	window   uint64
	sum, max time.Duration
	n        int

	lastWindow       uint64
	lastSum, lastMax time.Duration
	lastN            int
}

// add records one sample of d in window w. Windows only grow.
func (t *runnerTiming) add(d time.Duration, w uint64) {
	if t.window != w {
		t.lastWindow, t.lastSum, t.lastMax, t.lastN = t.window, t.sum, t.max, t.n
		t.window, t.sum, t.max, t.n = w, 0, 0, 0
	}
	t.sum += d
	t.max = max(t.max, d)
	t.n++
}

// closed returns the sum, maximum and sample count of window w, or zeros
// when nothing was recorded in it.
func (t *runnerTiming) closed(w uint64) (sum, mx time.Duration, n int) {
	switch w {
	case 0:
	case t.window:
		return t.sum, t.max, t.n
	case t.lastWindow:
		return t.lastSum, t.lastMax, t.lastN
	}
	return 0, 0, 0
}

// timingClock is the Engine's recording state.
type timingClock struct {
	// on is set while the overlay shows StatsTiming or the frame log is
	// open; see Engine.updateTiming. rec is on as it was when the current
	// Update began: the marks and stage runners read rec, so turning the
	// page on or off from a system never records half a tick.
	on, rec bool
	// ticks counts the recorded ticks; window is the current window, from
	// 1 (0 means none, so a zero runnerTiming holds no window), and
	// windowLen its length in ticks.
	ticks     uint64
	window    uint64
	windowLen uint64

	// stageStart is when each schedule stage began in the current tick;
	// end is when the last one ended. stages holds each stage's time of
	// the last recorded tick, other the part of Update outside the
	// schedule, and update the whole Update.
	stageStart [numSchedStages]time.Time
	stages     [numSchedStages]time.Duration
	other      time.Duration

	stageTiming  [numSchedStages]runnerTiming
	otherTiming  runnerTiming
	updateTiming runnerTiming
	drawTiming   runnerTiming
}

// updateTiming turns recording on or off after the overlay page or the frame
// log changed.
func (e *Engine) updateTiming() {
	e.timing.on = e.statsPage == StatsTiming || e.frameLog != nil
}

// beginTimedTick starts a recorded tick: it advances the window.
func (e *Engine) beginTimedTick() {
	t := &e.timing
	if t.windowLen == 0 {
		t.windowLen = uint64(e.tps())
	}
	t.window = t.ticks/t.windowLen + 1
	t.ticks++
}

// markStage returns the system that starts schedule stage i: it notes the
// time while recording.
func (e *Engine) markStage(i int) system.System {
	return func(*system.Context) {
		if e.timing.rec {
			e.timing.stageStart[i] = time.Now()
		}
	}
}

// endTimedTick records the stage times of a tick whose Update began at
// began, ran the schedule until schedEnd and ended at end.
func (e *Engine) endTimedTick(began, schedEnd, end time.Time) {
	t := &e.timing
	for i := range numSchedStages {
		stop := schedEnd
		if i+1 < numSchedStages {
			stop = t.stageStart[i+1]
		}
		t.stages[i] = stop.Sub(t.stageStart[i])
		t.stageTiming[i].add(t.stages[i], t.window)
	}
	update := end.Sub(began)
	t.other = update - schedEnd.Sub(t.stageStart[0])
	t.otherTiming.add(t.other, t.window)
	t.updateTiming.add(update, t.window)
}
