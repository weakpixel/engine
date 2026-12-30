package extract

import (
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/hierarchy"
)

// NineSliceExtract queues a world-space item for every visible entity with a
// Transform and a NineSlice. Hidden panels are skipped. A panel is culled
// when it is outside the camera bounds (plus Margin) by more than its own
// size: the test is conservative, so a panel whose pivot is off-screen but
// whose body is visible is kept, whatever its Origin and rotation. A zero
// Size counts as the image's own size, which needs the *render.Stores
// resource. Culled panels count in render.Queue.Culled. A panel with a
// [hierarchy.Parent] sorts by its root's Y, and a panel with
// [gfx.ScreenSpace] is queued in screen space, as for [SpriteExtract].
type NineSliceExtract struct {
	// Margin grows the culling rectangle on every side, in world units.
	Margin float32

	view     ecs.View2[gfx.Transform, gfx.NineSlice]                   // without Parent, ScreenSpace
	children ecs.View3[gfx.Transform, gfx.NineSlice, hierarchy.Parent] // without ScreenSpace
	screen   ecs.View3[gfx.Transform, gfx.NineSlice, gfx.ScreenSpace]
	res      resources
}

// NewNineSliceExtract returns the system for w.
func NewNineSliceExtract(w *ecs.World) *NineSliceExtract {
	return &NineSliceExtract{
		view:     ecs.NewView2[gfx.Transform, gfx.NineSlice](w, ecs.Without[hierarchy.Parent](), ecs.Without[gfx.ScreenSpace]()),
		children: ecs.NewView3[gfx.Transform, gfx.NineSlice, hierarchy.Parent](w, ecs.Without[gfx.ScreenSpace]()),
		screen:   ecs.NewView3[gfx.Transform, gfx.NineSlice, gfx.ScreenSpace](w, ecs.Without[gfx.ScreenHidden]()),
	}
}

// Init implements system.Initializer.
func (s *NineSliceExtract) Init(ctx *system.Context) { s.res.init(ctx.World) }

// Run implements system.Runner.
func (s *NineSliceExtract) Run(ctx *system.Context) {
	bounds := s.res.bounds(s.Margin)
	culled := 0
	for _, c := range s.view.Each() {
		t, ns := c.Unpack()
		if ns.Hidden {
			continue
		}
		if !bounds.Grow(s.reach(t, ns)).Contains(t.Pos) {
			culled++
			continue
		}
		pushNineSlice(s.res.queue, render.WorldSpace, t, ns, t.Pos.Y)
	}
	for _, c := range s.children.Each() {
		t, ns, p := c.Unpack()
		if ns.Hidden {
			continue
		}
		if !bounds.Grow(s.reach(t, ns)).Contains(t.Pos) {
			culled++
			continue
		}
		pushNineSlice(s.res.queue, render.WorldSpace, t, ns, childSortY(p))
	}
	s.res.queue.AddCulled(culled)
	for _, c := range s.screen.Each() {
		t, ns, _ := c.Unpack()
		if ns.Hidden {
			continue
		}
		pushNineSlice(s.res.queue, render.ScreenSpace, t, ns, t.Pos.Y)
	}
}

// reach is the largest distance from the panel's pivot to any of its
// corners, in world units: the panel's scaled diagonal. Any origin and
// rotation keep the panel within this distance of Transform.Pos.
func (s *NineSliceExtract) reach(t *gfx.Transform, ns *gfx.NineSlice) float32 {
	return diagonal(s.res.panelSize(ns), scaleOrOne(t.Scale))
}

func pushNineSlice(q *render.Queue, space render.Space, t *gfx.Transform, ns *gfx.NineSlice, sortY float32) {
	q.Push(render.Item{
		Kind: render.KindNineSlice, Space: space, Layer: ns.Layer, SortY: sortY,
		Sprite: ns.ID, Pos: t.Pos, PrevPos: t.Prev.Pos, HasPrev: t.Prev.Set,
		Rot: t.Rot, Scale: scaleOrOne(t.Scale), Origin: ns.Origin,
		Size: ns.Size, Insets: ns.Insets, Tile: ns.Tile,
		Color: ns.Tint, Blend: render.Blend(ns.Blend),
		Shader: ns.Shader, Params: ns.Params,
	})
}
