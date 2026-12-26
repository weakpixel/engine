package extract_test

import (
	"testing"
	"time"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
)

// panel spawns a 40x20 panel with its center at (20, 10), showing sprite 1
// with look.
func (s *scene) panel(look gfx.ParallaxLook) ecs.Entity {
	return ecs.NewEntity2(s.w, gfx.Transform{},
		gfx.ParallaxPanel{Size: gfx.Vec2{X: 40, Y: 20}, Image1: s.h(1), Look1: look})
}

// only returns the one queued panel.
func (s *scene) only(t *testing.T) (*render.Item, *render.Panel) {
	t.Helper()
	if s.queue.Len() != 1 || s.queue.At(0).Kind != render.KindPanel {
		t.Fatalf("queued %d items, want one panel", s.queue.Len())
	}
	it := s.queue.At(0)
	return it, s.queue.PanelOf(it)
}

var fixed = gfx.Vec2{X: 1, Y: 1}

func TestPanelParallax(t *testing.T) {
	for _, tt := range []struct {
		name     string
		cam      gfx.Vec2
		parallax gfx.Vec2
		scale    gfx.Vec2
		want     gfx.Vec2
	}{
		{"camera on the center", gfx.Vec2{X: 20, Y: 10}, gfx.Vec2{X: 0.5, Y: 0}, gfx.Vec2{}, gfx.Vec2{X: 3, Y: 4}},
		{"fixed to the panel", gfx.Vec2{X: 30, Y: 20}, fixed, gfx.Vec2{}, gfx.Vec2{X: 3, Y: 4}},
		{"half and with the camera", gfx.Vec2{X: 30, Y: 20}, gfx.Vec2{X: 0.5, Y: 0}, gfx.Vec2{}, gfx.Vec2{X: 8, Y: 14}},
		{"in front", gfx.Vec2{X: 30, Y: 10}, gfx.Vec2{X: 2, Y: 1}, gfx.Vec2{}, gfx.Vec2{X: -7, Y: 4}},
		{"scaled", gfx.Vec2{X: 60, Y: 20}, gfx.Vec2{X: 0.5, Y: 1}, gfx.Vec2{X: 2, Y: 2}, gfx.Vec2{X: 8, Y: 4}},
		{"flips are ignored", gfx.Vec2{X: 60, Y: 20}, gfx.Vec2{X: 0.5, Y: 1}, gfx.Vec2{X: -2, Y: 2}, gfx.Vec2{X: 8, Y: 4}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newScene(t)
			s.cam.Pos = tt.cam
			en := s.panel(gfx.ParallaxLook{Parallax: tt.parallax, Offset: gfx.Vec2{X: 3, Y: 4}})
			ecs.GetComp[gfx.Transform](s.w, en).Scale = tt.scale
			s.tick()
			if _, p := s.only(t); p.Images[0].Offset != tt.want {
				t.Errorf("offset = %v, want %v", p.Images[0].Offset, tt.want)
			}
		})
	}
}

// TestPanelScroll: an image moves by its speed, repeats along the axis it
// scrolls on, wraps at its size (4 here) without a jump between two ticks, and
// goes on from where it is when the speed changes.
func TestPanelScroll(t *testing.T) {
	s := newScene(t)
	en := s.panel(gfx.ParallaxLook{Parallax: fixed, Scroll: gfx.Vec2{X: 60}})
	at := float32(0)
	for i := range 10 {
		s.run(time.Second / 60)
		_, p := s.only(t)
		img := p.Images[0]
		if !img.RepeatX || img.RepeatY {
			t.Fatalf("repeat = %v, %v, want only x", img.RepeatX, img.RepeatY)
		}
		if d := img.Offset.X - img.PrevOffset.X; !near(d, 1) {
			t.Fatalf("tick %d moved by %v, want 1", i, d)
		}
		if !near(img.PrevOffset.X, at) {
			t.Fatalf("tick %d starts at %v, want %v", i, img.PrevOffset.X, at)
		}
		at = ecs.GetComp[gfx.ParallaxPanel](s.w, en).Scrolled[0].X
		if at >= 4 {
			t.Fatalf("scrolled %v, want it wrapped at 4", at)
		}
	}
	ecs.GetComp[gfx.ParallaxPanel](s.w, en).Look1.Scroll.X = -120
	s.run(time.Second / 60)
	if _, p := s.only(t); !near(p.Images[0].PrevOffset.X, at) || !near(p.Images[0].Offset.X, at-2) {
		t.Errorf("after the change %v to %v, want %v to %v", p.Images[0].PrevOffset.X, p.Images[0].Offset.X, at, at-2)
	}
	ecs.GetComp[gfx.ParallaxPanel](s.w, en).Look1.Scroll.X = 0
	s.run(time.Second / 60)
	if _, p := s.only(t); !p.Images[0].RepeatX {
		t.Error("an image that stopped between two copies no longer repeats")
	}
	s.run(0)
	if _, p := s.only(t); p.Images[0].Offset != p.Images[0].PrevOffset {
		t.Error("moved while the time stands still")
	}
}

func near(a, b float32) bool { return a-b < 1e-3 && b-a < 1e-3 }

