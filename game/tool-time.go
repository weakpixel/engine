package game

// ToolTime is the tool's input to the game clock: editors and tools pause,
// single-step and speed up or slow down everything that moves on its own
// (sprite clips, animated tiles, particles, tweens, the follow camera, the
// shader Time) without touching the game's own scale. Only tools write it;
// get it with [Engine.ToolTime]. The zero ToolTime changes nothing.
//
// It multiplies the game's scale ([Engine.SetTimeScale]) and the pause of a
// [SceneOptions].PauseTime scene, so a tool pause never loses the scale a
// game set. It is not [TickPause]: that skips the game stages, ToolTime
// stops the clock that every stage and engine system reads.
type ToolTime struct {
	// Scale multiplies the tick's delta; 0 means 1.
	Scale float32
	// Paused stops the clock. Each count of Step runs one tick while paused.
	Paused bool
	// Step is the number of ticks to run, at Scale, while Paused; the Engine
	// counts it down. It is ignored while not Paused.
	Step int
}

// ToolTime returns the tool clock; a tool writes it, typically from
// [Tool.Tick], and it applies from that tick on.
func (e *Engine) ToolTime() *ToolTime { return &e.toolTime }

// factor returns the tool's factor for the tick about to run and counts a
// step down.
func (t *ToolTime) factor() float32 {
	scale := t.Scale
	if scale == 0 {
		scale = 1
	}
	if !t.Paused {
		return scale
	}
	if t.Step > 0 {
		t.Step--
		return scale
	}
	return 0
}
