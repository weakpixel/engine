package api

import (
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/camera"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/xmath"
)

// cameraAddTrauma adds t to the camera shake (0..1); see
// camera.Rig.AddTrauma.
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
