# A hit reaction

A fighter that walks into spikes loses health, flashes red and shakes the camera.

Uses: [collision events](../engine/collision.md#events-and-contacts), [tweens](../engine/tweens.md), [camera shake](../engine/camera.md#shake).

```go
// Collision layers of the recipe.
var (
	Hazards  = collision.Layer(3)
	Fighters = collision.Layer(4)
)
```

```go
// Spikes hurt every fighter that touches them.
type Spikes struct{ Damage int }

// Health is what a fighter can lose.
type Health struct{ HP int }

// HitSystem reacts to a fighter walking into spikes: it loses health, its
// sprite flashes red and the camera shakes. Add it after the collision (or
// physics) system, so it reads this tick's events.
type HitSystem struct {
	e      *game.Engine
	enters *system.EventReader[collision.Enter]
}

func (s *HitSystem) Init(ctx *system.Context) {
	s.e = game.EngineOf(ctx)
	s.enters = system.NewEventReader[collision.Enter](ctx.World)
}

func (s *HitSystem) Run(ctx *system.Context) {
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
		tween.KillLens(s.e.Tweens(), ev.Self, tween.Tint)
		tween.To(s.e.Tweens(), ev.Self, tween.Tint, gfx.RGBA(255, 60, 60, 255), 0.05).Repeat(5).Yoyo()
		s.e.CameraRig().AddTrauma(0.4) // more for a bigger hit; trauma adds up to 1
	}
}
```

```go
e.AddRunner(game.StageSimulate, collision.NewSystem(e.World(), collision.Config{}), &HitSystem{})
```

How it works:

- The fighter's `Collider.Mask` includes `Hazards`, so the fighter detects spikes and gets the `collision.Enter` event with itself as `Self`. The spikes' mask is empty: they react to nothing.
- `Enter` fires once when the overlap starts. Standing in the spikes does not hit again. For damage every tick, read `collision.SpaceOf(w).Contacts(e)` instead.
- The tint tween goes from the sprite's tint to red and back. A zero `Tint` counts as white, so the sprite ends white.
- Trauma adds up and decays by itself. `CameraRig().Shake` sets its size, and `Shake.Off` turns it off for players who don't want it.

Tested in [hit-reaction_test.go](hit-reaction_test.go).
