package camera

import (
	"testing"
	"time"

	"github.com/weakpixel/engine/gfx"
)

// TestReachWidensTheLimits: the view may leave Bounds as far as Reach goes.
func TestReachWidensTheLimits(t *testing.T) {
	room := gfx.Rect{Max: vec(400, 180)} // the view is 320x180
	s := newScene(t, &Rig{Bounds: room, Reach: gfx.Rect{Max: vec(800, 180)}})
	e := s.spawn(vec(390, 90), Target{})
	s.tick()
	if s.cam.Pos != vec(390, 90) {
		t.Errorf("camera %v, want the target, past the room's edge", s.cam.Pos)
	}
	s.move(e, vec(790, 90))
	s.tick()
	if s.cam.Pos != vec(640, 90) {
		t.Errorf("camera %v, want (640,90): clamped to Reach", s.cam.Pos)
	}
	s.rig.Reach = gfx.Rect{}
	s.tick()
	if s.cam.Pos != vec(240, 90) {
		t.Errorf("camera %v, want (240,90): clamped to Bounds without a Reach", s.cam.Pos)
	}
}

// TestReachLeavesTheRoomsJobs: zoom, the static mode and a locked axis read
// Bounds alone.
func TestReachLeavesTheRoomsJobs(t *testing.T) {
	room := gfx.Rect{Max: vec(640, 360)}
	wide := gfx.Rect{Min: vec(-2000, -2000), Max: vec(4000, 4000)}
	for name, rig := range map[string]Rig{
		"fit zoom":    {Zoom: Zoom{Mode: ZoomFit}},
		"fill zoom":   {Zoom: Zoom{Mode: ZoomFill}},
		"static":      {Mode: FollowStatic},
		"locked axis": {Axes: AxesX},
	} {
		t.Run(name, func(t *testing.T) {
			view := func(reach gfx.Rect) (zoom float32, pos gfx.Vec2) {
				rig := rig
				rig.Bounds, rig.Reach = room, reach
				s := newScene(t, &rig)
				s.spawn(vec(320, 300), Target{})
				s.tick()
				return s.cam.Zoom, s.cam.Pos
			}
			zoom, pos := view(gfx.Rect{})
			wideZoom, widePos := view(wide)
			if wideZoom != zoom {
				t.Errorf("zoom %v with a Reach, %v without", wideZoom, zoom)
			}
			if (name == "static" || name == "locked axis") && widePos != pos {
				t.Errorf("camera %v with a Reach, %v without", widePos, pos)
			}
		})
	}
}

// TestReachBlends: a new Reach eases like new Bounds.
func TestReachBlends(t *testing.T) {
	room := gfx.Rect{Max: vec(320, 180)}
	s := newScene(t, &Rig{Bounds: room, Blend: 200 * time.Millisecond})
	s.spawn(vec(300, 90), Target{})
	s.tick()
	s.rig.Reach = gfx.Rect{Max: vec(640, 180)}
	s.tick()
	if x := s.cam.Pos.X; x <= 160 || x >= 300 {
		t.Fatalf("camera x %v after one tick, want between 160 and 300", x)
	}
	for range 240 {
		s.tick()
	}
	if s.cam.Pos.X != 300 {
		t.Errorf("camera x %v, want 300 in the end", s.cam.Pos.X)
	}
}
