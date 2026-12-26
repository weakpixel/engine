package editor

import (
	"image"
	"strings"
	"testing"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
)

func mustPanic(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("no panic, want %q", want)
		}
		if msg, _ := r.(string); !strings.Contains(msg, want) {
			t.Fatalf("panic %v, want %q", r, want)
		}
	}()
	f()
}

func TestParseSnapMode(t *testing.T) {
	for _, m := range []SnapMode{SnapPixel, SnapGrid, SnapFree} {
		got, err := ParseSnapMode(m.String())
		if err != nil || got != m {
			t.Errorf("ParseSnapMode(%q) = %v, %v; want %v", m.String(), got, err, m)
		}
	}
	for _, bad := range []string{"", "Pixel", "diagonal"} {
		if _, err := ParseSnapMode(bad); err == nil || !strings.Contains(err.Error(), "pixel, grid or free") {
			t.Errorf("ParseSnapMode(%q) error %v", bad, err)
		}
	}
	if (SnapMode(0)) != SnapPixel {
		t.Error("the zero SnapMode must be Pixel, the default")
	}
}

// TestSnapStep: the mode, the held keys and the grid give the multiple a
// drag rounds to.
func TestSnapStep(t *testing.T) {
	tests := []struct {
		name      string
		mode      SnapMode
		alt, ctrl bool
		want      float32
	}{
		{"pixel", SnapPixel, false, false, 1},
		{"grid", SnapGrid, false, false, 8},
		{"free", SnapFree, false, false, 0},
		{"alt in grid", SnapGrid, true, false, 0},
		{"alt in pixel", SnapPixel, true, false, 0},
		{"ctrl in pixel", SnapPixel, false, true, 8},
		{"ctrl in free", SnapFree, false, true, 8},
		{"ctrl in grid", SnapGrid, false, true, 1},
		{"alt beats ctrl", SnapGrid, true, true, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Session{}
			s.SetSnap(tt.mode)
			s.SetGrid(SquareGrid(8))
			s.alt, s.ctrl = tt.alt, tt.ctrl
			got := float32(0)
			if g, ok := s.snapGrid(); ok {
				got = g.CellSize.X
			}
			if got != tt.want {
				t.Errorf("snap cell = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSnapAndGridPanics(t *testing.T) {
	s := &Session{}
	mustPanic(t, "editor: unknown snap mode 3", func() { s.SetSnap(3) })
	for _, g := range []Grid{SquareGrid(0), SquareGrid(-8), {CellSize: gfx.Vec2{X: 8}}} {
		mustPanic(t, "editor: grid cell size must be positive", func() { s.SetGrid(g) })
	}
	if s.Grid() != DefaultGrid || s.Snap() != SnapPixel {
		t.Errorf("defaults: grid %v, snap %v", s.Grid(), s.Snap())
	}
}

// TestGridShownAndDrawn: a prefab stage shows its grid unless told not to,
// also in Play; a document shows none unless told to, and only in edit mode.
func TestGridShownAndDrawn(t *testing.T) {
	tests := []struct {
		name       string
		stage      bool
		set        *bool
		play       bool
		shown, drw bool
	}{
		{"stage default", true, nil, false, true, true},
		{"stage default in play", true, nil, true, true, true},
		{"stage hidden", true, ptr(false), false, false, false},
		{"level default", false, nil, false, false, false},
		{"level shown", false, ptr(true), false, true, true},
		{"level shown in play", false, ptr(true), true, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Session{}
			if tt.stage {
				s.cfg.Stage = &Stage{}
			}
			if tt.set != nil {
				s.SetGridShown(*tt.set)
			}
			s.play = tt.play
			if s.GridShown() != tt.shown || s.gridDrawn() != tt.drw {
				t.Errorf("GridShown %v, drawn %v; want %v, %v", s.GridShown(), s.gridDrawn(), tt.shown, tt.drw)
			}
		})
	}
}

// TestCoarseGridStep: cells too small to draw show every 8th line, then
// every 64th, and larger ones are left as they are.
func TestCoarseGridStep(t *testing.T) {
	for _, tt := range []struct{ step, want float32 }{{16, 16}, {4, 4}, {3, 24}, {0.5, 4}, {0.25, 16}} {
		if got := coarseGridStep(tt.step); got != tt.want {
			t.Errorf("coarseGridStep(%v) = %v, want %v", tt.step, got, tt.want)
		}
	}
}

func ptr[T any](v T) *T { return &v }

// TestMoveHandleSnapsItsAxis: the arrow drags along one axis; the snap
// rounds that axis and the other stays at its start value.
func TestMoveHandleSnapsItsAxis(t *testing.T) {
	f := newFixture(t, Config{})
	f.s.SetSnap(SnapGrid)
	f.s.SetGrid(SquareGrid(8))
	f.open(doc(visual("a", 0, 0, 0)))
	f.settle()
	f.unzoom()
	f.update()
	o := f.e.Camera().WorldToScreen(gfx.Vec2{}, image.Pt(screenW, screenH))
	f.mouse(o.X, o.Y, input.MouseLeft) // select
	f.update()
	f.mouse(o.X, o.Y)
	f.update()
	f.gesture(gfx.Vec2{X: o.X + 20, Y: o.Y}, gfx.Vec2{X: o.X + 33.6, Y: o.Y + 11})
	if got := f.pos("a"); got != (gfx.Vec2{X: 16}) {
		t.Errorf("a at %v, want (16, 0)", got)
	}
}

// TestClickDoesNotSnap: pressing and releasing an object off the grid
// without moving the cursor leaves it where it is and reports no edit, in
// every mode; a drag back to the press leaves it there too.
func TestClickDoesNotSnap(t *testing.T) {
	start := gfx.Vec2{X: 3.4, Y: 2.6}
	for _, mode := range []SnapMode{SnapPixel, SnapGrid, SnapFree} {
		t.Run(mode.String(), func(t *testing.T) {
			f := newFixture(t, Config{})
			f.s.SetSnap(mode)
			f.open(doc(visual("a", start.X, start.Y, 0)))
			f.settle()
			f.unzoom()
			f.update()
			grab := f.e.Camera().WorldToScreen(start, image.Pt(screenW, screenH))
			f.gesture(grab, grab, grab) // press, hold two ticks, release
			if got := f.pos("a"); got != start || f.edits() != 0 {
				t.Errorf("after a click a is at %v with %d edits, want %v and none", got, f.edits(), start)
			}
			f.gesture(grab, gfx.Vec2{X: grab.X + 9, Y: grab.Y + 9}, grab)
			if got := f.pos("a"); got != start {
				t.Errorf("after a drag back a is at %v, want %v", got, start)
			}
		})
	}
}

func TestGridSnap(t *testing.T) {
	g := Grid{CellSize: gfx.Vec2{X: 8, Y: 6}, Origin: gfx.Vec2{X: 3, Y: -1}}
	tests := []struct{ p, axes, want gfx.Vec2 }{
		{gfx.Vec2{X: 10, Y: 10}, bothAxes, gfx.Vec2{X: 11, Y: 11}},
		{gfx.Vec2{X: -6, Y: -5}, bothAxes, gfx.Vec2{X: -5, Y: -7}},
		{gfx.Vec2{X: 10, Y: 10}, gfx.Vec2{X: 1}, gfx.Vec2{X: 11, Y: 10}},
		{gfx.Vec2{X: 10, Y: 10}, gfx.Vec2{}, gfx.Vec2{X: 10, Y: 10}},
	}
	for _, tt := range tests {
		if got := g.Snap(tt.p, tt.axes); got != tt.want {
			t.Errorf("Snap(%v, %v) = %v, want %v", tt.p, tt.axes, got, tt.want)
		}
	}
}
