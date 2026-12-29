package editor

import (
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/render/extract"
)

// stagePreviewExtract turns screen-space draw items into centered world-space
// preview items. A prefab stage previews content, so its camera may frame and
// zoom the content just like world content; the authored Transform remains in
// logical screen pixels in the document.
type stagePreviewExtract struct{}

func (stagePreviewExtract) Run(ctx *system.Context) {
	q := ecs.GetResource[render.Queue](ctx.World)
	size := ecs.GetResource[extract.Screen](ctx.World).Size
	center := gfx.Vec2{X: float32(size.X) / 2, Y: float32(size.Y) / 2}
	for i := range q.Len() {
		item := q.At(i)
		if item.Space != render.ScreenSpace {
			continue
		}
		item.Space = render.WorldSpace
		item.Pos = item.Pos.Sub(center)
		if item.HasPrev {
			item.PrevPos = item.PrevPos.Sub(center)
		}
	}
}
