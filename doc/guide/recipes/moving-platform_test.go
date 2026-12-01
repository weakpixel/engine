package recipes_test

import (
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/collision"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/physics"
	"github.com/weakpixel/engine/tween"
)

// Collision layers of the recipe.
var (
	Platforms = collision.Layer(5)
	Crates    = collision.Layer(6)
)

// SpawnMovingPlatform adds a platform that moves from start to end and back
// forever, taking seconds each way. It is a kinematic body: physics moves it
// by its Velocity, never pushes it, and carries what stands on it. Its
// Follow target is tweened, not its position: physics turns the target into
// a velocity at the start of every tick, so riders are carried along.
func SpawnMovingPlatform(e *game.Engine, start, end gfx.Vec2, seconds float32) ecs.Entity {
	platform := ecs.NewEntity5(e.World(), gfx.Transform{Pos: start, PrevPos: start},
		collision.Collider{Size: gfx.Vec2{X: 48, Y: 8}, Layer: Platforms},
		physics.Body{Kind: physics.Kinematic}, physics.Velocity{}, physics.Follow{})
	tween.To(e.Tweens(), platform, physics.FollowTarget, end, seconds).
		Ease(tween.InOutSine).Yoyo().Repeat(-1)
	return platform
}

func TestMovingPlatform(t *testing.T) {
	e, _ := newEngine(t, game.Config{TPS: 60}, nil, "")
	e.AddRunner(game.StageSimulate, physics.NewSystem(e.World(), physics.Config{Gravity: gfx.Vec2{Y: 900}}))
	platform := SpawnMovingPlatform(e, gfx.Vec2{X: 0, Y: 100}, gfx.Vec2{X: 200, Y: 100}, 2)
	// A crate dropped onto the platform.
	crate := ecs.NewEntity5(e.World(), gfx.Transform{Pos: gfx.Vec2{X: 16, Y: 80}, PrevPos: gfx.Vec2{X: 16, Y: 80}},
		collision.Collider{Size: gfx.Vec2{X: 8, Y: 8}, Layer: Crates, Mask: collision.LayersOf(Platforms)},
		physics.Body{GravityScale: 1}, physics.Velocity{}, physics.Touching{})
	pos := func(en ecs.Entity) gfx.Vec2 { return ecs.GetComp[gfx.Transform](e.World(), en).Pos }

	update(t, e, 30)
	if !ecs.GetComp[physics.Touching](e.World(), crate).OnGround {
		t.Fatalf("the crate at %v does not stand on the platform at %v", pos(crate), pos(platform))
	}
	offset := pos(crate).X - pos(platform).X
	update(t, e, 60)
	if pos(platform).X < 50 {
		t.Fatalf("platform at %v after a second, want well on its way to x 200", pos(platform))
	}
	if d := pos(crate).X - pos(platform).X - offset; d < -1 || d > 1 {
		t.Errorf("the crate slid %v along the platform, want it carried", d)
	}
}
