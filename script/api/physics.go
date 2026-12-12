package api

import (
	"fmt"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/collision"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/physics"
)

// physicsMoveAndSlide moves e by delta against the solids its collider
// detects, with the options of its physics.Mover (physics.MoveAndSlideMover),
// writes its Contacts if it has one, and returns how far it moved.
//
// +script:export:ns=physics,name=MoveAndSlide
func physicsMoveAndSlide(ctx *game.Context, e ecs.Entity, delta gfx.Vec2) (gfx.Vec2, error) {
	if _, err := compOf[gfx.Transform](ctx, e, "Transform"); err != nil {
		return gfx.Vec2{}, err
	}
	c, err := compOf[collision.Collider](ctx, e, "Collider")
	if err != nil {
		return gfx.Vec2{}, err
	}
	if c.Shape >= collision.ShapeCustom {
		return gfx.Vec2{}, fmt.Errorf("entity %d:%d: MoveAndSlide needs a rect, anim-body or circle collider", e.ID, e.Generation)
	}
	return physics.MoveAndSlideMover(ctx.World, e, delta).Moved, nil
}
