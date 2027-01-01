# A hit reaction

A fighter that walks into spikes freezes the game for three ticks, loses health, flashes red and shakes the camera.

Uses: [collision events](../engine/collision.md#events-and-contacts), [freeze](../engine/engine.md#time), [tweens](../engine/tweens.md), [camera shake](../engine/camera.md#shake).

```go
// Collision categories of the recipe.
var (
	Hazards  = collision.Category(3)
	Fighters = collision.Category(4)
)
```

```go
// Spikes hurt every fighter that touches them.
type Spikes struct{ Damage int }

// Health is what a fighter can lose.
type Health struct{ HP int }

// HitSystem reacts to a fighter walking into spikes: the game stops for
// three ticks (hit-stop), the fighter loses health, its sprite flashes red
// and the camera shakes. Add it after the collision (or physics) system, so
// it reads this tick's events.
type HitSystem struct {
	enters *system.EventReader[collision.Enter]
}

func (s *HitSystem) Init(ctx *game.Context) {
	s.enters = system.NewEventReader[collision.Enter](ctx.World)
}

func (s *HitSystem) Run(ctx *game.Context) {
	w := ctx.World
	for ev := range s.enters.Read() {
		if !w.IsAlive(ev.Other) {
			continue // a tile grid, or deleted this tick
		}
		spikes, hp := ecs.GetCompOrNil[Spikes](w, ev.Other), ecs.GetCompOrNil[Health](w, ev.Self)
		if spikes == nil || hp == nil {
			continue
		}
		hp.HP -= spikes.Damage
		// Red and back three times: with Yoyo, an odd Repeat ends on the
		// start color. Killing a running flash first keeps the start white.
		tween.KillLens(ctx.Engine.Tweens(), ev.Self, tween.Tint)
		tween.To(ctx.Engine.Tweens(), ev.Self, tween.Tint, gfx.RGBA(255, 60, 60, 255), 0.05).Repeat(5).Yoyo()
		ctx.Engine.CameraRig().AddTrauma(0.4)    // more for a bigger hit; trauma adds up to 1
		ctx.Engine.Freeze(50 * time.Millisecond) // three ticks
	}
}
```

```go
e.AddRunner(game.StageSimulate, "collision", game.Wrap(collision.NewSystem(e.World(), collision.Config{})))
e.AddRunner(game.StageSimulate, "hit", &HitSystem{})
```

How it works:

- The fighter's `Collider.ReactsTo` includes `Hazards`, so the fighter detects spikes and gets the `collision.Enter` event with itself as `Self`. The spikes' `ReactsTo` is empty: they react to nothing.
- `Enter` fires once when the overlap starts. Standing in the spikes does not hit again. For damage every tick, read `collision.SpaceOf(w).Contacts(e)` instead.
- The tint tween goes from the sprite's tint to red and back. A zero `Tint` counts as white, so the sprite ends white.
- `Freeze` is the hit-stop: from the next tick, movement, physics, animations, tweens and the camera stand still, while game systems keep running with a zero delta. After three ticks time goes on by itself, also when the fighter is gone by then. The flash and the shake start when time runs again. A script calls `time.Freeze(0.05)`.
- Trauma adds up and decays by itself. `CameraRig().Shake` sets its size, and `Shake.Off` turns it off for players who don't want it.

Tested in [hit-reaction_test.go](hit-reaction_test.go).
