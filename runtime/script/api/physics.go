package api

import (
	"errors"
	"fmt"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/runtime/physics"
)

// physicsMoveAndSlide moves e by delta against the solids its collider
// detects, uses its Mover settings, writes Contacts if it has one, and
// returns how far it moved.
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

// physicsOf returns the game's physics system.
func physicsOf(ctx *game.Context) (*physics.System, error) {
	if s := physics.Of(ctx.World); s != nil {
		return s, nil
	}
	return nil, errors.New("the game has no physics (engine.Physics in game.gs, physics.NewSystem in Go)")
}

// physicsGravity returns the world gravity, in world units per second
// squared. It is what pulls a PhysicsBody with a GravityScale of 1.
//
// +script:export:ns=physics,name=Gravity
func physicsGravity(ctx *game.Context) (gfx.Vec2, error) {
	s, err := physicsOf(ctx)
	if err != nil {
		return gfx.Vec2{}, err
	}
	return s.Gravity(), nil
}

// physicsSetGravity sets the world gravity from the next physics step on,
// until it is set again; rooms and worlds do not change it.
//
// +script:export:ns=physics,name=SetGravity
func physicsSetGravity(ctx *game.Context, g gfx.Vec2) error {
	s, err := physicsOf(ctx)
	if err != nil {
		return err
	}
	s.SetGravity(g)
	return nil
}
