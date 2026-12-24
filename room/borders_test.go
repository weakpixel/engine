package room

import (
	"slices"
	"testing"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// fileOf is a world of open rooms at the rectangles x, y, w, h, named a, b,
// c, ...; the ones listed in closed have closed borders.
func fileOf(closed string, rects ...[4]float64) *worldfile.File {
	f := &worldfile.File{Borders: worldfile.BordersOpen}
	for i, r := range rects {
		ref := worldfile.RoomRef{ID: string(rune('a' + i)), Position: worldfile.Vec{X: r[0], Y: r[1]}, Size: worldfile.Vec{X: r[2], Y: r[3]}}
		if slices.Contains([]byte(closed), ref.ID[0]) {
			ref.Borders = worldfile.BordersClosed
		}
		f.Rooms = append(f.Rooms, ref)
	}
	return f
}

func TestBordersConnect(t *testing.T) {
	a := [4]float64{0, 0, 100, 100}
	for _, tc := range []struct {
		name             string
		file             *worldfile.File
		linked, overlaps bool
	}{
		{"edge", fileOf("", a, [4]float64{100, 50, 100, 100}), true, false},
		{"edge below", fileOf("", a, [4]float64{20, 100, 10, 10}), true, false},
		{"rounding error", fileOf("", a, [4]float64{100.005, 0, 100, 100}), true, false},
		{"corner only", fileOf("", a, [4]float64{100, 100, 100, 100}), false, false},
		{"gap", fileOf("", a, [4]float64{101, 0, 100, 100}), false, false},
		{"overlap", fileOf("", a, [4]float64{90, 0, 100, 100}), true, true},
		{"one closed", fileOf("b", a, [4]float64{100, 0, 100, 100}), false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLayout(tc.file)
			if got := len(l.places[0].links) == 1 && len(l.places[1].links) == 1; got != tc.linked {
				t.Errorf("linked %v, want %v", got, tc.linked)
			}
			if got := l.connected(0, 1); got != tc.linked {
				t.Errorf("connected %v, want %v", got, tc.linked)
			}
			if got := len(l.overlaps) == 1; got != tc.overlaps {
				t.Errorf("overlaps %v", l.overlaps)
			}
		})
	}
}

// chain is a - b - c side by side, d (closed) after them, and e above b.
func chain() *layout {
	return newLayout(fileOf("d", [4]float64{0, 0, 100, 100}, [4]float64{100, 0, 100, 200},
		[4]float64{200, 0, 100, 100}, [4]float64{300, 0, 100, 100}, [4]float64{100, -100, 100, 100}))
}

func TestBordersChain(t *testing.T) {
	l := chain()
	for j, want := range []bool{true, true, true, false, true} {
		if got := l.connected(0, j); got != want {
			t.Errorf("a and %s connected: %v, want %v", l.places[j].id, got, want)
		}
	}
}

func TestBordersCrossed(t *testing.T) {
	l := chain()
	for _, tc := range []struct {
		name string
		here int
		p    gfx.Vec2
		want int
	}{
		{"inside", 0, gfx.Vec2{X: 50, Y: 50}, 0},
		{"just over the border", 0, gfx.Vec2{X: 103, Y: 50}, 0},
		{"in the next room", 0, gfx.Vec2{X: 105, Y: 99}, 1},
		{"back, just over the border", 1, gfx.Vec2{X: 97, Y: 50}, 1},
		{"back in the first room", 1, gfx.Vec2{X: 95, Y: 50}, 0},
		{"two rooms on", 0, gfx.Vec2{X: 250, Y: 50}, 2},
		{"in a closed room", 2, gfx.Vec2{X: 350, Y: 50}, 2},
		{"in no room", 0, gfx.Vec2{X: 50, Y: 150}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := l.crossed(tc.here, tc.p); got != tc.want {
				t.Errorf("crossed to %d, want %d", got, tc.want)
			}
		})
	}
}

func TestBordersReach(t *testing.T) {
	l := chain()
	rect := func(x0, y0, x1, y1 float32) gfx.Rect {
		return gfx.Rect{Min: gfx.Vec2{X: x0, Y: y0}, Max: gfx.Vec2{X: x1, Y: y1}}
	}
	for _, tc := range []struct {
		name   string
		here   int
		p, far gfx.Vec2
		want   gfx.Rect
	}{
		{"one room is far enough", 0, gfx.Vec2{X: 95, Y: 50}, gfx.Vec2{X: 60, Y: 60}, rect(0, 0, 200, 100)},
		{"through two rooms", 0, gfx.Vec2{X: 95, Y: 50}, gfx.Vec2{X: 160, Y: 60}, rect(0, 0, 300, 100)},
		{"nothing beside this height", 1, gfx.Vec2{X: 150, Y: 150}, gfx.Vec2{X: 200, Y: 60}, rect(100, 0, 200, 200)},
		{"up", 1, gfx.Vec2{X: 150, Y: 10}, gfx.Vec2{X: 10, Y: 60}, rect(100, -100, 200, 200)},
		{"above the room", 0, gfx.Vec2{X: 95, Y: -30}, gfx.Vec2{X: 60, Y: 10}, rect(0, 0, 200, 100)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := l.reach(tc.here, tc.p, tc.far); got != tc.want {
				t.Errorf("reach %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBordersGap(t *testing.T) {
	view := gfx.Rect{Max: gfx.Vec2{X: 100, Y: 50}}
	at := func(x, y float32) gfx.Rect {
		return gfx.Rect{Min: gfx.Vec2{X: x, Y: y}, Max: gfx.Vec2{X: x + 10, Y: y + 10}}
	}
	for _, tc := range []struct {
		r    gfx.Rect
		want float32
	}{{at(50, 20), 0}, {at(200, 0), 1}, {at(-60, 0), 0.5}, {at(0, 150), 2}, {at(200, 150), 2}} {
		if got := gap(view, tc.r); got != tc.want {
			t.Errorf("gap to %v is %v, want %v", tc.r, got, tc.want)
		}
	}
}
