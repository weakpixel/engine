package camera

import "fmt"

// FollowMode selects how the camera follows its target. Each mode is a
// preset of a motion and the goal stages it turns on (see the package
// documentation and doc/guide/engine/camera.md):
//
//	mode       look-ahead  dead zone  motion
//	default    -           -          hard
//	smooth     -           -          smooth
//	deadzone   -           on         hard
//	spring     -           -          spring
//	lookahead  on          -          smooth
//	static     -           -          Blend (see FollowStatic)
//
// The zero value "" means FollowDefault. Values are plain strings so they
// read well in config files and logs.
//
// +game:enum
type FollowMode string

// The follow modes.
const (
	// FollowDefault puts the camera on the target every tick.
	FollowDefault FollowMode = "default"
	// FollowSmooth eases toward the target, independent of the tick rate
	// (Rig.Smooth).
	FollowSmooth FollowMode = "smooth"
	// FollowDeadZone leaves the camera still while the target moves inside
	// a rectangle around the view center, and pushes it along when the
	// target reaches an edge (Rig.DeadZone).
	FollowDeadZone FollowMode = "deadzone"
	// FollowSpring follows with a damped spring, which can overshoot when
	// under-damped (Rig.Spring).
	FollowSpring FollowMode = "spring"
	// FollowLookAhead eases toward a point ahead of the target in its
	// direction of motion (Rig.LookAhead, Rig.Smooth).
	FollowLookAhead FollowMode = "lookahead"
	// FollowStatic ignores the target: the camera stands on Rig.Anchor when
	// Rig.Anchored is set, else at the center of Rig.Bounds (a room's center
	// for a room), easing there over Rig.Blend. With neither, for zero Bounds it stays where it is. The rig moves the camera in
	// this mode with or without a Target; the shake still applies.
	FollowStatic FollowMode = "static"
)

// String returns the mode name, "default" for the zero value.
func (m FollowMode) String() string {
	if m == "" {
		return string(FollowDefault)
	}
	return string(m)
}

// Check panics with `camera: unknown follow mode "x"` unless m is one of
// the FollowMode constants or the zero value.
func (m FollowMode) Check() { m.preset() }

// known reports whether m is one of the constants or the zero value.
func (m FollowMode) known() bool {
	switch m {
	case "", FollowDefault, FollowSmooth, FollowDeadZone, FollowSpring, FollowLookAhead, FollowStatic:
		return true
	}
	return false
}

// motion is how the follow position moves toward the shaped goal.
type motion uint8

const (
	motionHard motion = iota
	motionSmooth
	motionSpring
)

// preset is the pipeline a FollowMode selects.
type preset struct {
	motion    motion
	deadZone  bool
	lookAhead bool
	// static ignores the target and the stages.
	static bool
}

// preset resolves m. It panics for an unknown mode; the message is only
// formatted on that path, so the steady state does not allocate.
func (m FollowMode) preset() preset {
	switch m {
	case "", FollowDefault:
		return preset{motion: motionHard}
	case FollowSmooth:
		return preset{motion: motionSmooth}
	case FollowDeadZone:
		return preset{motion: motionHard, deadZone: true}
	case FollowSpring:
		return preset{motion: motionSpring}
	case FollowLookAhead:
		return preset{motion: motionSmooth, lookAhead: true}
	case FollowStatic:
		return preset{static: true}
	}
	panic(fmt.Sprintf("camera: unknown follow mode %q", string(m)))
}
