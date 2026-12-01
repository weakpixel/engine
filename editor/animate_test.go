package editor

import "testing"

// TestSetAnimate: with Animate off the tool clock is paused in edit mode and
// runs in Play; a paused Play pauses it whatever Animate says.
func TestSetAnimate(t *testing.T) {
	f := newFixture(t, Config{})
	f.open(`{"objects":[]}`)
	if !f.s.Animate() {
		t.Fatal("Animate is off by default")
	}
	steps := []struct {
		name   string
		do     func()
		frozen bool
	}{
		{"edit, animate on", func() {}, false},
		{"edit, animate off", func() { f.s.SetAnimate(false) }, true},
		{"play", f.s.Play, false},
		{"paused play", func() { f.s.Pause(true) }, true},
		{"resumed play", func() { f.s.Pause(false) }, false},
		{"stop", f.s.Stop, true},
		{"animate on again", func() { f.s.SetAnimate(true) }, false},
		{"paused play, animate on", func() { f.s.Play(); f.s.Pause(true) }, true},
	}
	for _, st := range steps {
		st.do()
		f.update()
		if got := f.e.ToolTime().Paused; got != st.frozen {
			t.Errorf("%s: frozen = %v, want %v", st.name, got, st.frozen)
		}
	}
}

// TestPausedPlayStopsTime: a paused Play stops the game clock, and a Step
// runs it for exactly one tick.
func TestPausedPlayStopsTime(t *testing.T) {
	f := newFixture(t, Config{})
	f.open(`{"objects":[]}`)
	f.s.Play()
	f.update()
	f.s.Pause(true)
	f.update()
	at := f.e.Time().Elapsed
	f.update()
	f.update()
	if got := f.e.Time().Elapsed; got != at {
		t.Fatalf("Elapsed moved from %v to %v in a paused Play", at, got)
	}
	f.s.Step()
	f.update()
	if got, tick := f.e.Time().Elapsed, f.e.Time().Unscaled; got != at+tick {
		t.Fatalf("Elapsed = %v after a Step, want %v", got, at+tick)
	}
	f.update()
	if got, tick := f.e.Time().Elapsed, f.e.Time().Unscaled; got != at+tick {
		t.Fatalf("Elapsed = %v after the Step, want %v", got, at+tick)
	}
}

// TestToolPauseKeepsGameScale: the game's time scale survives a tool pause.
func TestToolPauseKeepsGameScale(t *testing.T) {
	f := newFixture(t, Config{})
	f.open(`{"objects":[]}`)
	f.s.Play()
	f.e.SetTimeScale(0.5)
	f.s.Pause(true)
	f.update()
	f.s.Pause(false)
	f.update()
	if f.e.TimeScale() != 0.5 || f.e.Time().Scale != 0.5 {
		t.Fatalf("TimeScale %v, effective %v after a tool pause; want 0.5", f.e.TimeScale(), f.e.Time().Scale)
	}
}
