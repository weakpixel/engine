package recipes_test

import (
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/collision"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/physics"
)

// The character's actions.
var (
	platformerActions = &input.Actions{}
	Move              = platformerActions.Vec2("move", "Walk.")
	Jump              = platformerActions.Button("jump", "Jump.")
)

const platformerBindings = `{"version": 1, "mappings": {"gameplay": {"bindings": {
  "move": [{"composite": "dpad", "up": "key:W", "down": "key:S", "left": "key:A", "right": "key:D"}],
  "jump": [{"control": "key:Space"}]}}}}`

// Collision layers: what the hero stands on, and the hero.
var (
	Solid = collision.Layer(1)
	Hero  = collision.Layer(2)
)

// Platformer is a character the player runs and jumps with.
type Platformer struct {
	Speed     float32 // world units per second
	JumpSpeed float32 // upward speed at the start of a jump
	Gravity   float32 // world units per second squared
}

// PlatformerSystem moves the platformers with physics.MoveAndSlide: the game
// owns their movement, and the collision Space stops them at solids.
type PlatformerSystem struct {
	e      *game.Engine
	heroes ecs.View3[Platformer, physics.Velocity, physics.Touching]
}

func (s *PlatformerSystem) Init(ctx *system.Context) {
	s.e = game.EngineOf(ctx)
	s.heroes = ecs.NewView3[Platformer, physics.Velocity, physics.Touching](ctx.World)
}

func (s *PlatformerSystem) Run(ctx *system.Context) {
	p := s.e.Input().Player(0)
	x, _ := p.State().Vec2(Move)
	dt := float32(ctx.Time.Delta.Seconds())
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
	e.AddRunner(game.StageSimulate, &PlatformerSystem{}, collision.NewSystem(e.World(), collision.Config{}))
	ecs.NewEntity2(e.World(), gfx.Transform{Pos: gfx.Vec2{X: 0, Y: 100}},
		collision.Collider{Size: gfx.Vec2{X: 320, Y: 16}, Layer: Solid, Static: true})
	start := gfx.Vec2{X: 40, Y: 60}
	return ecs.NewEntity5(e.World(), gfx.Transform{Pos: start, PrevPos: start},
		// The feet are at Pos: the box is 8 by 16 above it.
		collision.Collider{Size: gfx.Vec2{X: 8, Y: 16}, Offset: gfx.Vec2{X: -4, Y: -16},
			Layer: Hero, Mask: collision.LayersOf(Solid)},
		Platformer{Speed: 90, JumpSpeed: 260, Gravity: 900},
		physics.Velocity{}, physics.Touching{})
}

func TestPlatformerCharacter(t *testing.T) {
	e, src := newEngine(t, game.Config{TPS: 60}, platformerActions, platformerBindings)
	hero := SpawnPlatformer(e)
	pos := func() gfx.Vec2 { return ecs.GetComp[gfx.Transform](e.World(), hero).Pos }
	grounded := func() bool { return ecs.GetComp[physics.Touching](e.World(), hero).OnGround }

	update(t, e, 60)
	if !grounded() || pos().Y != 100 {
		t.Fatalf("after a second: at %v, on ground %v; want standing on the floor at y 100", pos(), grounded())
	}

	src.Frame.Keys.Set(input.KeyD)
	update(t, e, 30)
	src.Frame.Keys.Clear(input.KeyD)
	if x := pos().X; x < 80 || x > 90 {
		t.Errorf("x %v after half a second to the right at 90 per second, want about 85", x)
	}

	src.Frame.Keys.Set(input.KeySpace)
	update(t, e, 10)
	src.Frame.Keys.Clear(input.KeySpace)
	if grounded() || pos().Y >= 90 {
		t.Fatalf("10 ticks into a jump: at %v, on ground %v; want in the air", pos(), grounded())
	}
	update(t, e, 60)
	if !grounded() || pos().Y != 100 {
		t.Errorf("after the jump: at %v, on ground %v; want back on the floor", pos(), grounded())
	}
}
