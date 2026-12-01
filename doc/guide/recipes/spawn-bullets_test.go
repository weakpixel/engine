package recipes_test

import (
	"testing"
	"time"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
)

// Fire shoots while it is held.
var (
	gunActions = &input.Actions{}
	Fire       = gunActions.Button("fire", "Shoot.")
)

const gunBindings = `{"version": 1, "mappings": {"gameplay": {"bindings": {"fire": [{"control": "key:Space"}]}}}}`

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

func TestSpawnBullets(t *testing.T) {
	e, src := newEngine(t, game.Config{TPS: 60}, gunActions, gunBindings)
	e.AddRunner(game.StageSimulate, &GunSystem{}, &BulletSystem{})
	ecs.NewEntity2(e.World(), gfx.Transform{Pos: gfx.Vec2{X: 10, Y: 20}}, Gun{Cooldown: 250 * time.Millisecond})
	bullets := ecs.NewView2[gfx.Transform, Bullet](e.World())

	update(t, e, 5)
	if n := count(bullets.Each()); n != 0 {
		t.Fatalf("%d bullets before Fire, want 0", n)
	}
	src.Frame.Keys.Set(input.KeySpace)
	update(t, e, 30) // half a second at 60 TPS: shots at 0, 250 and 500 ms
	if n := count(bullets.Each()); n < 2 || n > 3 {
		t.Fatalf("%d bullets after half a second of Fire, want 2 or 3", n)
	}
	for _, b := range bullets.Each() {
		if b.Comp1.Pos.Y != 20 || b.Comp1.Pos.X <= 10 {
			t.Errorf("bullet at %v, want right of the gun at (10, 20)", b.Comp1.Pos)
		}
	}
	src.Frame.Keys.Clear(input.KeySpace)
	update(t, e, 70) // every bullet lives one second
	if n := count(bullets.Each()); n != 0 {
		t.Errorf("%d bullets a second after Fire was released, want 0", n)
	}
}
