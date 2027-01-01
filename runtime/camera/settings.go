package camera

import (
	"time"

	"github.com/weakpixel/engine/gfx"
)

// Settings is the part of a [Rig] that describes how the camera behaves, as
// opposed to its state, its bounds and the shake: the follow preset, the
// axes, the place of a static camera, the zoom and the blend, and the parameters of the follow stages. A
// world file sets it per world and per room, and the engine
// applies it with [Rig.SetSettings]. The zero value is the default
// camera: follow both axes, the default mode, manual zoom, no blending, the
// default stage parameters and no teleport.
type Settings struct {
	// Mode is the follow preset; see Rig.Mode.
	Mode FollowMode
	// Axes is the followed axes; see Rig.Axes.
	Axes FollowAxes
	// Anchor and Anchored are the place of a static camera; see Rig.Anchor.
	Anchor   gfx.Vec2
	Anchored bool
	// Zoom is the zoom policy; see Rig.Zoom.
	Zoom Zoom
	// Blend is the easing time of bounds and zoom changes; see Rig.Blend.
	Blend time.Duration
	// Smooth, DeadZone, Spring and LookAhead are the parameters of the
	// follow stages; see the Rig fields of the same names.
	Smooth    Smooth
	DeadZone  DeadZone
	Spring    Spring
	LookAhead LookAhead
	// TeleportDistance snaps the camera to a moved target; see
	// Rig.TeleportDistance.
	TeleportDistance float32
}

// Check panics like [FollowMode.Check], [FollowAxes.Check] and [Zoom.Check]
// for an unknown mode, axes or zoom mode, and for a negative Blend with
// `camera: negative Blend`.
func (s Settings) Check() {
	s.Mode.Check()
	s.Axes.Check()
	s.Zoom.Check()
	if s.Blend < 0 {
		panic("camera: negative Blend")
	}
}

// Settings returns the rig's current [Settings].
func (r *Rig) Settings() Settings {
	return Settings{
		Mode: r.Mode, Axes: r.Axes, Anchor: r.Anchor, Anchored: r.Anchored, Zoom: r.Zoom, Blend: r.Blend,
		Smooth: r.Smooth, DeadZone: r.DeadZone, Spring: r.Spring, LookAhead: r.LookAhead,
		TeleportDistance: r.TeleportDistance,
	}
}

// SetSettings replaces the fields of [Settings] with s. It leaves the
// rig's state, Bounds and Shake alone, so the camera does not jump: the new
// settings take effect from the next tick (ease with Blend). It panics like
// [Settings.Check] and then changes nothing.
func (r *Rig) SetSettings(s Settings) {
	s.Check()
	r.Mode, r.Axes, r.Zoom, r.Blend = s.Mode, s.Axes, s.Zoom, s.Blend
	r.Anchor, r.Anchored = s.Anchor, s.Anchored
	r.Smooth, r.DeadZone, r.Spring, r.LookAhead = s.Smooth, s.DeadZone, s.Spring, s.LookAhead
	r.TeleportDistance = s.TeleportDistance
}

// Check panics like [Settings.Check] for the rig's current settings.
func (r *Rig) Check() { r.Settings().Check() }
