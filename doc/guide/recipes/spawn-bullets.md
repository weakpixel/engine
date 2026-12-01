# Spawn bullets

A gun fires a bullet every 250 ms while Space is held; each bullet flies right for one second and disappears.

Uses: `ecs` views and `system.Commands`, [input actions](../engine/input.md), [components](../engine/components.md).

Two plain components, no Game Object needed:

```go
// Gun fires a bullet from its entity's position every Cooldown while Fire
// is held.
type Gun struct {
	Cooldown time.Duration
	wait     time.Duration // until the next shot
}

// Bullet flies at Vel (world units per second) until its Life runs out.
type Bullet struct {
	Vel  gfx.Vec2
	Life time.Duration
}
```

The gun system spawns, the bullet system moves and deletes:

```go
// GunSystem fires the guns. It is a system.Runner: views are made once, in Init.
type GunSystem struct {
	e    *game.Engine
	guns ecs.View2[gfx.Transform, Gun]
}

func (s *GunSystem) Init(ctx *system.Context) {
	s.e = game.EngineOf(ctx)
	s.guns = ecs.NewView2[gfx.Transform, Gun](ctx.World)
}

func (s *GunSystem) Run(ctx *system.Context) {
	firing := s.e.Input().Player(0).State().Down(Fire)
	for _, g := range s.guns.Each() {
		gun := g.Comp2
		gun.wait = max(gun.wait-ctx.Time.Delta, 0)
		if !firing || gun.wait > 0 {
			continue
		}
		gun.wait = gun.Cooldown
		pos := g.Comp1.Pos
		// Spawning inside Each would change the view it walks: queue it.
		// PrevPos = Pos, so the new bullet does not slide in from the origin.
		ctx.Commands.Spawn(gfx.Transform{Pos: pos, PrevPos: pos}, gfx.Sprite{Layer: 2},
			Bullet{Vel: gfx.Vec2{X: 240}, Life: time.Second})
	}
}

// BulletSystem moves the bullets and deletes the spent ones.
type BulletSystem struct {
	bullets ecs.View2[gfx.Transform, Bullet]
}

func (s *BulletSystem) Init(ctx *system.Context) {
	s.bullets = ecs.NewView2[gfx.Transform, Bullet](ctx.World)
}

func (s *BulletSystem) Run(ctx *system.Context) {
	dt := float32(ctx.Time.Delta.Seconds())
	for e, b := range s.bullets.Each() {
		b.Comp1.Pos = b.Comp1.Pos.Add(b.Comp2.Vel.Mul(dt))
		b.Comp2.Life -= ctx.Time.Delta
		if b.Comp2.Life <= 0 {
			ctx.Commands.Despawn(e)
		}
	}
}
```

```go
e.AddRunner(game.StageSimulate, &GunSystem{}, &BulletSystem{})
ecs.NewEntity2(e.World(), gfx.Transform{Pos: gfx.Vec2{X: 10, Y: 20}}, Gun{Cooldown: 250 * time.Millisecond})
```

How it works:

- `ctx.Commands` queues the spawns and deletes; the schedule applies them after the stage. Changing the world inside `Each` would change the view it walks.
- A new bullet starts with `PrevPos = Pos`; without it, the renderer blends from the origin for one frame ([interpolation](../engine/rendering.md#interpolation)).
- The bullet's `gfx.Sprite` has no image, so it draws the placeholder. Give it a sprite key with `render.LoadSprite` once, in `Init`.
- For many bullets that hit things, add a `collision.Collider` and read `collision.Enter` events, as in [hit-reaction.md](hit-reaction.md).

Tested in [spawn-bullets_test.go](spawn-bullets_test.go).
