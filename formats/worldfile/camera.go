package worldfile

import (
	"errors"
	"slices"
)

// Camera is the camera block of a world or a room: how the follow camera
// behaves while the world's rooms are loaded (see camera.md and worlds.md).
// Every field is optional; an absent field inherits from the block above
// (the game's own settings, then the world, then the room). The names are
// the values of the camera package's FollowMode, FollowAxes and ZoomMode.
type Camera struct {
	// Mode is a follow mode, one of [CameraModes]; "" inherits.
	Mode string `json:"mode,omitempty"`
	// Axes is the followed axes, one of [CameraAxes]; "" inherits.
	Axes string `json:"axes,omitempty"`
	// Anchor is where a static camera stands, in pixels from the room's
	// top-left corner; nil is the center. Only a room sets it, because rooms
	// have different sizes.
	Anchor *Vec `json:"anchor,omitempty"`
	// Zoom is the zoom policy; nil inherits. It merges as one unit: a room
	// that sets it replaces the world's whole zoom.
	Zoom *CameraZoom `json:"zoom,omitempty"`
	// Blend is the easing time of bounds and zoom changes, in seconds;
	// nil inherits, 0 means no easing.
	Blend *float64 `json:"blend,omitempty"`
	// Smooth, DeadZone, Spring and LookAhead are the parameters of the
	// follow stages; nil inherits. They merge field by field, unlike Zoom,
	// and a field set to 0 means the engine's default (camera.md).
	Smooth    *CameraSmooth    `json:"smooth,omitempty"`
	DeadZone  *CameraDeadZone  `json:"deadZone,omitempty"`
	Spring    *CameraSpring    `json:"spring,omitempty"`
	LookAhead *CameraLookAhead `json:"lookAhead,omitempty"`
	// Teleport is the distance in world pixels beyond which the camera
	// snaps to a moved target (Rig.TeleportDistance); nil inherits, 0 turns
	// it off.
	Teleport *float64 `json:"teleport,omitempty"`
}

// CameraSmooth is the "smooth" object of a [Camera] block (Rig.Smooth).
type CameraSmooth struct {
	// Time is the easing time constant in seconds; nil inherits.
	Time *float64 `json:"time,omitempty"`
}

// CameraDeadZone is the "deadZone" object of a [Camera] block (Rig.DeadZone).
type CameraDeadZone struct {
	// On adds the dead-zone stage to a mode other than deadzone; nil
	// inherits, so a room can turn the world's stage off with false.
	On *bool `json:"on,omitempty"`
	// Size is the window's full size in world pixels; nil inherits. It
	// merges as one unit. The engine halves it for Rig.DeadZone.HalfSize.
	Size *CameraSize `json:"size,omitempty"`
}

// CameraSize is a width and a height in world pixels.
type CameraSize struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// CameraSpring is the "spring" object of a [Camera] block (Rig.Spring).
type CameraSpring struct {
	// Frequency is the natural frequency in Hz; nil inherits.
	Frequency *float64 `json:"frequency,omitempty"`
	// Damping is the damping ratio; nil inherits.
	Damping *float64 `json:"damping,omitempty"`
}

