package camera

import (
	"cmp"
	"errors"
	"fmt"
	"time"

	"github.com/weakpixel/engine/gfx"
)

// Zone is a part of a room with a camera of its own: while the entity the
// camera follows is inside, the view keeps to the zone and uses the zone's
// settings, and the camera glides in and out. An empty field, and a number of
// 0, keeps what the room has. The area is the rectangle from the entity's
// Transform.Pos (its top-left corner) with Size; rotation and scale are
// ignored. The engine applies zones to the [Rig]
// (game.Engine), see doc/guide/engine/camera.md#camera-zones.
//
// A zone counts in the room its center is in. Where zones overlap, the
// highest Priority wins, then the smaller area, then the lower entity ID.
//
// +game:component:name=CameraZone
type Zone struct {
	// Size is the width and height of the area, in world units. A zone
	// without a size does nothing.
	Size gfx.Vec2
	// Mode is the follow mode inside the zone: default, smooth, deadzone,
	// spring, lookahead or static, which shows the zone's center. Empty keeps
	// the room's.
	Mode FollowMode
	// Axes is the axes the camera follows inside the zone: both, x or y.
	// Empty keeps the room's.
	Axes FollowAxes
	// ZoomMode is how the zone sets the zoom: fixed to Zoom; fit, fill,
	// fit-width or fit-height to the size of the zone, or of the room if Free
	// is set; or manual, which leaves the zoom to the game. Empty is fixed
	// with a Zoom above 0, and else keeps the room's.
	ZoomMode ZoomMode
	// Zoom is the zoom of the fixed mode.
	//
	// +game:editor:min=0,step=0.25
	Zoom float32
	// WholeZoom rounds the zone's zoom down to a whole number, like
	// Zoom.Integer.
	WholeZoom bool
	// Free lets the view leave the zone: it stays inside the room, as
	// outside of the zone. Without it the view stays inside the zone.
	Free bool
	// Time is how long the camera takes to move in and out, in seconds. 0
	// means DefaultZoneTime, and a negative time jumps.
	//
	// +game:editor:unit=s,step=0.1
	Time float32
	// Priority picks among zones that overlap; higher wins.
	Priority int16

	// SmoothTime is the time constant of the smooth motion, in seconds.
	//
	// +game:editor:unit=s,min=0,step=0.05
	SmoothTime float32
	// SpringFrequency is the stiffness of the spring, in Hz.
	//
	// +game:editor:unit=Hz,min=0,step=0.5
	SpringFrequency float32
	// SpringDamping is the damping ratio of the spring: 1 does not overshoot,
	// less does.
	//
	// +game:editor:min=0,step=0.1
	SpringDamping float32
	// DeadZone adds the dead zone to a mode without one, or takes the room's
	// away.
	DeadZone ZoneSwitch
	// DeadZoneSize is the width and height of the dead zone, in world units.
	// Both have to be above 0 to count.
	//
	// +game:editor:min=0,step=1
	DeadZoneSize gfx.Vec2
	// LookAhead adds the look-ahead to a mode without one, or takes the
	// room's away.
	LookAhead ZoneSwitch
	// LookAheadDistance is how far the camera looks ahead, in world units.
	//
	// +game:editor:min=0,step=1
	LookAheadDistance float32
	// LookAheadTime is how long the look-ahead takes to shift, in seconds.
	//
	// +game:editor:unit=s,min=0,step=0.05
	LookAheadTime float32
	// LookAheadMinSpeed is the speed of the target below which the camera
	// looks straight at it, in world units per second.
	//
	// +game:editor:unit=u/s,min=0,step=1
	LookAheadMinSpeed float32
}

// ZoneSwitch turns a follow stage on or off inside a [Zone]. The zero value
// "" keeps what the room has.
//
// +game:enum
type ZoneSwitch string

// The switch positions.
const (
	ZoneOn  ZoneSwitch = "on"  // the zone has the stage
	ZoneOff ZoneSwitch = "off" // the zone does not have the stage
)

// DefaultZoneTime is how long, in seconds, the camera takes to move into and
// out of a [Zone] with a zero Time.
const DefaultZoneTime = 0.5

// Rect returns the zone's area for an entity at pos.
func (z Zone) Rect(pos gfx.Vec2) gfx.Rect { return gfx.Rect{Min: pos, Max: pos.Add(z.Size)} }

