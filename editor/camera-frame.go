package editor

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/camera"
)

// This file shows the game's camera in the room view: the area one game
// screen shows, the static camera with the cross that moves it, and the
// camera zones.

// cameraFrameColor is the frame of the area one game screen shows in the
// open room, and of the camera zones.
var cameraFrameColor = color.RGBA{R: 90, G: 200, B: 255, A: 255}

// cameraCross is the half length, in gizmo pixels, of the cross at the
// center of a static camera's frame, and the reach that grabs it.
const cameraCross = 6

// RoomCamera reports that the static camera of the open room was dragged to
// the place At, in pixels from the room's top-left corner: the shell writes
// the anchor of the room's camera block (worldedit.SetRoomCameraAnchor). The
// session takes it as applied.
type RoomCamera struct {
	Room string
	At   gfx.Vec2
}

func (RoomCamera) event() {}

// SetRoomCameraDrag lets the user drag the cross of a static camera in the
// room view (on), which emits [RoomCamera]. It is off at first, for hosts
// that do not know the event.
func (s *Session) SetRoomCameraDrag(on bool) { s.roomCameraDrag = on }

// cameraFrame returns the world rectangle one game screen shows in room
// with the camera settings set: centered on the room, or on the anchor of a
// static camera as far as the view stays inside the room, the screen of view
// logical pixels divided by the zoom of the settings' policy. Without a
// policy (or a fit mode that cannot apply) the zoom is manualZoom, 1 when
// that is not positive. The frame shows where a static camera sits and how
// much a fitting or fixed zoom shows; a following camera moves it.
func cameraFrame(room gfx.Rect, view gfx.Vec2, set camera.Settings, manualZoom float32) gfx.Rect {
	z := set.Zoom.For(room, view)
	if z <= 0 {
		z = manualZoom
	}
	if z <= 0 {
		z = 1
	}
	half := view.Mul(0.5 / z)
	c := room.Center()
	if set.Mode == camera.FollowStatic && set.Anchored {
		c = room.ClampCenter(set.Anchor, half)
	}
	return gfx.Rect{Min: c.Sub(half), Max: c.Add(half)}
}

// roomCameraSettings returns the camera settings of the open room, whose
// rectangle is room. While the static camera is dragged, its anchor is where
// the drag has it.
func (s *Session) roomCameraSettings(room gfx.Rect) camera.Settings {
	set := game.CameraSettings(s.e.CameraBase(), s.world.camera)
	if a := s.world.camera.Anchor; a != nil {
		set.Anchor, set.Anchored = game.CameraAnchor(room, *a), true
	}
	if s.mouse.mode == dragCamera {
		set.Anchor, set.Anchored = s.mouse.cameraAt, true
	}
	return set
}

// manualZoom is the zoom the game sets itself, as far as the editor knows.
func (s *Session) manualZoom() float32 {
	if s.editCamSet && s.gameCamera.Zoom > 0 {
		return s.gameCamera.Zoom
	}
	return 1
}

// roomCameraFrame returns the world rectangle one game screen shows in the
// open room, at the zoom its camera settings ask for; false while the screen
// size is unknown.
func (s *Session) roomCameraFrame() (gfx.Rect, bool) {
	room, ok := s.worldBounds()
	view := s.gameScreen()
	if !ok || view.X <= 0 || view.Y <= 0 {
		return gfx.Rect{}, false
	}
	return cameraFrame(room, view, s.roomCameraSettings(room), s.manualZoom()), true
}

// staticCamera returns where the static camera of the open room stands, and
// false for a room with another camera.
func (s *Session) staticCamera() (gfx.Vec2, bool) {
	if s.play || s.world == nil || s.world.room == "" {
		return gfx.Vec2{}, false
	}
	frame, ok := s.roomCameraFrame()
	if !ok {
		return gfx.Vec2{}, false
	}
	room, _ := s.worldBounds()
	return frame.Center(), s.roomCameraSettings(room).Mode == camera.FollowStatic
}

