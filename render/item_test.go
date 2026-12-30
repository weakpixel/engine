package render

import (
	"image"
	"testing"

	"github.com/weakpixel/engine/gfx"
)

// TestItemBlend: an item without a previous position is drawn at Pos for
// every alpha; with one, the position blends and rotation and scale stay.
func TestItemBlend(t *testing.T) {
	it := Item{Pos: gfx.Vec2{X: 10}, Rot: 1, Scale: gfx.Vec2{X: 2, Y: 2}}
	cur := transform{pos: it.Pos, rot: 1, scale: it.Scale}
	for _, a := range []float32{0, 0.5, 1} {
		if got := it.at(a); got != cur {
			t.Fatalf("no previous position, alpha %v: %+v", a, got)
		}
	}
	it.MovedFrom(gfx.Vec2{})
	if got := it.at(0.5); got != (transform{pos: gfx.Vec2{X: 5}, rot: 1, scale: it.Scale}) {
		t.Fatalf("alpha 0.5: %+v", got)
	}
	if got := it.at(1); got != cur {
		t.Fatalf("alpha 1: %+v, want the current placement", got)
	}
}

// TestStillItemDoesNotMoveBetweenTicks: an item and a camera that stand still
// give the same screen position for every alpha. With a rounding error, tiles
// whose edges are at half pixels jump by a pixel and show gaps.
func TestStillItemDoesNotMoveBetweenTicks(t *testing.T) {
	screen := image.Pt(960, 540)
	cam := Camera{Pos: gfx.Vec2{X: 480, Y: 270}}
	cam.Snapshot()
	for x := float32(25); x < 960; x += 70 {
		it := Item{Pos: gfx.Vec2{X: x, Y: 505}}
		it.MovedFrom(it.Pos)
		for i := range 1000 {
			a := float32(i) / 1000
			view := cam.At(a)
			if got := it.at(a).toScreen(&view, screen).pos; got != it.Pos {
				t.Fatalf("alpha %v: drawn at %v, want %v", a, got, it.Pos)
			}
		}
	}
}
