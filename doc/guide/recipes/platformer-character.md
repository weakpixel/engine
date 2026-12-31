# A platformer character

A character that runs with A and D, jumps with Space, falls with gravity and lands on solid ground.

Uses: `physics.MoveAndSlide` ([physics.md](../engine/physics.md#moveandslide)), [collision](../engine/collision.md) layers, [input buffering](../engine/input.md#reading-state).

```go
// The character's actions.
var (
	platformerActions = &input.Actions{}
	Move              = platformerActions.Vec2("move", "Walk.")
	Jump              = platformerActions.Button("jump", "Jump.")
)
```

```json
{"version": 1, "mappings": {"gameplay": {"bindings": {
  "move": [{"composite": "dpad", "up": "key:W", "down": "key:S", "left": "key:A", "right": "key:D"}],
  "jump": [{"control": "key:Space"}]}}}}
```

```go
// Collision categories: what the hero stands on, and the hero.
var (
	Solid = collision.Category(1)
	Hero  = collision.Category(2)
)
```

```go
// Platformer is a character the player runs and jumps with.
type Platformer struct {
	Speed     float32 // world units per second
	JumpSpeed float32 // upward speed at the start of a jump
	Gravity   float32 // world units per second squared
}

// PlatformerSystem moves the platformers with physics.MoveAndSlide: the game
// owns their movement, and the collision Space stops them at solids.
type PlatformerSystem struct {
	heroes ecs.View3[Platformer, physics.Velocity, physics.Contacts]
}

func (s *PlatformerSystem) Init(ctx *game.Context) {
	s.heroes = ecs.NewView3[Platformer, physics.Velocity, physics.Contacts](ctx.World)
}

func (s *PlatformerSystem) Run(ctx *game.Context) {
	p := ctx.Engine.Input().Player(0)
	x, _ := p.State().Vec2(Move)
	dt := ctx.Time.Dt
	for hero, c := range s.heroes.Each() {
		pl, v := c.Comp1, c.Comp2
		v.Vel.X = x * pl.Speed
		v.Vel.Y += pl.Gravity * dt
		// A press up to 6 ticks before landing still jumps (input buffering).
		if c.Comp3.OnGround && p.State().PressedWithin(Jump, 6) {
			v.Vel.Y = -pl.JumpSpeed
			p.ConsumePress(Jump)
		}
		res := physics.MoveAndSlide(ctx.World, hero, v.Vel.Mul(dt), physics.MoveOptions{})
		if res.HitY {
			v.Vel.Y = 0 // landed or bumped the ceiling; Touching is written too
		}
	}
}

// SpawnPlatformer adds the systems, a floor and the hero standing above it.
func SpawnPlatformer(e *game.Engine) ecs.Entity {
	e.AddRunner(game.StageSimulate, "platformer", &PlatformerSystem{})
	e.AddRunner(game.StageSimulate, "collision", game.Wrap(collision.NewSystem(e.World(), collision.Config{})))
	ecs.NewEntity2(e.World(), gfx.Transform{Pos: gfx.Vec2{X: 0, Y: 100}},
		collision.Collider{Size: gfx.Vec2{X: 320, Y: 16}, Category: Solid, Static: true})
	start := gfx.Vec2{X: 40, Y: 60}
	return ecs.NewEntity5(e.World(), gfx.Transform{Pos: start},
		// The feet are at Pos: the box is 8 by 16 above it.
		collision.Collider{Size: gfx.Vec2{X: 8, Y: 16}, Offset: gfx.Vec2{X: -4, Y: -16},
			Category: Hero, ReactsTo: collision.CategoriesOf(Solid)},
		Platformer{Speed: 90, JumpSpeed: 260, Gravity: 900},
		physics.Velocity{}, physics.Contacts{})
}
```

How it works:

- The game owns the movement: the system sets the velocity and `MoveAndSlide` moves the character along X, then Y, stopping flush at the first solid. Walking into a wall slides along it.
- `MoveAndSlide` writes `Contacts`, so `OnGround` is ready for the next tick's jump check. Zero the fall speed on a hit, or gravity builds it up while standing.
- `PressedWithin(Jump, 6)` accepts a press made up to 6 ticks before landing, and `ConsumePress` makes it fire once.
- The floor is a static `Collider`. A [Tiled](../engine/tiled.md) collision grid works the same way. The `collision` system keeps the `Space` that `MoveAndSlide` reads up to date.
- To make the jump feel better, add coyote time (jump a few ticks after leaving a ledge) and `MoveOptions.CornerCorrect`.

Tested in [platformer-character_test.go](platformer-character_test.go).
