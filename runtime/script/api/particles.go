package api

import (
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
)

// particlesPlay spawns a one-shot emitter of effect at pos and returns
// it: an entity with a Transform and a ParticleEmitter with DespawnOnDone,
// owned by the calling system's scene like world.Spawn. It exists at the
// end of the stage and deletes itself once its particles are done.
//
// +script:export:ns=particles,name=Play
func particlesPlay(ctx *game.Context, effect gfx.EffectHandle, pos gfx.Vec2) ecs.Entity {
	return ctx.Spawn(gfx.Transform{Pos: pos, Scale: gfx.Vec2{X: 1, Y: 1}}, gfx.ParticleEmitter{Effect: effect, DespawnOnDone: true})
}

// emitterOf returns e's ParticleEmitter, or an error naming the call.
func emitterOf(ctx *game.Context, e ecs.Entity) (*gfx.ParticleEmitter, error) {
	return compOf[gfx.ParticleEmitter](ctx, e, "ParticleEmitter")
}

// particlesRestart starts e's effect over: Time and Done are zeroed and
// Stop cleared.
//
// +script:export:ns=particles,name=Restart
func particlesRestart(ctx *game.Context, e ecs.Entity) error {
	c, err := emitterOf(ctx, e)
	if err != nil {
		return err
	}
	c.Time, c.Done, c.Stop = 0, false, false
	return nil
}

// particlesStop stops e's emitter from spawning; live particles finish
// their life.
//
// +script:export:ns=particles,name=Stop
func particlesStop(ctx *game.Context, e ecs.Entity) error {
	c, err := emitterOf(ctx, e)
	if err != nil {
		return err
	}
	c.Stop = true
	return nil
}
