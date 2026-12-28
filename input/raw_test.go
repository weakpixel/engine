package input

import "testing"

func newRawRouter(t *testing.T) (*Router, *ManualSource) {
	t.Helper()
	src := &ManualSource{}
	return NewRouter(src, Options{Actions: newTestActions().acts}), src
}

func TestRawKeys(t *testing.T) {
	r, src := newRawRouter(t)
	steps := []struct {
		name                   string
		down                   bool
		wantDown, press, relea bool
		ticks                  int
	}{
		{"up", false, false, false, false, 0},
		{"press", true, true, true, false, 1},
		{"held", true, true, false, false, 2},
		{"held again", true, true, false, false, 3},
		{"support/release", false, false, false, true, 0},
		{"up again", false, false, false, false, 0},
	}
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			src.Frame.Keys.Clear(KeySpace)
			if s.down {
				src.Frame.Keys.Set(KeySpace)
			}
			r.Update()
			if got := r.KeyDown(KeySpace); got != s.wantDown {
				t.Errorf("KeyDown = %v", got)
			}
			if got := r.KeyJustPressed(KeySpace); got != s.press {
				t.Errorf("KeyJustPressed = %v", got)
			}
			if got := r.KeyJustReleased(KeySpace); got != s.relea {
				t.Errorf("KeyJustReleased = %v", got)
			}
			if got := r.KeyTicks(KeySpace); got != s.ticks {
				t.Errorf("KeyTicks = %d, want %d", got, s.ticks)
			}
		})
	}
	if r.KeyDown(0) || r.KeyTicks(Key(250)) != 0 {
		t.Error("an invalid key must read as up")
	}
}

func TestRawBlurReleases(t *testing.T) {
	r, src := newRawRouter(t)
	src.Frame.Keys.Set(KeyA)
	src.Frame.Mouse.SetDown(MouseLeft, true)
	r.Update()
	src.Frame.Unfocused = true
	r.Update()
	if r.KeyDown(KeyA) || !r.KeyJustReleased(KeyA) || r.KeyTicks(KeyA) != 0 {
		t.Error("an unfocused tick must release the key")
	}
	if r.MouseDown(MouseLeft) || !r.MouseJustReleased(MouseLeft) {
		t.Error("an unfocused tick must release the mouse button")
	}
}

func TestRawMouse(t *testing.T) {
	r, src := newRawRouter(t)
	src.Frame.Mouse.SetDown(MouseRight, true)
	r.Update()
	r.Update()
	if !r.MouseDown(MouseRight) || r.MouseJustPressed(MouseRight) || r.MouseTicks(MouseRight) != 2 {
		t.Errorf("held right: down=%v just=%v ticks=%d", r.MouseDown(MouseRight), r.MouseJustPressed(MouseRight), r.MouseTicks(MouseRight))
	}
	if r.MouseDown(numMouseButtons) || r.MouseTicks(numMouseButtons) != 0 {
		t.Error("an invalid button must read as up")
	}
}

func TestRawPadsFollowTheDevice(t *testing.T) {
	r, src := newRawRouter(t)
	const a, b = FirstPadDevice, FirstPadDevice + 1
	set := func(devs ...DeviceID) {
		src.Frame.NPads = uint8(len(devs))
		for i, d := range devs {
			src.Frame.Pads[i] = PadFrame{Device: d, Standard: true}
			src.Frame.Pads[i].SetDown(PadSouth, d == b)
		}
	}
	set(a, b)
	r.Update()
	r.Update()
	if r.PadTicks(b, PadSouth) != 2 || r.PadTicks(a, PadSouth) != 0 || !r.PadDown(b, PadSouth) {
		t.Fatalf("two pads: b ticks = %d", r.PadTicks(b, PadSouth))
	}
	set(b) // a disconnects: b moves to slot 0, its count must follow it
	r.Update()
	if got := r.PadTicks(b, PadSouth); got != 3 {
		t.Errorf("b after a left: ticks = %d, want 3", got)
	}
	if !r.PadJustDisconnected(a) || r.PadJustConnected(b) {
		t.Error("connect and disconnect edges are wrong")
	}
	set()
	r.Update()
	if !r.PadJustReleased(b, PadSouth) || !r.PadJustDisconnected(b) || r.PadTicks(b, PadSouth) != 0 {
		t.Error("a pad that left while held must read as released")
	}
	if r.PadDown(99, PadSouth) || r.PadValue(99, PadLT) != 0 || r.PadAxis(99, 0) != 0 {
		t.Error("a missing pad must read as zero")
	}
}

func TestRawTouches(t *testing.T) {
	r, src := newRawRouter(t)
	src.Frame.NTouches = 1
	src.Frame.Touches[0] = TouchFrame{ID: 7, X: 3, Y: 4}
	r.Update()
	if !r.TouchJustPressed(7) || r.TouchTicks(7) != 1 {
		t.Error("touch start")
	}
	r.Update()
	if r.TouchJustPressed(7) || !r.TouchDown(7) || r.TouchTicks(7) != 2 {
		t.Error("touch held")
	}
	src.Frame.NTouches = 0
	r.Update()
	if !r.TouchJustReleased(7) || r.TouchDown(7) || r.TouchTicks(7) != 0 {
		t.Error("touch end")
	}
}

func TestRawReplayKeepsDurations(t *testing.T) {
	src := &ManualSource{}
	rec := &Recorder{}
	r := NewRouter(src, Options{Actions: newTestActions().acts})
	r.Record(rec)
	var live []int
	for i := range 6 {
		src.Frame.Keys.Clear(KeyF)
		if i >= 1 && i <= 4 {
			src.Frame.Keys.Set(KeyF)
		}
		r.Update()
		live = append(live, r.KeyTicks(KeyF))
	}
	rp := NewRouter(NewReplaySource(rec), Options{Actions: newTestActions().acts})
	for i := range 6 {
		rp.Update()
		if got := rp.KeyTicks(KeyF); got != live[i] {
			t.Errorf("tick %d: replay ticks = %d, live %d", i, got, live[i])
		}
	}
}

func TestRawAllocs(t *testing.T) {
	r, src := newRawRouter(t)
	src.Frame.Keys.Set(KeyA)
	src.Frame.NPads = 1
	src.Frame.Pads[0] = PadFrame{Device: FirstPadDevice}
	src.Frame.NTouches = 1
	src.Frame.Touches[0].ID = 1
	r.Update()
	n := testing.AllocsPerRun(100, func() {
		r.Update()
		_ = r.KeyDown(KeyA) || r.KeyJustPressed(KeyA) || r.KeyJustReleased(KeyA)
		_ = r.KeyTicks(KeyA) + r.PadTicks(FirstPadDevice, PadSouth) + r.TouchTicks(1) + r.MouseTicks(MouseLeft)
		_ = r.PadJustPressed(FirstPadDevice, PadSouth) || r.TouchJustPressed(1)
	})
	if n != 0 {
		t.Errorf("raw reads allocate %v per tick", n)
	}
}
