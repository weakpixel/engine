package camera

import (
	"fmt"

	"github.com/weakpixel/engine/gfx"
)

// FollowAxes selects the axes on which the camera follows its target. On a
// locked axis the camera sits at the center of [Rig.Bounds] on that axis
// (or, with zero Bounds, keeps the position it has). The zero value "" means
// AxesBoth. Values are plain strings so they read well in config files.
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
	switch a {
	case "", AxesBoth, AxesX, AxesY:
		return
	}
	panic(fmt.Sprintf("camera: unknown follow axes %q", string(a)))
}

// locks reports which axes are locked.
func (a FollowAxes) locks() (x, y bool) { return a == AxesY, a == AxesX }

// aim returns the goal the pipeline moves toward: goal with the locked axes
// replaced by the center of bounds, or by hold (where the camera is) when
// bounds is the zero Rect. The static mode locks both axes.
func aim(goal, hold gfx.Vec2, bounds gfx.Rect, static bool, axes FollowAxes) gfx.Vec2 {
	lockX, lockY := axes.locks()
	if static {
		lockX, lockY = true, true
	}
	if !lockX && !lockY {
		return goal
	}
	c := hold
	if bounds != (gfx.Rect{}) {
		c = bounds.Center()
	}
	if lockX {
		goal.X = c.X
	}
	if lockY {
		goal.Y = c.Y
	}
	return goal
}
