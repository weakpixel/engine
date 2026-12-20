package worldfile

import "slices"

// Camera is the camera block of a world or a room: how the follow camera
// behaves while the world's rooms are loaded (see camera.md and worlds.md).
// Every field is optional; an absent field inherits from the level above
// (the game's own settings, then the world, then the room). The names are
// the values of the camera package's FollowMode, FollowAxes and ZoomMode.
type Camera struct {
	// Mode is a follow mode, one of [CameraModes]; "" inherits.
	Mode string `json:"mode,omitempty"`
	// Axes is the followed axes, one of [CameraAxes]; "" inherits.
	Axes string `json:"axes,omitempty"`
	// Zoom is the zoom policy; nil inherits. It merges as one unit: a room
	// that sets it replaces the world's whole zoom.
	Zoom *CameraZoom `json:"zoom,omitempty"`
	// Blend is the easing time of bounds and zoom changes, in seconds;
	// nil inherits, 0 means no easing.
	Blend *float64 `json:"blend,omitempty"`
}

// CameraZoom is the zoom policy of a [Camera] block.
type CameraZoom struct {
	// Mode is one of [CameraZoomModes]; required.
	Mode string `json:"mode"`
	// Value is the zoom of the "fixed" mode, positive; other modes ignore it.
	Value float64 `json:"value,omitempty"`
	// Integer rounds the zoom to whole numbers (or 1/n below 1).
	Integer bool `json:"integer,omitempty"`
}

// The valid names of a [Camera] block. They match the constants of package
// camera, which this package does not import (a test in package game checks
// it).
var (
	// CameraModes are the valid values of [Camera.Mode].
	CameraModes = []string{"default", "smooth", "deadzone", "spring", "lookahead", "static"}
	// CameraAxes are the valid values of [Camera.Axes].
	CameraAxes = []string{"both", "x", "y"}
	// CameraZoomModes are the valid values of [CameraZoom.Mode].
	CameraZoomModes = []string{"manual", "fixed", "fit", "fill", "fit-width", "fit-height"}
)

// IsZero reports whether the block sets nothing. A nil block is zero.
func (c *Camera) IsZero() bool {
	return c == nil || c.Mode == "" && c.Axes == "" && c.Zoom == nil && c.Blend == nil
}

// Merge returns c with every field that over sets replacing c's. Either may
// be nil; the result is a new block that shares nothing with them.
func (c *Camera) Merge(over *Camera) Camera {
	var out Camera
	for _, b := range []*Camera{c, over} {
		if b == nil {
			continue
		}
		if b.Mode != "" {
			out.Mode = b.Mode
		}
		if b.Axes != "" {
			out.Axes = b.Axes
		}
		if b.Zoom != nil {
			z := *b.Zoom
			out.Zoom = &z
		}
		if b.Blend != nil {
			v := *b.Blend
			out.Blend = &v
		}
	}
	return out
}

// check validates the block, adding every problem to e under path.
func (c *Camera) check(e *errs, path string) {
	if c == nil {
		return
	}
	if c.Mode != "" && !slices.Contains(CameraModes, c.Mode) {
		e.add(path+".mode", "unknown follow mode %q, want one of %v", c.Mode, CameraModes)
	}
	if c.Axes != "" && !slices.Contains(CameraAxes, c.Axes) {
		e.add(path+".axes", "unknown axes %q, want one of %v", c.Axes, CameraAxes)
	}
	if c.Blend != nil && *c.Blend < 0 {
		e.add(path+".blend", "must not be negative, got %g", *c.Blend)
	}
	if z := c.Zoom; z != nil {
		switch {
		case z.Mode == "":
			e.add(path+".zoom.mode", "missing")
		case !slices.Contains(CameraZoomModes, z.Mode):
			e.add(path+".zoom.mode", "unknown zoom mode %q, want one of %v", z.Mode, CameraZoomModes)
		case z.Mode == "fixed" && z.Value <= 0:
			e.add(path+".zoom.value", "the fixed zoom needs a positive value, got %g", z.Value)
		}
		if z.Mode != "fixed" && z.Value < 0 {
			e.add(path+".zoom.value", "must not be negative, got %g", z.Value)
		}
	}
}
