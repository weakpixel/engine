package editor

import (
	"testing"

	"github.com/weakpixel/engine/gfx"
)

func TestOpenBorders(t *testing.T) {
	room := func(x, y, w, h float32, open bool) Room {
		return Room{Position: gfx.Vec2{X: x, Y: y}, Size: gfx.Vec2{X: w, Y: h}, Open: open}
	}
	a := room(0, 0, 100, 100, true)
	for _, tc := range []struct {
		name string
		b    Room
		want []gfx.Rect
	}{
		{"beside", room(100, 50, 100, 100, true), []gfx.Rect{{Min: gfx.Vec2{X: 100, Y: 50}, Max: gfx.Vec2{X: 100, Y: 100}}}},
		{"below", room(-50, 100, 100, 20, true), []gfx.Rect{{Min: gfx.Vec2{X: 0, Y: 100}, Max: gfx.Vec2{X: 50, Y: 100}}}},
		{"closed", room(100, 50, 100, 100, false), nil},
		{"corner", room(100, 100, 100, 100, true), nil},
		{"gap", room(104, 0, 100, 100, true), nil},
		{"overlap", room(90, 0, 100, 100, true), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := openBorders([]Room{a, tc.b})
			if len(got) != len(tc.want) || len(got) == 1 && got[0].edge != tc.want[0] {
				t.Errorf("borders %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSlidingBorders(t *testing.T) {
	a := Room{Size: gfx.Vec2{X: 10, Y: 10}, Open: true}
	b := Room{Position: gfx.Vec2{X: 10}, Size: gfx.Vec2{X: 10, Y: 10}, Open: true, Slides: true}
	if got := openBorders([]Room{a, b}); len(got) != 1 || !got[0].slides {
		t.Errorf("borders %v, want one that slides", got)
	}
}
