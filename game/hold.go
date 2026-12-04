package game

// Hold holds the game's [StageSimulate] until the returned release is
// called: its systems are skipped while at least one hold is active. The
// input, camera and post stages keep running (tweens advance, the follow
// camera moves, input is read), and so do the engine's own stages, so a
// screen transition can animate while gameplay stands still. Holds nest:
// each Hold needs its own release, and calling a release twice is a no-op.
// Simulation time keeps advancing. Hold may be called before the first
// Update and from any system; a Hold taken in an earlier stage holds
// StageSimulate of the same tick. It holds every scene, and wins over a
// Tool's TickPause (held EditRunners do not run either).
// See doc/guide/engine/engine.md#what-runs-when.
func (e *Engine) Hold() (release func()) {
	e.holds++
	done := false
	return func() {
		if !done {
			done = true
			e.holds--
		}
	}
}

// Held reports whether a [Engine.Hold] is active, so StageSimulate is
// skipped. The startup screen holds the game on its own and does not count.
func (e *Engine) Held() bool { return e.holds > 0 }
