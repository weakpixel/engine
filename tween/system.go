package tween

import (
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
)

// System advances a [Tweens] by the tick's ctx.Time.Delta, the scaled tick
// of the game clock, and the [Builder.Unscaled] tweens by gfx.Time.Unscaled
// (the context's delta in a World without the gfx.Time resource). The
// game.Engine runs it first in its camera stage: tweens started by game
// systems run in the same tick, the follow camera sees the tweened
// position, and the stage is paused with the rest of the game while a Tool
// pauses it.
type System struct {
	tw *Tweens
}

// NewSystem returns the system that advances tw.
func NewSystem(tw *Tweens) *System {
	if tw == nil {
		panic("tween: nil Tweens")
	}
	return &System{tw: tw}
}

// Run implements system.Runner.
func (s *System) Run(ctx *system.Context) {
	dt := ctx.Time.Delta
	unscaled := dt
	if t := ecs.GetResourceOrNil[gfx.Time](ctx.World); t != nil && t.Unscaled > 0 {
		unscaled = t.Unscaled
	}
	s.tw.Update(float32(dt.Seconds()), float32(unscaled.Seconds()))
}
