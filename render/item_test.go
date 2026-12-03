package render

import (
	"math"
	"testing"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/xmath"
)

// TestItemBlend: an item without Prev is drawn at its pose for every alpha;
// with one, position and scale blend linearly, rotation along the shorter
// arc, and a scale axis that changes sign snaps.
func TestItemBlend(t *testing.T) {
	it := Item{Pos: gfx.Vec2{X: 10}, Rot: 1, Scale: gfx.Vec2{X: 2, Y: 2}}
	for _, a := range []float32{0, 0.5, 1} {
		if got := it.at(a); got != (transform{pos: it.Pos, rot: 1, scale: it.Scale}) {
			t.Fatalf("no Prev, alpha %v: %+v", a, got)
		}
	}
	it.Prev = gfx.Pose{Rot: 0, Scale: gfx.Vec2{X: 1, Y: -2}, Set: true}
	got := it.at(0.5)
	want := transform{pos: gfx.Vec2{X: 5}, rot: 0.5, scale: gfx.Vec2{X: 1.5, Y: 2}}
	if got != want {
		t.Fatalf("alpha 0.5: %+v, want %+v", got, want)
	}
	if got := it.at(0); got.pos != (gfx.Vec2{}) || got.rot != 0 || got.scale != (gfx.Vec2{X: 1, Y: 2}) {
		t.Fatalf("alpha 0: %+v, want the previous pose with Y snapped", got)
	}
	if got := it.at(1); got != (transform{pos: it.Pos, rot: 1, scale: it.Scale}) {
		t.Fatalf("alpha 1: %+v, want the current pose", got)
	}
	// Across ±π: 3 to -3 radians turns 0.28 forward, not 6 back.
	it.Rot, it.Prev.Rot = -3, 3
	half := float32(3 + 0.5*(2*math.Pi-6))
	if d := xmath.AngleDiff(it.at(0.5).rot, half); d > 1e-4 || d < -1e-4 {
		t.Fatalf("wrapped rotation halfway = %v, want about %v", it.at(0.5).rot, half)
	}
}

// TestItemMovedFrom: the previous pose of a moved item keeps its rotation
// and scale.
func TestItemMovedFrom(t *testing.T) {
	it := Item{Pos: gfx.Vec2{X: 4}, Rot: 0.3, Scale: gfx.Vec2{X: 2, Y: 1}}
	it.MovedFrom(gfx.Vec2{X: 1})
	if want := (gfx.Pose{Pos: gfx.Vec2{X: 1}, Rot: 0.3, Scale: gfx.Vec2{X: 2, Y: 1}, Set: true}); it.Prev != want {
		t.Fatalf("Prev %+v, want %+v", it.Prev, want)
	}
}
