package game

import (
	"time"

	"github.com/weakpixel/engine/gfx"
)

// SetTimeScale sets the game's time scale: 1 is normal speed, 0.5 slow
// motion, 0 stops time (hit-stop: set 0 for a few ticks, then 1 again).
// Every stage's ctx.Time.Delta is the tick times the effective scale, so
// game systems, physics, animations, particles, tweens and the follow camera
// all slow down and stop with it. What keeps real time reads
// gfx.Time.Unscaled (see [Engine.Time]). The scale applies from the next
// Update. A scene with [SceneOptions].PauseTime and the tool clock
// ([Engine.ToolTime]) multiply it without changing it, so the game never
// has to restore it.
//
// Panics with "game: negative time scale" if s < 0.
func (e *Engine) SetTimeScale(s float32) {
	if s < 0 {
		panicf("negative time scale")
	}
	e.timeScale = s
}

// TimeScale returns the game's own time scale (see [Engine.SetTimeScale]);
// it is 1 unless the game changed it.
func (e *Engine) TimeScale() float32 { return e.timeScale }

// Time returns the game clock of the last tick, also published as the
// gfx.Time World resource. Read it; only the Engine writes it.
func (e *Engine) Time() *gfx.Time { return &e.clock }

// Freeze stops time for d, as a time scale of 0 does, and lets it go on by
// itself: the hit-stop of a hard landing. The game's own scale is not
// touched, so a freeze in slow motion goes back to slow motion. It starts
// with the next Update and lasts d rounded to whole ticks, at least one; a
// d of 0 does nothing. During a freeze another one only counts if it lasts
// longer than the rest of the first. The ticks of a [SceneOptions].PauseTime
// scene or a tool's pause do not count.
//
// Game systems keep running with a zero delta, as at scale 0.
//
// Panics with "game: negative freeze" if d < 0.
func (e *Engine) Freeze(d time.Duration) {
	if d < 0 {
		panicf("negative freeze")
	}
	if d == 0 {
		return
	}
	tick := time.Second / time.Duration(e.tps())
	e.freezeTicks = max(e.freezeTicks, int((d+tick/2)/tick), 1)
}

// EndFreeze ends a running [Engine.Freeze] from the next Update on.
func (e *Engine) EndFreeze() { e.freezeTicks = 0 }

// effectiveScale is the scale of the tick about to run: the game's, times
// the tool's, times 0 while a PauseTime scene is on the stack or a freeze
// lasts. It counts the freeze down.
func (e *Engine) effectiveScale() float32 {
	tool := e.toolTime.factor() // counts a tool step down either way
	if e.pauseAt > 0 || tool == 0 {
		return 0
	}
	if e.freezeTicks > 0 {
		e.freezeTicks--
		return 0
	}
	return e.timeScale * tool
}
