package game

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/camera"
)

// This file applies the camera zones of the current room (camera.Zone) to the
// rig, over the room's settings (room-camera.go).

// zoneExit is how far, in world units, the target has to be out of a zone
// before the camera leaves it, so a target that stands on the edge does not
// flip it. It is the distance of an open border (room.crossDepth).
const zoneExit = 4

// cameraZone is a zone of the World with its area.
type cameraZone struct {
	entity ecs.Entity
	zone   camera.Zone
	area   gfx.Rect
}

// before reports whether a wins over b where both contain the target.
func (a cameraZone) before(b cameraZone) bool {
	return cmp.Or(
		cmp.Compare(b.zone.Priority, a.zone.Priority),
		cmp.Compare(a.area.W()*a.area.H(), b.area.W()*b.area.H()),
		cmp.Compare(a.entity.ID, b.entity.ID),
	) < 0
}

// same reports whether b is a with the same camera, perhaps as another
// entity: a reload spawns the objects of a room again.
func (a cameraZone) same(b cameraZone) bool { return a.zone == b.zone && a.area == b.area }

// zoneState is the zone that is applied to the rig.
type zoneState struct {
	in cameraZone // the zero entity for none
	// held is set while the zone set the rig's Bounds: to in.area, from
	// outside, which come back when the camera leaves it.
	held    bool
	outside gfx.Rect
	// owed is the time of the glide out of a zone that was left since the
	// last tick, 0 for none.
	owed float32
	// reported are the zones whose mistakes were reported.
	reported map[ecs.Entity]bool
}

// zoneSystem picks and applies the zone of each tick, right before the follow
// camera runs, when everything that moves the target has run.
type zoneSystem struct {
	e    *Engine
	view ecs.View2[camera.Zone, gfx.Transform]
}

func newZoneSystem(e *Engine) *zoneSystem {
	return &zoneSystem{e: e, view: ecs.NewView2[camera.Zone, gfx.Transform](e.world)}
}

// Run implements system.Runner.
func (s *zoneSystem) Run(*system.Context) {
	c := &s.e.cam
	next := s.pick()
	switch {
	case next.entity == c.zone.in.entity && next.same(c.zone.in):
	case next.entity == (ecs.Entity{}):
		s.e.leaveCameraZone()
		s.e.applyCameraSettings()
	case next.entity == c.zone.in.entity || next.same(c.zone.in):
		// The zone itself changed, or its room was loaded again: the view
		// goes along with it.
		s.e.enterCameraZone(next)
	default:
		s.e.leaveCameraZone()
		s.e.enterCameraZone(next)
		c.zone.owed = zoneTime(next.zone)
	}
	s.e.glideZone()
	s.e.returnZoom()
}

// pick returns the zone the target is in, the zero cameraZone for none.
func (s *zoneSystem) pick() cameraZone {
	c := &s.e.cam
	if c.owner == nil || s.e.cfg.NoRoomCamera {
		return cameraZone{}
	}
	room, _ := s.e.currentRoom(c.owner.world)
	inside := roomRect(room)
	var best cameraZone
	// The target is looked up at the first zone, so a game without zones
	// pays for one empty query.
	var target gfx.Vec2
	asked, has := false, false
	for en, comp := range s.view.Each() {
		z, t := comp.Unpack()
		area := z.Rect(t.Pos)
		if area.Empty() || !inside.Contains(area.Center()) {
			continue
		}
		if !asked {
			asked = true
			target, has = s.e.cameraSys.Followed()
		}
		current := en == c.zone.in.entity
		reach := area
		if current {
			reach = area.Grow(zoneExit)
		}
		// Without a target the camera stays where it is, and so does its zone.
		if has && !reach.Contains(target) || !has && !current {
			continue
		}
		found := cameraZone{entity: en, zone: *z, area: area}
		if (best.entity == (ecs.Entity{}) || found.before(best)) && s.valid(found) {
			best = found
		}
	}
	return best
}

// valid reports whether the zone's mode and axes exist. It reports a mistake
// once per entity.
func (s *zoneSystem) valid(z cameraZone) bool {
	modeOK := z.zone.Mode == "" || slices.Contains(worldfile.CameraModes, string(z.zone.Mode))
	axesOK := z.zone.Axes == "" || slices.Contains(worldfile.CameraAxes, string(z.zone.Axes))
	if modeOK && axesOK {
		return true
	}
	st := &s.e.cam.zone
	if !st.reported[z.entity] {
		if st.reported == nil {
			st.reported = map[ecs.Entity]bool{}
		}
		st.reported[z.entity] = true
		if !modeOK {
			s.e.reportAssetError(fmt.Errorf("game: CameraZone at %v: unknown Mode %q, want one of %v", z.area.Min, z.zone.Mode, worldfile.CameraModes))
		}
		if !axesOK {
			s.e.reportAssetError(fmt.Errorf("game: CameraZone at %v: unknown Axes %q, want one of %v", z.area.Min, z.zone.Axes, worldfile.CameraAxes))
		}
	}
	return false
}

// zoneTime is how long the camera moves into and out of z, in seconds.
func zoneTime(z camera.Zone) float32 { return cmp.Or(z.Time, camera.DefaultZoneTime) }

// enterCameraZone applies z to the rig: its settings, and its area as the
// Bounds unless it is Free.
func (e *Engine) enterCameraZone(z cameraZone) {
	e.releaseZoneBounds()
	st := &e.cam.zone
	st.in = z
	if !z.zone.Free {
		st.held, st.outside = true, e.rig.Bounds
		e.rig.Bounds, e.rig.Reach = z.area, gfx.Rect{}
	}
	e.applyCameraSettings()
}

// leaveCameraZone takes the zone, if there is one, back from the rig's Bounds
// and remembers that the camera has to glide out of it. The caller applies
// the settings.
func (e *Engine) leaveCameraZone() {
	st := &e.cam.zone
	if st.in.entity == (ecs.Entity{}) {
		return
	}
	e.releaseZoneBounds()
	st.owed, st.in = zoneTime(st.in.zone), cameraZone{}
}

// releaseZoneBounds gives the rig the Bounds from outside of the zone back,
// unless the game has set its own meanwhile.
func (e *Engine) releaseZoneBounds() {
	st := &e.cam.zone
	if st.held && e.rig.Bounds == st.in.area {
		e.rig.Bounds = st.outside
	}
	st.held = false
}

// glideZone starts the move into or out of a zone. A snap or a glide that
// waits for the same tick (a room was entered, a border slides) takes the
// camera there instead.
func (e *Engine) glideZone() {
	st := &e.cam.zone
	if st.owed != 0 && !e.rig.Pending() {
		e.rig.Glide(time.Duration(st.owed * float32(time.Second)))
	}
	st.owed = 0
}
