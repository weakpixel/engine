package particles

// maxSeekSteps caps a seek (ten seconds at 60 ticks per second), so a scrub
// stays cheap.
const maxSeekSteps = 600

// Seek is an optional World resource that editors use to jump the
// simulation of every emitter to a time. The zero Seek, and a world
// without one, change nothing. The engine registers a zero Seek; only
// tools write it. Pausing, single steps and the speed are the game clock's
// (gfx.Time, written by the engine from its tool clock).
type Seek struct {
	// Sec is the time in seconds of the pending [Seek.SeekTo].
	Sec     float32
	pending bool
}

// SeekTo makes the next tick restart every emitter and simulate sec seconds
// in steps of the unscaled tick (gfx.Time.Unscaled, else the tick's delta),
// at most 600 steps. The result is deterministic for an emitter with a
// Seed. The simulation then continues from there.
func (s *Seek) SeekTo(sec float32) {
	s.Sec, s.pending = max(sec, 0), true
}
