package camera

import (
	"time"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/xmath"
)

// glide is a timed move of the camera to where the Rig puts it.
type glide struct {
	// length and at are the duration and the time since the start, in
	// seconds; length 0 is no glide.
	length, at float32
	// begun is set by the first tick, which reads from.
	begun bool
	// from and zoom are the camera at the start.
	from gfx.Vec2
	zoom float32
}

// Glide moves the camera within d from where it is to where the Rig puts
// it, position and zoom, slowly at both ends. Change the Rig first (its
// Bounds for another room, say) and call Glide in place of Snap: the follow
// itself snaps to its goal, whatever the Mode, and the camera arrives there
// when the glide ends, also when the target moves meanwhile. Snap ends a glide
// at once, and so does Glide with a d of zero or less.
//
// Without a target (and outside the static mode) the game moves the camera,
// and a glide only takes its time. It runs on the game time, so it waits
// while the time stands still.
func (r *Rig) Glide(d time.Duration) {
	r.Snap()
	if d > 0 {
		r.glide = glide{length: float32(d.Seconds())}
	}
}

// Gliding reports whether a [Rig.Glide] is under way.
func (r *Rig) Gliding() bool { return r.glide.length > 0 }

// begin remembers where the camera is, in the first tick of a glide.
func (g *glide) begin(cam *render.Camera) {
	if g.length > 0 && !g.begun {
		g.begun, g.from, g.zoom = true, cam.Pos, cam.Zoom
	}
}

// step moves cam, which the follow has just put on its goal, back to where
// the glide is after another dt seconds. moved and zoomed say what the
// follow wrote this tick, prev is Camera.Prev from before it: a glide does
// not jump.
func (g *glide) step(cam *render.Camera, prev render.CameraPose, moved, zoomed bool, dt float32) {
	if g.length <= 0 {
		return
	}
	g.at += dt
	k := xmath.EaseInOutSine(min(g.at/g.length, 1))
	if moved {
		cam.Pos, cam.Prev = g.from.Lerp(cam.Pos, k), prev
	}
	if zoomed {
		cam.Zoom = g.zoom + (cam.Zoom-g.zoom)*k
	}
	if g.at >= g.length {
		*g = glide{}
	}
}