// drawCameraFrame outlines what one game screen shows in the open room, at
// the zoom its camera settings ask for, and marks the center of a static
// camera with a cross. It draws nothing while the screen size is unknown.
func (s *Session) drawCameraFrame(screen ebiten.FinalScreen) {
	frame, ok := s.roomCameraFrame()
	if !ok {
		return
	}
	s.strokeRect(screen, s.windowRect(frame), cameraFrameColor)
	if at, static := s.staticCamera(); static {
		c, arm := s.windowPoint(at), cameraCross*s.gizmoPx()
		s.fillRect(screen, c.X-arm, c.Y, 2*arm, 1, cameraFrameColor)
		s.fillRect(screen, c.X, c.Y-arm, 1, 2*arm, cameraFrameColor)
	}
}

// pressCamera starts a drag of the static camera when the press at the
// logical position cur (world position world) is on its cross, and reports
// whether it did.
func (s *Session) pressCamera(cur, world gfx.Vec2) bool {
	if !s.roomCameraDrag {
		return false
	}
	at, ok := s.staticCamera()
	if !ok {
		return false
	}
	d, reach := s.e.LogicalToWindow(cur).Sub(s.windowPoint(at)), cameraCross*s.gizmoPx()
	if max(abs32(d.X), abs32(d.Y)) > reach {
		return false
	}
	ms := &s.mouse
	ms.mode, ms.grab, ms.moved = dragCamera, world, false
	ms.cameraStart, ms.cameraAt = at, at
	return true
}

// dragCameraTo moves the static camera with the cursor at the world position
// world: on the snap grid, and only as far as its view stays inside the room,
// which is where the game would show it.
func (s *Session) dragCameraTo(world gfx.Vec2) {
	ms := &s.mouse
	if world == ms.grab && !ms.moved {
		return
	}
	at := ms.cameraStart.Add(world.Sub(ms.grab))
	if g, snap := s.snapGrid(); snap {
		at = g.Snap(at, bothAxes)
	}
	ms.cameraAt = at
	if frame, ok := s.roomCameraFrame(); ok {
		at = frame.Center()
	}
	ms.cameraAt = gfx.Vec2{X: thousandths(at.X), Y: thousandths(at.Y)}
	ms.moved = ms.moved || ms.cameraAt != ms.cameraStart
}

// emitRoomCamera reports the static camera at the world position at.
func (s *Session) emitRoomCamera(at gfx.Vec2) {
	room, ok := s.worldBounds()
	if !ok {
		return
	}
	at = at.Sub(room.Min)
	s.world.camera.Anchor = &worldfile.Vec{X: float64(at.X), Y: float64(at.Y)}
	s.emit(RoomCamera{Room: s.world.room, At: at})
}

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

// drawCameraZones outlines the camera zones the view shows, and for the one
// selected zone what one game screen shows at its zoom.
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
		s.strokeRect(screen, s.windowRect(area), cameraFrameColor)
		if len(s.selection) == 1 && s.selection[0] == id {
			if frame, ok := s.zoneFrame(*z, area); ok {
				s.strokeRect(screen, s.windowRect(frame), zoneFrameColor)
			}
		}
	}
}

// zoneFrameColor is the frame of what one game screen shows in the selected
// zone, fainter than the zone itself.
var zoneFrameColor = color.RGBA{R: 90, G: 200, B: 255, A: 120}

// zoneFrame returns the world rectangle one game screen shows in the middle
// of the zone z with its area; false outside of a room.
func (s *Session) zoneFrame(z camera.Zone, area gfx.Rect) (gfx.Rect, bool) {
	view := s.gameScreen()
	if s.world == nil || s.world.room == "" || area.Empty() || view.X <= 0 || view.Y <= 0 {
		return gfx.Rect{}, false
	}
	bounds, ok := s.worldBounds()
	if !ok {
		return gfx.Rect{}, false
	}
	set := z.Over(s.roomCameraSettings(bounds), area)
	set.Mode = camera.FollowStatic // in the middle, whatever the mode
	if !z.Free {
		bounds = area
	}
	return cameraFrame(bounds, view, set, s.manualZoom()), true
}
