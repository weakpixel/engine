package camera

import "github.com/weakpixel/engine/gfx"

// Zone is a part of a room with a camera of its own: while the entity the
// camera follows is inside, the view keeps to the zone and uses the zone's
// zoom and mode, and the camera glides in and out. The area is the rectangle
// from the entity's Transform.Pos (its top-left corner) with Size; rotation
// and scale are ignored. The engine applies zones to the [Rig]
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
	// Zoom is the zoom inside the zone. 0 keeps the room's.
	//
	// +game:editor:min=0,step=0.25
	Zoom float32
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
}

// DefaultZoneTime is how long, in seconds, the camera takes to move into and
// out of a [Zone] with a zero Time.
const DefaultZoneTime = 0.5

// Rect returns the zone's area for an entity at pos.
func (z Zone) Rect(pos gfx.Vec2) gfx.Rect { return gfx.Rect{Min: pos, Max: pos.Add(z.Size)} }

// Check panics like [FollowMode.Check] and [FollowAxes.Check] for an unknown
// Mode or Axes.
func (z Zone) Check() {
	z.Mode.Check()
	z.Axes.Check()
}

// Over returns s, the settings outside of the zone, with the zone's own over
// them, for the area the zone covers.
func (z Zone) Over(s Settings, area gfx.Rect) Settings {
	if z.Mode != "" {
		s.Mode = z.Mode
	}
	if z.Axes != "" {
		s.Axes = z.Axes
	}
	if z.Zoom > 0 {
		s.Zoom = Zoom{Mode: ZoomFixed, Value: z.Zoom}
	}
	s.Anchor, s.Anchored = area.Center(), true
	return s
}
