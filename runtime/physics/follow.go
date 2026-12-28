package physics

import (
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/tween"
)

// KinematicTarget moves a kinematic body to Target every tick by setting its
// Velocity to (Target - Pos) / dt, so a platform driven by a tween (see
// [KinematicTargetPos]) is an ordinary kinematic body: it carries riders, drags
// crates by friction and pushes with momentum. Tweening Transform.Pos
// instead teleports the platform after physics has run.
//
// A fresh KinematicTarget takes the body's position as its target on the first tick
// physics sees it, so it never jumps to the origin. Removing KinematicTarget leaves
// the body with its last Velocity: zero it.
//
// Target is set by code and tweens, so editors hide the component and add
// it through a feature.
//
// +game:component:internal=true
type KinematicTarget struct {
	// Target is the position the body reaches at the end of the tick.
	//
	// +game:runtime
	Target gfx.Vec2 `json:"-"`

	started bool // Target holds a real target
}

// KinematicTargetPos is the tween lens of KinematicTarget.Target:
//
//	tween.To(tw, platform, physics.KinematicTargetPos, gfx.Vec2{X: 300, Y: 80}, 2)
var KinematicTargetPos = tween.NewLens(func(f *KinematicTarget) *gfx.Vec2 { return &f.Target }, tween.LerpVec2)
