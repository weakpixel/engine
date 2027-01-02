package api

import (
	"cmp"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/render/extract"
	"github.com/weakpixel/engine/runtime/camera"
	"github.com/weakpixel/engine/xmath"
)

// cameraAddTrauma adds t to the camera shake (0..1).
//
// +script:export:ns=camera,name=AddTrauma
func cameraAddTrauma(ctx *game.Context, t float32) { ctx.Engine.CameraRig().AddTrauma(t) }

// cameraSnap makes the camera jump to its goal on the next tick instead of
// moving there.
//
// +script:export:ns=camera,name=Snap
func cameraSnap(ctx *game.Context) { ctx.Engine.CameraRig().Snap() }

// cameraSetBounds keeps the view inside b; the zero rectangle is
// unbounded.
//
// +script:export:ns=camera,name=SetBounds
func cameraSetBounds(ctx *game.Context, b xmath.Rect) { ctx.Engine.CameraRig().Bounds = b }

// cameraPos returns the world position at the center of the view.
//
// +script:export:ns=camera,name=Pos
func cameraPos(ctx *game.Context) xmath.Vec2 { return ctx.Engine.Camera().Pos }

// cameraZoom returns the zoom, world units to pixels.
//
// +script:export:ns=camera,name=Zoom
func cameraZoom(ctx *game.Context) float32 {
	if z := ctx.Engine.Camera().Zoom; z != 0 {
		return z
	}
	return 1
}

// cameraSetZoom sets the zoom; 0 means 1.
//
// +script:export:ns=camera,name=SetZoom
func cameraSetZoom(ctx *game.Context, z float32) { ctx.Engine.Camera().Zoom = z }

// cameraViewSize returns the width and height of the world the camera shows,
// in world units: it follows the zoom and the size of the game's screen. A
// rotation does not count.
//
// +script:export:ns=camera,name=ViewSize
func cameraViewSize(ctx *game.Context) xmath.Vec2 {
	cam := ctx.Engine.Camera()
	view := cam.ViewportRect(ecs.GetResource[extract.Screen](ctx.World).Size)
	zoom := cmp.Or(cam.Zoom, 1)
	return xmath.Vec2{X: float32(view.Dx()) / zoom, Y: float32(view.Dy()) / zoom}
}

// cameraView returns the rectangle of the world the camera shows: ViewSize
// around Pos.
//
// +script:export:ns=camera,name=View
func cameraView(ctx *game.Context) xmath.Rect {
	return xmath.RectCentered(ctx.Engine.Camera().Pos, cameraViewSize(ctx))
}

// cameraZone returns the camera zone the camera is in, an entity with a
// CameraZone, or nil. It is the zone of the camera's last move, so during
// Simulate the one of the tick before.
//
// +script:export:ns=camera,name=Zone
func cameraZone(ctx *game.Context) ecs.Entity {
	zone, _ := ctx.Engine.CameraZone()
	return zone
}

// cameraResetFollow takes back everything SetFollow set.
//
// +script:export:ns=camera,name=ResetFollow
func cameraResetFollow(ctx *game.Context) { ctx.Engine.ResetCameraFollow() }

// cameraFollow makes the camera follow e: at the end of the stage, e gets
// a camera.Target and every other entity loses its one. A dead e only
// removes the others'.
//
// +script:export:ns=camera,name=Follow
func cameraFollow(ctx *game.Context, e ecs.Entity) {
	ctx.Commands.Do(func(w *ecs.World) {
		id := ecs.RegisterComp[camera.Target]()
		var others []ecs.Entity
		for other := range w.Query(id).Each() {
			if other != e {
				others = append(others, other)
			}
		}
		for _, other := range others {
			w.RemoveComp(other, id)
		}
		if w.IsAlive(e) && !w.HasComp(e, id) {
			w.SetComp(e, camera.Target{})
		}
	})
}
