package camera

import (
	"testing"
	"time"

	"github.com/weakpixel/engine/gfx"
)

func TestFollowAxes(t *testing.T) {
	bounds := gfx.Rect{Min: vec(0, 0), Max: vec(1000, 600)}
	tests := []struct {
		name   string
		axes   FollowAxes
		bounds gfx.Rect
		want   gfx.Vec2
	}{
		{"both", AxesBoth, bounds, vec(400, 300)},
		{"zero value is both", "", bounds, vec(400, 300)},
		{"x locks y at the center", AxesX, bounds, vec(400, 300)},
		{"y locks x at the center", AxesY, bounds, vec(400, 300)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t, &Rig{Axes: tc.axes, Bounds: tc.bounds})
			s.spawn(vec(400, 200), Target{})
			s.tick()
			switch tc.axes {
			case AxesX:
				tc.want = vec(400, 300)
			case AxesY:
				tc.want = vec(500, 200)
			case AxesBoth, "":
				tc.want = vec(400, 200)
			}
			if !near(s.cam.Pos, tc.want, 0.01) {
				t.Errorf("Pos = %v, want %v", s.cam.Pos, tc.want)
			}
		})
	}
}

func TestFollowAxesWithoutBoundsHoldsPosition(t *testing.T) {
	s := newScene(t, &Rig{Axes: AxesX})
	s.cam.Pos = vec(10, 77)
	e := s.spawn(vec(400, 200), Target{})
	s.tick()
	if !near(s.cam.Pos, vec(400, 77), 0.01) {
		t.Fatalf("Pos = %v, want (400, 77)", s.cam.Pos)
	}
	s.move(e, vec(500, 900))
	s.tick()
	if !near(s.cam.Pos, vec(500, 77), 0.01) {
		t.Errorf("Pos = %v, want (500, 77): Y stays where it was", s.cam.Pos)
	}
}

func TestFollowAxesUnknown(t *testing.T) {
	s := newScene(t, &Rig{Axes: "z"})
	s.spawn(vec(0, 0), Target{})
	mustPanic(t, `camera: unknown follow axes "z"`, s.tick)
}

func TestFollowStatic(t *testing.T) {
	bounds := gfx.Rect{Min: vec(100, 100), Max: vec(900, 500)}
	t.Run("ignores the target", func(t *testing.T) {
		s := newScene(t, &Rig{Mode: FollowStatic, Bounds: bounds})
		e := s.spawn(vec(120, 130), Target{})
		for range 3 {
			s.tick()
			s.move(e, vec(800, 450))
		}
		if !near(s.cam.Pos, vec(500, 300), 0.01) {
			t.Errorf("Pos = %v, want the bounds' center (500, 300)", s.cam.Pos)
		}
	})
	t.Run("works without a target", func(t *testing.T) {
		s := newScene(t, &Rig{Mode: FollowStatic, Bounds: bounds})
		s.tick()
		if !near(s.cam.Pos, vec(500, 300), 0.01) {
			t.Errorf("Pos = %v, want (500, 300)", s.cam.Pos)
		}
	})
	t.Run("zero bounds stays where it is", func(t *testing.T) {
		s := newScene(t, &Rig{Mode: FollowStatic})
		s.cam.Pos = vec(12, 34)
		s.spawn(vec(500, 500), Target{})
		s.tick()
		s.tick()
		if !near(s.cam.Pos, vec(12, 34), 0.01) {
			t.Errorf("Pos = %v, want (12, 34)", s.cam.Pos)
		}
	})
	t.Run("shake applies", func(t *testing.T) {
		s := newScene(t, &Rig{Mode: FollowStatic, Bounds: bounds})
		s.tick()
		s.rig.AddTrauma(1)
		moved := false
		for range 10 {
			s.tick()
			if !near(s.cam.Pos, vec(500, 300), 0.01) {
				moved = true
			}
		}
		if !moved {
			t.Error("a static camera did not shake")
		}
	})
	t.Run("a bounds change moves the camera, Blend eases it", func(t *testing.T) {
		s := newScene(t, &Rig{Mode: FollowStatic, Bounds: bounds, Blend: 200_000_000})
		s.tick()
		s.rig.Bounds = gfx.Rect{Min: vec(1000, 100), Max: vec(1800, 500)}
		s.tick()
		mid := s.cam.Pos
		if mid.X <= 500 || mid.X >= 1400 {
			t.Errorf("after one tick Pos.X = %v, want it between 500 and 1400", mid.X)
		}
		for range 600 {
			s.tick()
		}
		if !near(s.cam.Pos, vec(1400, 300), 0.05) {
			t.Errorf("Pos = %v, want (1400, 300)", s.cam.Pos)
		}
	})
	t.Run("without Blend a bounds change is immediate", func(t *testing.T) {
		s := newScene(t, &Rig{Mode: FollowStatic, Bounds: bounds})
		s.tick()
		s.rig.Bounds = gfx.Rect{Min: vec(1000, 100), Max: vec(1800, 500)}
		s.tick()
		if !near(s.cam.Pos, vec(1400, 300), 0.01) {
			t.Errorf("Pos = %v, want (1400, 300)", s.cam.Pos)
		}
	})
}

// TestStaticAnchor: a static camera stands on the anchor, inside Bounds, and
// no other mode reads it.
func TestStaticAnchor(t *testing.T) {
	bounds := gfx.Rect{Max: vec(1000, 600)}
	tests := []struct {
		name string
		rig  Rig
		want gfx.Vec2
	}{
		{"static", Rig{Mode: FollowStatic, Bounds: bounds, Anchor: vec(300, 400), Anchored: true}, vec(300, 400)},
		{"not anchored", Rig{Mode: FollowStatic, Bounds: bounds, Anchor: vec(300, 400)}, vec(500, 300)},
		{"the view stays inside", Rig{Mode: FollowStatic, Bounds: bounds, Anchor: vec(10, 590), Anchored: true}, vec(160, 510)},
		{"without bounds", Rig{Mode: FollowStatic, Anchor: vec(-50, 40), Anchored: true}, vec(-50, 40)},
		{"on a locked axis", Rig{Mode: FollowStatic, Axes: AxesX, Bounds: bounds, Anchor: vec(300, 400), Anchored: true}, vec(300, 400)},
		{"another mode", Rig{Bounds: bounds, Anchor: vec(300, 400), Anchored: true}, vec(400, 200)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t, &tc.rig)
			s.spawn(vec(400, 200), Target{})
			s.tick()
			if !near(s.cam.Pos, tc.want, 0.01) {
				t.Errorf("Pos = %v, want %v", s.cam.Pos, tc.want)
			}
		})
	}
	t.Run("blend", func(t *testing.T) {
		s := newScene(t, &Rig{Mode: FollowStatic, Blend: 100 * time.Millisecond, Bounds: bounds})
		s.tick()
		s.rig.Anchor, s.rig.Anchored = vec(300, 300), true
		s.tick()
		if x := s.cam.Pos.X; x <= 300 || x >= 500 {
			t.Errorf("x = %v after a tick, want it on its way", x)
		}
	})
}
