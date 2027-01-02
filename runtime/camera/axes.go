package camera

import (
	"fmt"

	"github.com/weakpixel/engine/gfx"
)

// FollowAxes selects the axes on which the camera follows its target. On a
// locked axis the camera sits at the center of [Rig.Bounds] on that axis
// (or, with zero Bounds, keeps the position it has). The zero value "" means
// AxesBoth. Values are plain strings so they read well in config files.
//
// +game:enum
type FollowAxes string

// The follow axes.
const (
	// AxesBoth follows the target on both axes.
	AxesBoth FollowAxes = "both"
	// AxesX follows the target on X only; Y is locked.
	AxesX FollowAxes = "x"
	// AxesY follows the target on Y only; X is locked.
	AxesY FollowAxes = "y"
)

// String returns the axes name, "both" for the zero value.
func (a FollowAxes) String() string {
	if a == "" {
		return string(AxesBoth)
	}
	return string(a)
}

// Check panics with `camera: unknown follow axes "x"` unless a is one of
// the FollowAxes constants or the zero value.
func (a FollowAxes) Check() {
	if !a.known() {
		panic(fmt.Sprintf("camera: unknown follow axes %q", string(a)))
	}
}

// known reports whether a is one of the constants or the zero value.
func (a FollowAxes) known() bool { return a == "" || a == AxesBoth || a == AxesX || a == AxesY }

// locks reports which axes are locked.
func (a FollowAxes) locks() (x, y bool) { return a == AxesY, a == AxesX }

// aim returns the goal the pipeline moves toward: goal with the locked axes
// replaced by the center of bounds, or by hold (where the camera is) when
// bounds is the zero Rect. The static mode has no target to aim at, see
// [Rig.stand].
func aim(goal, hold gfx.Vec2, bounds gfx.Rect, axes FollowAxes) gfx.Vec2 {
	lockX, lockY := axes.locks()
	if !lockX && !lockY {
		return goal
	}
	c := centerOr(bounds, hold)
	if lockX {
		goal.X = c.X
	}
	if lockY {
		goal.Y = c.Y
	}
	return goal
}

// stand returns where the static mode puts the camera: on the anchor, else
// at the center of Bounds, else at hold, where it is.
func (r *Rig) stand(hold gfx.Vec2) gfx.Vec2 {
	if r.Anchored {
		return r.Anchor
	}
	return centerOr(r.Bounds, hold)
}

// centerOr returns the center of bounds, or hold for the zero Rect.
func centerOr(bounds gfx.Rect, hold gfx.Vec2) gfx.Vec2 {
	if bounds == (gfx.Rect{}) {
		return hold
	}
	return bounds.Center()
}
