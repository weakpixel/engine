package api

import (
	"fmt"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
)

// compOf returns e's component T, or an error naming the component (name)
// when e is not alive (nil, deleted, or spawned in this stage and not
// there yet) or lacks it. ecs.GetCompOrNil panics on a dead entity, which a
// script must get as an error.
func compOf[T any](ctx *game.Context, e ecs.Entity, name string) (*T, error) {
	if !ctx.World.IsAlive(e) {
		return nil, fmt.Errorf("entity %d:%d is not alive", e.ID, e.Generation)
	}
	c := ecs.GetCompOrNil[T](ctx.World, e)
	if c == nil {
		return nil, fmt.Errorf("entity %d:%d has no %s", e.ID, e.Generation, name)
	}
	return c, nil
}
