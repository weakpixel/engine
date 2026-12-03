package render

import (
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