func TestPanelClip(t *testing.T) {
	s := newScene(t) // the view is -50..50
	en := s.panel(gfx.ParallaxLook{Parallax: fixed})
	s.tick()
	view := gfx.Rect{Min: gfx.Vec2{X: -50, Y: -50}, Max: gfx.Vec2{X: 50, Y: 50}}
	if _, p := s.only(t); p.Clip != view {
		t.Errorf("clip = %v, want the view", p.Clip)
	}
	pp := ecs.GetComp[gfx.ParallaxPanel](s.w, en)
	pp.Room = gfx.Rect{Max: gfx.Vec2{X: 30, Y: 500}}
	s.tick()
	if _, p := s.only(t); p.Clip != (gfx.Rect{Max: gfx.Vec2{X: 30, Y: 50}}) {
		t.Errorf("clip = %v, want what the view and the room share", p.Clip)
	}
	pp.Room = gfx.Rect{Min: gfx.Vec2{X: 60}, Max: gfx.Vec2{X: 90, Y: 50}}
	s.tick()
	if s.queue.Len() != 0 || s.queue.Culled() != 1 {
		t.Errorf("queued %d, culled %d; want a panel outside its room culled", s.queue.Len(), s.queue.Culled())
	}
	pp.Room = gfx.Rect{}
	ecs.GetComp[gfx.Transform](s.w, en).Pos.X = 300
	s.tick()
	s.tick()
	if s.queue.Len() != 0 || s.queue.Culled() != 1 {
		t.Errorf("queued %d, culled %d; want a panel outside the view culled", s.queue.Len(), s.queue.Culled())
	}
}

func TestPanelItem(t *testing.T) {
	s := newScene(t)
	sh := render.LoadShader(s.srv.Global(), "fx/flash.kage")
	en := ecs.NewEntity2(s.w, gfx.Transform{Pos: gfx.Vec2{X: 5, Y: 6}, Rot: 1},
		gfx.ParallaxPanel{Layer: 3, Tint: gfx.RGBA(1, 2, 3, 4), Shader: sh, Params: [4]float32{1, 2, 3, 4}, Image2: s.h(2), Image4: s.h(4), Look4: gfx.ParallaxLook{Tint: gfx.RGBA(9, 9, 9, 9)}})
	s.tick()
	it, p := s.only(t)
	if it.Size != (gfx.Vec2{X: 4, Y: 4}) || it.Layer != 3 || it.Rot != 0 || it.Color != gfx.RGBA(1, 2, 3, 4) || it.Sprite != s.h(2) ||
		it.Shader != sh || it.Params != [4]float32{1, 2, 3, 4} {
		t.Errorf("item = %+v", it)
	}
	if !p.Images[0].Sprite.IsZero() || p.Images[1].Sprite != s.h(2) || !p.Images[2].Sprite.IsZero() || p.Images[3].Sprite != s.h(4) || p.Images[3].Color != gfx.RGBA(9, 9, 9, 9) {
		t.Errorf("images = %+v", p.Images)
	}
	ecs.GetComp[gfx.ParallaxPanel](s.w, en).Hidden = true
	s.tick()
	if s.queue.Len() != 0 {
		t.Error("a hidden panel is queued")
	}
	// A zero axis is the first image's; the other keeps the panel's size.
	pp := ecs.GetComp[gfx.ParallaxPanel](s.w, en)
	pp.Hidden, pp.Size.X = false, 30
	s.tick()
	if it, _ := s.only(t); it.Size != (gfx.Vec2{X: 30, Y: 4}) {
		t.Errorf("size %v, want (30, 4)", it.Size)
	}
	s.w.DeleteEntity(en)
	ecs.NewEntity2(s.w, gfx.Transform{}, gfx.ParallaxPanel{Size: gfx.Vec2{X: 9, Y: 9}})
	s.tick()
	if s.queue.Len() != 0 {
		t.Error("a panel without images is queued")
	}
}

// TestPanelOnScreen: a panel fixed to the screen has no parallax and no room.
func TestPanelOnScreen(t *testing.T) {
	s := newScene(t)
	s.cam.Pos = gfx.Vec2{X: 900}
	ecs.NewEntity3(s.w, gfx.Transform{}, gfx.ParallaxPanel{Size: gfx.Vec2{X: 40, Y: 20}, Image1: s.h(1), Room: gfx.Rect{Max: gfx.Vec2{X: 1, Y: 1}}}, gfx.ScreenSpace{})
	s.tick()
	it, p := s.only(t)
	if it.Space != render.ScreenSpace || p.Images[0].Offset != (gfx.Vec2{}) || p.Clip != (gfx.Rect{Max: gfx.Vec2{X: 100, Y: 100}}) {
		t.Errorf("item in space %v, offset %v, clip %v", it.Space, p.Images[0].Offset, p.Clip)
	}
}

func TestPanelTickNoAllocs(t *testing.T) {
	if testing.CoverMode() != "" || raceEnabled {
		t.Skip("instrumentation allocates")
	}
	s := newScene(t)
	for range 50 {
		s.panel(gfx.ParallaxLook{Parallax: gfx.Vec2{X: 0.5, Y: 0.5}, Scroll: gfx.Vec2{X: 10}})
	}
	s.tick() // warm up
	if n := testing.AllocsPerRun(20, s.tick); n != 0 {
		t.Fatalf("allocs per tick = %v, want 0", n)
	}
}
