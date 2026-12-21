package camera

import (
	"testing"
	"time"

	"github.com/weakpixel/engine/gfx"
)

func TestBlendBoundsEases(t *testing.T) {
	a := gfx.Rect{Max: vec(1000, 1000)}
	b := gfx.Rect{Min: vec(2000, 0), Max: vec(3000, 1000)}
	s := newScene(t, &Rig{Bounds: a, Blend: 100 * time.Millisecond})
	s.spawn(vec(500, 500), Target{})
	s.tick()
	s.rig.Bounds = b
	s.tick()
	if got := s.rig.state.view.bounds; got == a || got == b {
		t.Fatalf("eased bounds = %v, want something between", got)
	}
	for range 600 {
		s.tick()
	}
	if got := s.rig.state.view.bounds; got != b {
		t.Errorf("eased bounds = %v, want %v after settling", got, b)
	}
}

func TestBlendSameAtTwoTickRates(t *testing.T) {
	a := gfx.Rect{Max: vec(1000, 1000)}
	b := gfx.Rect{Min: vec(2000, 0), Max: vec(3000, 1000)}
	run := func(ticks int, dt time.Duration) gfx.Rect {
		s := newScene(t, &Rig{Bounds: a, Blend: 200 * time.Millisecond})
		s.ctx.Time.Delta = dt
		s.tick()
		s.rig.Bounds = b
		for range ticks {
			s.tick()
		}
		return s.rig.state.view.bounds
	}
	slow := run(6, 50*time.Millisecond)
	fast := run(30, 10*time.Millisecond)
	if !near(slow.Min, fast.Min, 0.5) || !near(slow.Max, fast.Max, 0.5) {
		t.Errorf("0.3 s at 20 Hz = %v, at 100 Hz = %v", slow, fast)
	}
}

func TestBlendSnapJumps(t *testing.T) {
	a := gfx.Rect{Max: vec(1000, 1000)}
	b := gfx.Rect{Min: vec(2000, 0), Max: vec(3000, 1000)}
	s := newScene(t, &Rig{Bounds: a, Blend: time.Second})
	s.spawn(vec(500, 500), Target{})
	s.tick()
	s.rig.Bounds = b
	s.rig.Snap()
	s.tick()
	if got := s.rig.state.view.bounds; got != b {
		t.Errorf("after Snap bounds = %v, want %v", got, b)
	}
}

func TestBlendZeroBoundsJumps(t *testing.T) {
	a := gfx.Rect{Max: vec(1000, 1000)}
	s := newScene(t, &Rig{Bounds: a, Blend: time.Second})
	s.spawn(vec(500, 500), Target{})
	s.tick()
	s.rig.Bounds = gfx.Rect{}
	s.tick()
	if got := s.rig.state.view.bounds; got != (gfx.Rect{}) {
		t.Errorf("unbounded: bounds = %v, want the zero Rect at once", got)
	}
	s.rig.Bounds = a
	s.tick()
	if got := s.rig.state.view.bounds; got != a {
		t.Errorf("bounded again: bounds = %v, want %v at once", got, a)
	}
}

func TestBlendZoomEasesFromTheGamesZoom(t *testing.T) {
	s := newScene(t, &Rig{})
	s.cam.Zoom = 1
	s.spawn(vec(0, 0), Target{})
	s.tick()
	s.rig.Blend = 100 * time.Millisecond
	s.rig.Zoom = Zoom{Mode: ZoomFixed, Value: 3}
	s.tick()
	if z := s.cam.Zoom; z <= 1 || z >= 3 {
		t.Fatalf("Zoom = %v after one tick, want it between 1 and 3", z)
	}
	for range 600 {
		s.tick()
	}
	if s.cam.Zoom != 3 {
		t.Errorf("Zoom = %v, want 3 after settling", s.cam.Zoom)
	}
}

func TestBlendZoomSnapJumps(t *testing.T) {
	s := newScene(t, &Rig{Blend: time.Second, Zoom: Zoom{Mode: ZoomFixed, Value: 2}})
	s.spawn(vec(0, 0), Target{})
	s.tick()
	s.rig.Zoom.Value = 4
	s.rig.Snap()
	s.tick()
	if s.cam.Zoom != 4 {
		t.Errorf("Zoom = %v, want 4", s.cam.Zoom)
	}
}

// TestBlendZeroDeltaDoesNotJump: a tick without time (a hit-stop) moves
// nothing, so it must not count as an easing that has settled.
func TestBlendZeroDeltaDoesNotJump(t *testing.T) {
	a := gfx.Rect{Max: vec(1000, 1000)}
	b := gfx.Rect{Min: vec(2000, 0), Max: vec(3000, 1000)}
	s := newScene(t, &Rig{Bounds: a, Blend: time.Second, Zoom: Zoom{Mode: ZoomFixed, Value: 1}})
	s.spawn(vec(500, 500), Target{})
	s.tick()
	s.rig.Bounds = b
	s.rig.Zoom.Value = 3
	s.ctx.Time.Delta = 0
	s.tick()
	if got := s.rig.state.view.bounds; got != a {
		t.Errorf("bounds = %v after a zero-time tick, want %v", got, a)
	}
	if s.cam.Zoom != 1 {
		t.Errorf("Zoom = %v after a zero-time tick, want 1", s.cam.Zoom)
	}
}
