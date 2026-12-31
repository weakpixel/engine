package api

import (
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/collision"
)

// collisionCategory returns the category called name, as colliders and tile
// layers name it; combine several with |. A name nothing else uses is a new
// category.
//
// +script:export:ns=collision,name=Category
func collisionCategory(name string) (collision.Categories, error) { return collision.CategoryFor(name) }

// collisionRaycast casts a ray from from to to against the colliders and
// solid tiles of one of categories, as the last collision run placed
// them, and returns the first hit: the entity (nil for a tile), the point,
// the normal and true; or nil, two zero vectors and false.
//
// +script:export:ns=collision,name=Raycast
func collisionRaycast(ctx *game.Context, from, to gfx.Vec2, categories collision.Categories) (ecs.Entity, gfx.Vec2, gfx.Vec2, bool) {
	h, ok := collision.SpaceOf(ctx.World).Raycast(from, to, categories)
	if !ok {
		return ecs.Entity{}, gfx.Vec2{}, gfx.Vec2{}, false
	}
	return h.Entity, h.Point, h.Normal, true
}
