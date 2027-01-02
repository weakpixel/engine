package script

import (
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/camera"
)

// followZone calls ZoneLeave and ZoneEnter when the camera is in another zone
// than at the last Run. It asks the engine instead of reading the events,
// because a transition holds StageSimulate longer than an event lives, and a
// room is often entered inside a zone.
func (r *behaviorRunner) followZone(ctx *game.Context) {
	zone, target := ctx.Engine.CameraZone()
	old := r.zone
	if zone == old.Zone {
		return
	}
	r.zone = camera.ZoneEntered{Zone: zone, Target: target}
	if old.Zone != (ecs.Entity{}) {
		r.handleZone(ctx, old, func(s *behaviorScript) *goscript.Func { return s.zoneLeave })
	}
	if zone != (ecs.Entity{}) {
		r.handleZone(ctx, r.zone, func(s *behaviorScript) *goscript.Func { return s.zoneEnter })
	}
}

// handleZone calls a handler of z on the zone and on the target.
func (r *behaviorRunner) handleZone(ctx *game.Context, z camera.ZoneEntered, pick func(*behaviorScript) *goscript.Func) {
	r.handlePair(ctx, z.Zone, z.Target, pick)
	r.handlePair(ctx, z.Target, z.Zone, pick)
}
