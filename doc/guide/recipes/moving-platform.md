# A moving platform

A platform that glides back and forth and carries whatever stands on it.

Uses: [physics](../engine/physics.md#kinematictarget-tweened-platforms) (`physics.KinematicTarget`), [tweens](../engine/tweens.md).

```go
// Collision categories of the recipe.
var (
	Platforms = collision.Category(5)
	Crates    = collision.Category(6)
)
```

```go
// SpawnMovingPlatform adds a platform that moves from start to end and back
// forever, taking seconds each way. It is a kinematic body: physics moves it
// by its Velocity, never pushes it, and carries what stands on it. Its
// Follow target is tweened, not its position: physics turns the target into
// a velocity at the start of every tick, so riders are carried along.
func SpawnMovingPlatform(e *game.Engine, start, end gfx.Vec2, seconds float32) ecs.Entity {
	platform := ecs.NewEntity5(e.World(), gfx.Transform{Pos: start},
		collision.Collider{Size: gfx.Vec2{X: 48, Y: 8}, Category: Platforms},
		physics.Body{Kind: physics.Kinematic}, physics.Velocity{}, physics.KinematicTarget{})
	tween.To(e.Tweens(), platform, physics.KinematicTargetPos, end, seconds).
		Ease(tween.InOutSine).Yoyo().Repeat(-1)
	return platform
}
```

```go
e.AddRunner(game.StageSimulate, "physics", game.Wrap(physics.NewSystem(e.World(), physics.Config{Gravity: gfx.Vec2{Y: 900}})))
platform := SpawnMovingPlatform(e, gfx.Vec2{X: 0, Y: 100}, gfx.Vec2{X: 200, Y: 100}, 2)
```

How it works:

- Tweens run after physics. Tweening the platform's `Pos` would teleport it, so riders would not move with it. Tweening `KinematicTarget.Target` instead lets physics move the platform by a velocity, and dynamic bodies standing on it move by the same velocity.
- A character moved with `MoveAndSlide` ([platformer-character.md](platformer-character.md)) is carried too, when its `Contacts` says it stands on the platform.
- `Yoyo().Repeat(-1)` runs back and forth forever; `InOutSine` slows down at both ends. Stop it with `tw.KillEntity(platform)` and zero its `Velocity`.
- Riders that should not get on from below need a one-way platform: `OneWay: collision.OneWayUp` on its collider.

Without code, the editor's Moving platform preset (or the Driven by tweens and Tween motion features) writes the same platform into a level or prefab file: a `TweenMotion` with an empty `Field` tweens the `KinematicTarget` ([tween motion](../engine/tweens.md#tween-motion)).

Tested in [moving-platform_test.go](moving-platform_test.go).
