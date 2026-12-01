package game

import "github.com/weakpixel/engine/gfx"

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

// effectiveScale is the scale of the tick about to run: the game's, times
// the tool's, times 0 while a PauseTime scene is on the stack.
func (e *Engine) effectiveScale() float32 {
	s := e.timeScale * e.toolTime.factor() // counts a tool step down either way
	if e.pauseAt > 0 {
		return 0
	}
	return s
}
