package extract

import (
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/hierarchy"
)

// SpriteExtract queues a world-space item for every visible entity with a
// Transform and a Sprite. Hidden sprites and sprites that cannot
// reach into the camera bounds (plus Margin) are skipped; the latter count in
// render.Queue.Culled. The test uses the sprite's size, scale and pivot (see
// [render.SpriteStore.InView]), so a glow whose center is off screen still
// draws; without the *render.Stores resource it uses the position alone.
//
// A sprite with a [hierarchy.Parent] sorts by its root's Y, just in front of
// or behind it (see childSortY), so it stays glued to its root in a
// Y-sorted layer.
//
// An entity with [gfx.ScreenSpace] is queued in screen space instead: its
// Transform.Pos is in logical screen pixels, it is never culled (HUD
// elements are few) and it sorts by its own Y.
type SpriteExtract struct {
	// Margin grows the culling rectangle on every side, in world units.
	// The size of a sprite needs none; without a *render.Stores resource,
	// set it to about half of the largest sprite so that sprites at the
	// edge do not pop.
	Margin float32

	// The views split the entities by archetype, so ScreenSpace and Parent
	// cost nothing per entity: a filter is checked once per archetype.
	view     ecs.View2[gfx.Transform, gfx.Sprite]                   // without Parent, ScreenSpace
	children ecs.View3[gfx.Transform, gfx.Sprite, hierarchy.Parent] // without ScreenSpace
	screen   ecs.View3[gfx.Transform, gfx.Sprite, gfx.ScreenSpace]
	res      resources
}

// NewSpriteExtract returns the system for w.
func NewSpriteExtract(w *ecs.World) *SpriteExtract {
	return &SpriteExtract{
		view:     ecs.NewView2[gfx.Transform, gfx.Sprite](w, ecs.Without[hierarchy.Parent](), ecs.Without[gfx.ScreenSpace]()),
		children: ecs.NewView3[gfx.Transform, gfx.Sprite, hierarchy.Parent](w, ecs.Without[gfx.ScreenSpace]()),
		screen:   ecs.NewView3[gfx.Transform, gfx.Sprite, gfx.ScreenSpace](w, ecs.Without[gfx.ScreenHidden]()),
	}
}

// Init implements system.Initializer.
func (s *SpriteExtract) Init(ctx *system.Context) { s.res.init(ctx.World) }

// Run implements system.Runner.
func (s *SpriteExtract) Run(ctx *system.Context) {
	bounds := s.res.bounds(s.Margin)
	// The loops test the position before InView, which repeats the test: most
	// sprites are on screen, and Contains inlines while InView is a call.
	culled := 0
	for _, c := range s.view.Each() {
		t, sp := c.Unpack()
		if sp.Hidden {
			continue
		}
		if !bounds.Contains(t.Pos) && !s.res.sprites.InView(bounds, sp.ID, t.Pos, sp.Origin, scaleOrOne(t.Scale)) {
			culled++
			continue
		}
		pushSprite(s.res.queue, render.WorldSpace, t, sp, t.Pos.Y)
	}
	for _, c := range s.children.Each() {
		t, sp, p := c.Unpack()
		if sp.Hidden {
			continue
		}
		if !bounds.Contains(t.Pos) && !s.res.sprites.InView(bounds, sp.ID, t.Pos, sp.Origin, scaleOrOne(t.Scale)) {
			culled++
			continue
		}
		pushSprite(s.res.queue, render.WorldSpace, t, sp, childSortY(p))
	}
	s.res.queue.AddCulled(culled)
	for _, c := range s.screen.Each() {
		t, sp, _ := c.Unpack()
		if sp.Hidden {
			continue
		}
		pushSprite(s.res.queue, render.ScreenSpace, t, sp, t.Pos.Y)
	}
}

func pushSprite(q *render.Queue, space render.Space, t *gfx.Transform, sp *gfx.Sprite, sortY float32) {
	q.Push(render.Item{
		Kind: render.KindSprite, Space: space, Layer: sp.Layer, SortY: sortY,
		Sprite: sp.ID, Pos: t.Pos, PrevPos: t.Prev.Pos, HasPrev: t.Prev.Set,
		Rot: t.Rot, Scale: scaleOrOne(t.Scale), Origin: sp.Origin,
		FlipX: sp.FlipX, FlipY: sp.FlipY, Color: sp.Tint, Blend: render.Blend(sp.Blend),
		Shader: sp.Shader, Params: sp.Params, Aux: sp.Aux,
	})
}
