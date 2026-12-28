package room

import (
	"slices"
	"testing"
)

// TestPreview: a preview runs the real transition with its real passes and
// durations, and leaves the rooms and the chain as they were.
func TestPreview(t *testing.T) {
	en := newEnv(t, Config{})
	en.start(t)
	rec := &recorder{}
	en.rooms.RegisterTimed("rec", rec, 0.2, 0.3)
	before := en.rooms.Current()
	swaps := 0
	p, err := en.rooms.Preview("rec", "a", "b", func() { swaps++ })
	if err != nil {
		t.Fatal(err)
	}
	var phases []Phase
	ticks := 0
	for p.Step(0.1) {
		ticks++
		if got := rec.frames[len(rec.frames)-1].Phase; !slices.Contains(phases, got) {
			phases = append(phases, got)
		}
		if ticks > 20 {
			t.Fatal("the preview does not end")
		}
	}
	if !slices.Equal(phases, []Phase{Out, Wait, In}) || swaps != 1 {
		t.Errorf("phases %v, %d swaps", phases, swaps)
	}
	if rec.calls[0] != "begin" || rec.calls[len(rec.calls)-1] != "end" {
		t.Errorf("calls %v", rec.calls)
	}
	if first := rec.frames[0]; first.From != "a" || first.To != "b" {
		t.Errorf("frame %+v", first)
	}
	if en.rooms.Current() != before || en.rooms.Room() != "a" || en.rooms.Busy() {
		t.Errorf("the preview changed the rooms: %q", en.rooms.Room())
	}
	if p.Step(0.1) {
		t.Error("an ended preview runs on")
	}
}

func TestPreviewStop(t *testing.T) {
	en := newEnv(t, Config{})
	en.start(t)
	p, err := en.rooms.Preview("", "a", "", func() { t.Error("swapped") })
	if err != nil {
		t.Fatal(err)
	}
	p.Step(0.1)
	if en.e.Post().Fade == 0 {
		t.Error("the default fade does not show")
	}
	p.Stop()
	p.Stop()
	if en.e.Post().Fade != 0 {
		t.Error("the fade stays after Stop")
	}
}

func TestPreviewRefuses(t *testing.T) {
	en := newEnv(t, Config{})
	en.start(t)
	if _, err := en.rooms.Preview("nope", "a", "", func() {}); err == nil || err.Error() != `room: unknown transition "nope"` {
		t.Errorf("unknown name: %v", err)
	}
	en.rooms.GoTo("b", "from-a")
	if _, err := en.rooms.Preview("fade", "a", "", func() {}); err == nil {
		t.Error("a preview ran during a transition")
	}
}