// CameraLookAhead is the "lookAhead" object of a [Camera] block
// (Rig.LookAhead).
type CameraLookAhead struct {
	// On adds the look-ahead stage to a mode other than lookahead; nil
	// inherits.
	On *bool `json:"on,omitempty"`
	// Distance is how far ahead, in world pixels; nil inherits.
	Distance *float64 `json:"distance,omitempty"`
	// Time is the easing time of the look offset in seconds; nil inherits.
	Time *float64 `json:"time,omitempty"`
	// MinSpeed is the target speed in world pixels per second below which
	// the look offset returns to zero; nil inherits.
	MinSpeed *float64 `json:"minSpeed,omitempty"`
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

// IsZero reports whether the block sets nothing. A nil block is zero, and
// so is a stage object that sets no field.
func (c *Camera) IsZero() bool {
	return c == nil || c.Mode == "" && c.Axes == "" && c.Anchor == nil && c.Zoom == nil && c.Blend == nil &&
		c.Teleport == nil && !c.Smooth.sets() && !c.DeadZone.sets() && !c.Spring.sets() && !c.LookAhead.sets()
}

func (s *CameraSmooth) sets() bool { return s != nil && s.Time != nil }

func (d *CameraDeadZone) sets() bool { return d != nil && (d.On != nil || d.Size != nil) }

func (s *CameraSpring) sets() bool { return s != nil && (s.Frequency != nil || s.Damping != nil) }

func (l *CameraLookAhead) sets() bool {
	return l != nil && (l.On != nil || l.Distance != nil || l.Time != nil || l.MinSpeed != nil)
}

// over returns *dst, or a new zero value when dst is nil, to set fields on.
func over[T any](dst **T) *T {
	if *dst == nil {
		*dst = new(T)
	}
	return *dst
}

// copyTo sets *dst to a copy of *v when v is set.
func copyTo[T any](dst **T, v *T) {
	if v != nil {
		c := *v
		*dst = &c
	}
}

// Merge returns c with every field that over sets replacing c's. Either may
// be nil; the result is a new block that shares nothing with them. The
// zoom and a dead zone's size are replaced as units; the other stage
// objects merge field by field. A stage that neither block sets is nil in
// the result.
func (c *Camera) Merge(over_ *Camera) Camera {
	var out Camera
	for _, b := range []*Camera{c, over_} {
		if b == nil {
			continue
		}
		if b.Mode != "" {
			out.Mode = b.Mode
		}
		if b.Axes != "" {
			out.Axes = b.Axes
		}
		copyTo(&out.Anchor, b.Anchor)
		copyTo(&out.Zoom, b.Zoom)
		copyTo(&out.Blend, b.Blend)
		copyTo(&out.Teleport, b.Teleport)
		if s := b.Smooth; s.sets() {
			copyTo(&over(&out.Smooth).Time, s.Time)
		}
		if d := b.DeadZone; d.sets() {
			o := over(&out.DeadZone)
			copyTo(&o.On, d.On)
			copyTo(&o.Size, d.Size)
		}
		if s := b.Spring; s.sets() {
			o := over(&out.Spring)
			copyTo(&o.Frequency, s.Frequency)
			copyTo(&o.Damping, s.Damping)
		}
		if l := b.LookAhead; l.sets() {
			o := over(&out.LookAhead)
			copyTo(&o.On, l.On)
			copyTo(&o.Distance, l.Distance)
			copyTo(&o.Time, l.Time)
			copyTo(&o.MinSpeed, l.MinSpeed)
		}
	}
	return out
}

// Validate returns every mistake in the block, each with the path of its
// field ("camera.zoom.mode"), joined, or nil. A nil block is valid.
func (c *Camera) Validate() error {
	var e errs
	c.check(&e, "camera")
	return errors.Join(e...)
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
	nonNeg := func(sub string, v *float64) {
		if v != nil && *v < 0 {
			e.add(path+"."+sub, "must not be negative, got %g", *v)
		}
	}
	nonNeg("teleport", c.Teleport)
	if s := c.Smooth; s != nil {
		nonNeg("smooth.time", s.Time)
	}
	if d := c.DeadZone; d != nil && d.Size != nil && (d.Size.X < 0 || d.Size.Y < 0) {
		e.add(path+".deadZone.size", "must not be negative, got %g x %g", d.Size.X, d.Size.Y)
	}
	if s := c.Spring; s != nil {
		nonNeg("spring.frequency", s.Frequency)
		nonNeg("spring.damping", s.Damping)
	}
	if l := c.LookAhead; l != nil {
		nonNeg("lookAhead.distance", l.Distance)
		nonNeg("lookAhead.time", l.Time)
		nonNeg("lookAhead.minSpeed", l.MinSpeed)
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
