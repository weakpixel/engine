package camera

import (
	"testing"
	"time"

	"github.com/weakpixel/engine/gfx"
)

// TestGlide: the camera goes from where it is to where the rig puts it, in
// the given time, never back and never in a jump.
func TestGlide(t *testing.T) {
	left := gfx.Rect{Max: vec(320, 180)}
	right := gfx.Rect{Min: vec(320, 0), Max: vec(640, 180)}
	for name, rig := range map[string]Rig{
		"default": {}, "smooth": {Mode: FollowSmooth}, "spring": {Mode: FollowSpring},
		"static": {Mode: FollowStatic}, "blend": {Blend: time.Second},
		"zoom": {Zoom: Zoom{Mode: ZoomFixed, Value: 1}},
	} {
		t.Run(name, func(t *testing.T) {
			rig.Bounds = left
			s := newScene(t, &rig)
			s.spawn(vec(324, 90), Target{})
			s.tick()
			s.tick()
			if s.cam.Pos != vec(160, 90) {
				t.Fatalf("camera %v before", s.cam.Pos)
			}
			s.rig.Bounds = right
			if name == "zoom" {
				s.rig.Zoom.Value = 2
				s.rig.Bounds = gfx.Rect{Min: vec(400, 45), Max: vec(560, 135)} // one view at zoom 2
			}
			s.rig.Glide(500 * time.Millisecond)
			x, steps := s.cam.Pos.X, 0
			for s.rig.Gliding() {
				s.tick()
				steps++
				d := s.cam.Pos.X - x
				if d < 0 || d > 20 || !s.cam.Prev.Set || steps > 40 {
					t.Fatalf("tick %d: moved %v, previous view set %v", steps, d, s.cam.Prev.Set)
				}
				x = s.cam.Pos.X
				if name == "zoom" && steps == 15 && (s.cam.Zoom < 1.3 || s.cam.Zoom > 1.7) {
					t.Errorf("zoom %v half way", s.cam.Zoom)
				}
			}
			if steps < 29 || steps > 31 || !near(s.cam.Pos, vec(480, 90), 0.001) || name == "zoom" && s.cam.Zoom != 2 {
				t.Errorf("camera %v zoom %v after %d ticks, want (480,90) after 30", s.cam.Pos, s.cam.Zoom, steps)
			}
			s.tick()
			if !near(s.cam.Pos, vec(480, 90), 0.001) {
				t.Errorf("camera %v after the glide", s.cam.Pos)
			}
		})
	}
}

func TestGlideEnds(t *testing.T) {
	for name, end := range map[string]func(*Rig){"Snap": (*Rig).Snap, "Glide(0)": func(r *Rig) { r.Glide(0) }} {
		t.Run(name, func(t *testing.T) {
			s := newScene(t, &Rig{})
			hero := s.spawn(vec(0, 0), Target{})
			s.tick()
			s.move(hero, vec(100, 0))
			s.rig.Glide(time.Second)
			s.tick()
			if !s.rig.Gliding() || s.cam.Pos.X > 5 {
				t.Fatalf("gliding %v, camera %v", s.rig.Gliding(), s.cam.Pos)
			}
			end(s.rig)
			s.tick()
			if s.rig.Gliding() || s.cam.Pos != vec(100, 0) {
				t.Errorf("gliding %v, camera %v", s.rig.Gliding(), s.cam.Pos)
			}
		})
	}
}

// TestGlideWithoutTarget: the game moves the camera, the glide only ends.
func TestGlideWithoutTarget(t *testing.T) {
	s := newScene(t, &Rig{})
	s.cam.Pos = vec(7, 7)
	s.rig.Glide(50 * time.Millisecond)
	for range 5 {
		s.cam.Pos.X++
		s.tick()
	}
	if s.rig.Gliding() || s.cam.Pos != vec(12, 7) {
		t.Errorf("gliding %v, camera %v", s.rig.Gliding(), s.cam.Pos)
	}
}
