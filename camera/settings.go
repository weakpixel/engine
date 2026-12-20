package camera

import "time"

// Settings is the part of a [Rig] that describes how the camera behaves, as
// opposed to its state, its bounds, the shake and the parameters of the
// stages. A world file sets it per world and per room, and the engine
// applies it with [Rig.SetSettings]. The zero value is the default
// camera: follow both axes, the default mode, manual zoom, no blending.
type Settings struct {
	// Mode is the follow preset; see Rig.Mode.
	Mode FollowMode
	// Axes is the followed axes; see Rig.Axes.
	Axes FollowAxes
	// Zoom is the zoom policy; see Rig.Zoom.
	Zoom Zoom
	// Blend is the easing time of bounds and zoom changes; see Rig.Blend.
	Blend time.Duration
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
	return Settings{Mode: r.Mode, Axes: r.Axes, Zoom: r.Zoom, Blend: r.Blend}
}

// SetSettings replaces Mode, Axes, Zoom and Blend with s. It leaves the
// rig's state, Bounds, Shake and stage parameters alone, so the camera does
// not jump: the new settings take effect from the next tick (ease with
// Blend). It panics like [Settings.Check] and then changes nothing.
func (r *Rig) SetSettings(s Settings) {
	s.Check()
	r.Mode, r.Axes, r.Zoom, r.Blend = s.Mode, s.Axes, s.Zoom, s.Blend
}

// Check panics like [Settings.Check] for the rig's current settings.
func (r *Rig) Check() { r.Settings().Check() }
