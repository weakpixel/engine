package editor

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/camera"
)

// cameraFrameColor is the frame of the area one game screen shows in the
// open room.
var cameraFrameColor = color.RGBA{R: 90, G: 200, B: 255, A: 255}

// cameraCross is the half length, in gizmo pixels, of the cross at the
// center of a static camera's frame.
const cameraCross = 6

// cameraFrame returns the world rectangle one game screen shows in room
// with the camera settings set: centered on the room, the screen of view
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
	return gfx.Rect{Min: c.Sub(half), Max: c.Add(half)}
}

// drawCameraFrame outlines what one game screen shows in the open room, at
// the zoom its camera settings ask for, and marks the center of a static
// camera with a cross. It draws nothing while the screen size is unknown.
func (s *Session) drawCameraFrame(screen ebiten.FinalScreen, room gfx.Rect) {
	size := s.screenSize()
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	set := game.CameraSettings(s.e.CameraBase(), s.world.camera)
	manual := float32(1)
	if s.editCamSet && s.gameCamera.Zoom > 0 {
		manual = s.gameCamera.Zoom
	}
	frame := cameraFrame(room, gfx.Vec2{X: float32(size.X), Y: float32(size.Y)}, set, manual)
	wr := s.windowRect(frame)
	s.strokeRect(screen, wr, cameraFrameColor)
	if set.Mode == camera.FollowStatic {
		c, arm := (wr.Min.Add(wr.Max)).Mul(0.5), cameraCross*s.gizmoPx()
		s.fillRect(screen, c.X-arm, c.Y, 2*arm, 1, cameraFrameColor)
		s.fillRect(screen, c.X, c.Y-arm, 1, 2*arm, cameraFrameColor)
	}
}
