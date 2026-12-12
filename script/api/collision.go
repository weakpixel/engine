package api

import (
	"fmt"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/collision"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
)

// collisionLayer returns the mask of the layer named name with
// collision.NameLayers; combine masks with |. A layer without a name is
// 1 << n.
//
// +script:export:ns=collision,name=Layer
func collisionLayer(name string) (collision.Layers, error) {
	l, ok := collision.LayerNamed(name)
	if !ok {
		return 0, fmt.Errorf("no layer named %q (collision.NameLayers)", name)
	}
	return l, nil
}

// collisionRaycast casts a ray from from to to against the colliders and
// solid tiles on the layers of mask, as the last collision run placed
// them, and returns the first hit: the entity (nil for a tile), the point,
// the normal and true; or nil, two zero vectors and false.
//
// +script:export:ns=collision,name=Raycast
func collisionRaycast(ctx *game.Context, from, to gfx.Vec2, mask collision.Layers) (ecs.Entity, gfx.Vec2, gfx.Vec2, bool) {
	h, ok := collision.SpaceOf(ctx.World).Raycast(from, to, mask)
	if !ok {
		return ecs.Entity{}, gfx.Vec2{}, gfx.Vec2{}, false
	}
	return h.Entity, h.Point, h.Normal, true
}
