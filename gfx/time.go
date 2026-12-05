package gfx

import "time"

// Time is the game clock of one tick, a World resource that the
// game.Engine writes before every tick and systems only read.
// It lives in gfx, the plain-data package, so the anim, particle, tween and
// camera packages can read it without importing the engine.
//
// Delta is the scaled tick: the fixed tick (Unscaled) times Scale.
// It is what system.Context.Time.Delta holds in every stage, so movement,
// physics, animations, particles and tweens slow down and stop with the
// scale.
// Unscaled is for what must keep real time: the pause menu's own systems,
// entities with the [UnscaledTime] marker, room transition fades and audio.
type Time struct {
	// Delta is the scaled length of this tick: Unscaled times Scale.
	Delta time.Duration
	// Unscaled is the fixed length of a tick, 1s/TPS.
	Unscaled time.Duration
	// Elapsed is the sum of Delta over all ticks so far, this one included.
	// The shader Time uniform follows it.
	Elapsed time.Duration
	// UnscaledElapsed is the sum of Unscaled over all ticks so far, this one
	// included.
	UnscaledElapsed time.Duration
	// Scale is the effective time scale of this tick: the game's scale,
	// times 0 while a scene that pauses time is on the stack, times the
	// tool's scale. 0 means time stands still.
	Scale float32
}

// Advance records one tick of length tick at scale and returns the scaled
// delta. Only the owner of the clock (the game.Engine, a test harness)
// calls it.
func (t *Time) Advance(tick time.Duration, scale float32) time.Duration {
	t.Scale = scale
	t.Unscaled = tick
	t.Delta = time.Duration(float64(tick) * float64(scale))
	t.Elapsed += t.Delta
	t.UnscaledElapsed += tick
	return t.Delta
}