// Validate returns the mistakes in z, joined: an unknown Mode, Axes, ZoomMode,
// DeadZone or LookAhead, a fixed ZoomMode without a Zoom, and a negative
// number. A negative Time is none, it jumps. Without a mistake it does not
// allocate: the engine calls it every tick.
func (z Zone) Validate() error {
	var errs []error
	wrong := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if !z.Mode.known() {
		wrong("unknown Mode %q, want default, smooth, deadzone, spring, lookahead or static", string(z.Mode))
	}
	if !z.Axes.known() {
		wrong("unknown Axes %q, want both, x or y", string(z.Axes))
	}
	if !z.ZoomMode.known() {
		wrong("unknown ZoomMode %q, want manual, fixed, fit, fill, fit-width or fit-height", string(z.ZoomMode))
	}
	if !z.DeadZone.known() {
		wrong("unknown DeadZone %q, want on or off", string(z.DeadZone))
	}
	if !z.LookAhead.known() {
		wrong("unknown LookAhead %q, want on or off", string(z.LookAhead))
	}
	if z.ZoomMode == ZoomFixed && z.Zoom <= 0 {
		wrong("ZoomMode fixed needs a Zoom above 0")
	}
	for _, n := range [...]struct {
		name  string
		value float32
	}{
		{"Zoom", z.Zoom}, {"SmoothTime", z.SmoothTime},
		{"SpringFrequency", z.SpringFrequency}, {"SpringDamping", z.SpringDamping},
		{"DeadZoneSize", min(z.DeadZoneSize.X, z.DeadZoneSize.Y)},
		{"LookAheadDistance", z.LookAheadDistance}, {"LookAheadTime", z.LookAheadTime}, {"LookAheadMinSpeed", z.LookAheadMinSpeed},
	} {
		if n.value < 0 {
			wrong("%s must not be negative, got %v", n.name, n.value)
		}
	}
	return errors.Join(errs...)
}

// Check panics with `camera: zone: ` and the mistakes if z has any
// ([Zone.Validate]).
func (z Zone) Check() {
	if err := z.Validate(); err != nil {
		panic("camera: zone: " + err.Error())
	}
}

// Over returns s, the settings outside of the zone, with the zone's own over
// them, for the area the zone covers. z has to be valid ([Zone.Validate]).
func (z Zone) Over(s Settings, area gfx.Rect) Settings {
	s.Mode = cmp.Or(z.Mode, s.Mode)
	s.Axes = cmp.Or(z.Axes, s.Axes)
	if zoom, ok := z.zoom(); ok {
		s.Zoom = zoom
	}
	s.Smooth.Time = cmp.Or(duration(z.SmoothTime), s.Smooth.Time)
	s.Spring.Frequency = cmp.Or(z.SpringFrequency, s.Spring.Frequency)
	s.Spring.Damping = cmp.Or(z.SpringDamping, s.Spring.Damping)
	s.DeadZone.On = z.DeadZone.over(s.DeadZone.On)
	if z.DeadZoneSize.X > 0 && z.DeadZoneSize.Y > 0 {
		s.DeadZone.HalfSize = z.DeadZoneSize.Mul(0.5)
	}
	s.LookAhead.On = z.LookAhead.over(s.LookAhead.On)
	s.LookAhead.Distance = cmp.Or(z.LookAheadDistance, s.LookAhead.Distance)
	s.LookAhead.Time = cmp.Or(duration(z.LookAheadTime), s.LookAhead.Time)
	s.LookAhead.MinSpeed = cmp.Or(z.LookAheadMinSpeed, s.LookAhead.MinSpeed)
	s.Anchor, s.Anchored = area.Center(), true
	return s
}

// zoom returns the zone's zoom policy, false if it keeps the room's.
func (z Zone) zoom() (Zoom, bool) {
	mode := z.ZoomMode
	if mode == "" && z.Zoom > 0 {
		mode = ZoomFixed
	}
	if mode == "" {
		return Zoom{}, false
	}
	out := Zoom{Mode: mode, Integer: z.WholeZoom}
	if mode == ZoomFixed {
		out.Value = z.Zoom
	}
	return out, true
}

// over returns whether the stage is on inside the zone, where the room has
// it on or off.
func (s ZoneSwitch) over(room bool) bool {
	if s == "" {
		return room
	}
	return s == ZoneOn
}

func (s ZoneSwitch) known() bool { return s == "" || s == ZoneOn || s == ZoneOff }

// duration converts the seconds of a component.
func duration(seconds float32) time.Duration {
	return time.Duration(float64(seconds) * float64(time.Second))
}
