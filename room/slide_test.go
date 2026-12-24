package room

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/weakpixel/engine/gfx"
)

// slideStrip is stripFiles whose world, or only the rooms named, slides.
func slideStrip(rooms ...string) fstest.MapFS {
	files := stripFiles()
	s := string(files[stripKey].Data)
	if len(rooms) == 0 {
		s = strings.Replace(s, `"borders":"open"`, `"borders":"slide"`, 1)
	}
	for _, id := range rooms {
		s = strings.Replace(s, `"id":"`+id+`",`, `"id":"`+id+`","borders":"slide",`, 1)
	}
	files[stripKey].Data = []byte(s)
	return files
}

func enterSlides(t *testing.T, files fstest.MapFS, change func(*Config)) *scrollEnv {
	t.Helper()
	s := newScrollEnv(t, files, change)
	s.rooms.Start(stripKey, "a", "door")
	s.idle(t)
	s.update(t, 3)
	return s
}

// inRoom reports whether the view stays in the current room.
func (s *scrollEnv) inRoom() bool {
	v, b := s.rooms.view(), s.rooms.Current().Bounds()
	return v.Min.X >= b.Min.X-0.01 && v.Max.X <= b.Max.X+0.01
}

func TestSlide(t *testing.T) {
	s := enterSlides(t, slideStrip(), nil)
	s.log = nil
	s.walkBy(t, 128, func() {
		if !s.inRoom() || s.rooms.Busy() {
			t.Fatalf("hero at %v: view %v, busy %v", s.pos(), s.rooms.view(), s.rooms.Busy())
		}
	})
	s.walk(gfx.Vec2{X: 133, Y: 32})
	s.update(t, 1)
	if s.rooms.Room() != "b" || !s.rooms.Busy() || !s.e.Held() || s.rooms.GoTo("c", "door") {
		t.Fatalf("room %q, busy %v, held %v", s.rooms.Room(), s.rooms.Busy(), s.e.Held())
	}
	s.wantLog(t, `leave a to "b"`, `enter b from "a"`)
	hero, x, ticks := s.pos(), s.e.Camera().Pos.X, 0
	for s.rooms.Busy() {
		s.update(t, 1)
		ticks++
		if d := s.e.Camera().Pos.X - x; d < 0 || d > 8 || ticks > 60 {
			t.Fatalf("tick %d: the camera moved %v", ticks, d)
		}
		x = s.e.Camera().Pos.X
	}
	if ticks < 28 || ticks > 32 || s.e.Held() || !s.inRoom() || s.pos() != hero {
		t.Errorf("%d ticks, held %v, view %v, hero %v", ticks, s.e.Held(), s.rooms.view(), s.pos())
	}
	// And back.
	s.walk(gfx.Vec2{X: 123, Y: 32})
	s.update(t, 1)
	if s.rooms.Room() != "a" || !s.rooms.Busy() {
		t.Errorf("room %q, busy %v on the way back", s.rooms.Room(), s.rooms.Busy())
	}
	s.idle(t)
	s.noErrors(t)
}

// TestSlideMixed: only the borders of a room that slides do.
func TestSlideMixed(t *testing.T) {
	s := enterSlides(t, slideStrip("c"), nil)
	var slid []string
	busy := false
	for _, x := range []float32{192, 320, 448, 600} {
		s.walkBy(t, x, func() {
			if s.rooms.Busy() && !busy {
				slid = append(slid, s.rooms.Room())
			}
			busy = s.rooms.Busy()
		})
	}
	if !slices.Equal(slid, []string{"c", "d"}) {
		t.Errorf("slid into %v, want c and d", slid)
	}
	s.noErrors(t)
}

func TestSlideConfig(t *testing.T) {
	cross := func(s *scrollEnv) {
		s.walkBy(t, 128, nil)
		s.walk(gfx.Vec2{X: 133, Y: 32})
		s.update(t, 1)
	}
	t.Run("none", func(t *testing.T) {
		s := enterSlides(t, slideStrip(), func(c *Config) { c.Slide = -1 })
		cross(s)
		if s.rooms.Room() != "b" || s.rooms.Busy() || s.e.Held() {
			t.Fatalf("room %q, busy %v", s.rooms.Room(), s.rooms.Busy())
		}
		s.update(t, 1)
		if !s.inRoom() {
			t.Errorf("view %v", s.rooms.view())
		}
	})
	t.Run("KeepSimulating", func(t *testing.T) {
		s := enterSlides(t, slideStrip(), func(c *Config) { c.KeepSimulating = true })
		cross(s)
		if !s.rooms.Busy() || s.e.Held() {
			t.Errorf("busy %v, held %v", s.rooms.Busy(), s.e.Held())
		}
	})
	t.Run("GoTo in OnEnter", func(t *testing.T) {
		var s *scrollEnv
		s = enterSlides(t, slideStrip(), func(c *Config) {
			c.OnEnter = func(ev Entered) {
				if ev.Scrolled {
					s.rooms.GoTo("e", "door", Seconds(0, 0))
				}
			}
		})
		cross(s)
		s.idle(t)
		if s.rooms.Room() != "e" || s.e.CameraRig().Gliding() || s.e.Held() {
			t.Errorf("room %q", s.rooms.Room())
		}
	})
	t.Run("Release", func(t *testing.T) {
		s := enterSlides(t, slideStrip(), func(c *Config) { c.Slide = float32(time.Hour.Seconds()) })
		cross(s)
		s.rooms.Release()
		if s.rooms.Busy() || s.e.Held() || s.e.CameraRig().Gliding() {
			t.Errorf("busy %v, held %v", s.rooms.Busy(), s.e.Held())
		}
	})
}
