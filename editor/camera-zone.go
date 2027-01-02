package editor

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/camera"
	"github.com/weakpixel/engine/runtime/collision"
)

// This file draws and picks the camera zones. A zone is an area without a
// picture, so it has a gizmo of its own: its outline, its label and the icon
// in its middle select and move it, and the knobs on the outline resize it.
// It has no rotate and scale gizmos, because a zone ignores both.

// zoneColor is the outline of the camera zones, and of their icon and label.
var zoneColor = color.RGBA{R: 200, G: 120, B: 255, A: 255}

// zoneFill tints the selected zone.
var zoneFill = color.RGBA{R: 40, G: 24, B: 51, A: 51}

// zoneGrab is how far from a zone's outline a press still grabs it, in gizmo
// pixels.
const zoneGrab = 5

// zoneTarget returns the area of the camera zone en for the resize knobs.
func zoneTarget(w *ecs.World, en ecs.Entity, t *gfx.Transform) (resizeTarget, bool) {
	z := ecs.GetCompOrNil[camera.Zone](w, en)
	if z == nil {
		return resizeTarget{}, false
	}
	return resizeTarget{
		key:          CameraZoneKey,
		size:         &z.Size,
		box:          nineSliceBox{pos: t.Pos, size: z.Size, scale: gfx.Vec2{X: 1, Y: 1}},
		transformPos: func(pos gfx.Vec2) gfx.Vec2 { return pos },
	}, true
}

// zoneArea returns the area of the entity en when it is a camera zone and
// nothing else with a place in the view, which would have its own gizmos: no
// art, panel or collider. A zone without a size has none.
func (s *Session) zoneArea(en ecs.Entity) (gfx.Rect, bool) {
	w := s.e.World()
	z, t := ecs.GetCompOrNil[camera.Zone](w, en), ecs.GetCompOrNil[gfx.Transform](w, en)
	if z == nil || t == nil || z.Size.X <= 0 || z.Size.Y <= 0 || hasArt(w, en) || ecs.HasComp[collision.Collider](w, en) {
		return gfx.Rect{}, false
	}
	if _, panel := panelOf(w, s.e.Stores().Sprites(), en); panel {
		return gfx.Rect{}, false
	}
	return z.Rect(t.Pos), true
}

// selectedZone returns the entity and the area of the one selected object
// when it has the gizmo of a zone ([Session.zoneArea]).
func (s *Session) selectedZone() (ecs.Entity, gfx.Rect, bool) {
	if len(s.selection) != 1 {
		return ecs.Entity{}, gfx.Rect{}, false
	}
	o := s.objs[s.selection[0]]
	if o == nil || !s.e.World().IsAlive(o.entity) {
		return ecs.Entity{}, gfx.Rect{}, false
	}
	area, ok := s.zoneArea(o.entity)
	return o.entity, area, ok
}

// zoneSelected reports whether one zone is selected.
func (s *Session) zoneSelected() bool {
	_, _, ok := s.selectedZone()
	return ok
}

// gizmoPoint is where the gizmo and the marker icon of the entity en stand in
// the world: at its Transform.Pos pos, or in the middle of a camera zone,
// whose corner has a resize knob.
func (s *Session) gizmoPoint(en ecs.Entity, pos gfx.Vec2) gfx.Vec2 {
	if area, ok := s.zoneArea(en); ok {
		return area.Center()
	}
	return s.objectWorldPoint(en, pos)
}

// zoneHit reports whether the world position p is on the outline or the label
// of the zone id with its area. The inside of a zone is not part of it, so
// the objects there stay easy to pick.
func (s *Session) zoneHit(id string, area gfx.Rect, p gfx.Vec2) bool {
	at, r, grab := s.windowPoint(p), s.windowRect(area), zoneGrab*s.gizmoPx()
	if r.Grow(grab).Contains(at) && !r.Grow(-grab).Contains(at) {
		return true
	}
	label, text := s.zoneLabel(id, area)
	return text != "" && label.Contains(at)
}

// zoneLabel returns the plate of the label of the zone id, above its top left
// corner in window pixels, and its text, cut to the width of the zone. The
// one selected zone shows the whole text with its size. The text is "" when
// it has no space.
func (s *Session) zoneLabel(id string, area gfx.Rect) (gfx.Rect, string) {
	t := "Camera zone " + id
	if len(s.selection) == 1 && s.selection[0] == id {
		t += "  " + shortNumber(area.W()) + " × " + shortNumber(area.H())
	} else {
		px := s.gizmoPx()
		t = fitText(t, overlayFace(cameraLabelSize*px), s.windowRect(area).W()-2*roomLabelPad*px)
	}
	if t == "" {
		return gfx.Rect{}, ""
	}
	r := s.labelPlace(area, s.cameraLabelHeight())
	r.Max.X = r.Min.X + s.cameraLabelWidth(t)
	return r, t
}

// drawCameraZones outlines the camera zones the view shows, with their
// labels. The one selected zone has a tint, and in a room the screen its
// camera shows with the dead zone and the look-ahead.
func (s *Session) drawCameraZones(screen ebiten.FinalScreen) {
	w := s.e.World()
	for _, id := range s.order {
		o := s.objs[id]
		if !w.IsAlive(o.entity) || !s.shown(o) {
			continue
		}
		z, t := ecs.GetCompOrNil[camera.Zone](w, o.entity), ecs.GetCompOrNil[gfx.Transform](w, o.entity)
		if z == nil || t == nil {
			continue
		}
		area := z.Rect(t.Pos)
		r, width := s.windowRect(area), float32(2)
		if len(s.selection) == 1 && s.selection[0] == id {
			width = 3
			s.fillRect(screen, r.Min.X, r.Min.Y, r.W(), r.H(), zoneFill)
			if v, ok := s.zoneView(*z, area); ok {
				s.drawCameraView(screen, "Zone camera", v, true)
			}
		}
		s.strokeRim(screen, r, width, zoneColor)
		if plate, text := s.zoneLabel(id, area); text != "" {
			s.drawCameraLabel(screen, text, plate.Min, zoneColor)
		}
	}
}

// zoneView returns what one game screen shows in the middle of the zone z
// with its area; false outside of a room, and for a zone with a mistake,
// which the game ignores.
func (s *Session) zoneView(z camera.Zone, area gfx.Rect) (cameraView, bool) {
	view := s.gameScreen()
	if s.world == nil || s.world.room == "" || area.Empty() || view.X <= 0 || view.Y <= 0 || z.Validate() != nil {
		return cameraView{}, false
	}
	bounds, ok := s.worldBounds()
	if !ok {
		return cameraView{}, false
	}
	set := z.Over(s.roomCameraSettings(bounds), area)
	if !z.Free {
		bounds = area
	}
	middle := set
	middle.Mode = camera.FollowStatic // in the middle, whatever the mode
	frame := cameraFrame(bounds, view, middle, s.manualZoom())
	return cameraView{frame: frame, set: set, zoom: view.X / frame.W()}, true
}
