package recipes_test

import (
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/runtime/tween"
)

// Collision categories of the recipe.
var (
	Hazards  = collision.Category(3)
	Fighters = collision.Category(4)
)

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
	stop   int // ticks of hit-stop left
}

func (s *HitSystem) Init(ctx *game.Context) {
	s.enters = system.NewEventReader[collision.Enter](ctx.World)
}

func (s *HitSystem) Run(ctx *game.Context) {
	// Game systems still run at time scale 0, with a zero delta, so the
	// hit-stop counts ticks here.
	if s.stop > 0 {
		s.stop--
		if s.stop == 0 {
			ctx.Engine.SetTimeScale(1)
		}
	}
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
		ctx.Engine.CameraRig().AddTrauma(0.4) // more for a bigger hit; trauma adds up to 1
		ctx.Engine.SetTimeScale(0)
		s.stop = 3
	}
}

func TestHitReaction(t *testing.T) {
	e, _ := newEngine(t, game.Config{TPS: 60}, nil, "")
	e.AddRunner(game.StageSimulate, "collision", game.Wrap(collision.NewSystem(e.World(), collision.Config{})))
	e.AddRunner(game.StageSimulate, "hit", &HitSystem{})
	w := e.World()
	ecs.NewEntity3(w, gfx.Transform{Pos: gfx.Vec2{X: 50}},
		collision.Collider{Size: gfx.Vec2{X: 16, Y: 8}, Category: Hazards, Static: true}, Spikes{Damage: 1})
	fighter := ecs.NewEntity4(w, gfx.Transform{}, gfx.Sprite{},
		collision.Collider{Size: gfx.Vec2{X: 8, Y: 8}, Category: Fighters, ReactsTo: collision.CategoriesOf(Hazards)},
		Health{HP: 3})

	update(t, e, 2)
	ecs.GetComp[gfx.Transform](w, fighter).Pos.X = 52 // walk into the spikes
	update(t, e, 2)
	if hp := ecs.GetComp[Health](w, fighter).HP; hp != 2 {
		t.Fatalf("HP %d after the hit, want 2", hp)
	}
	if e.Time().Scale != 0 {
		t.Fatalf("time scale %v during the hit-stop, want 0", e.Time().Scale)
	}
	update(t, e, 3)
	if e.Time().Scale != 1 {
		t.Fatalf("time scale %v after the hit-stop, want 1", e.Time().Scale)
	}
	if e.CameraRig().Trauma() == 0 {
		t.Error("the camera does not shake")
	}
	if tint := ecs.GetComp[gfx.Sprite](w, fighter).Tint; tint == 0 || tint == gfx.RGBA(255, 255, 255, 255) {
		t.Errorf("tint %#x during the flash, want reddish", tint)
	}

	update(t, e, 60) // the flash takes 0.3 s, standing in the spikes does not hit again
	if hp := ecs.GetComp[Health](w, fighter).HP; hp != 2 {
		t.Errorf("HP %d while standing in the spikes, want 2: Enter fires once", hp)
	}
	if tint := ecs.GetComp[gfx.Sprite](w, fighter).Tint; tint != 0 && tint != gfx.RGBA(255, 255, 255, 255) {
		t.Errorf("tint %#x after the flash, want white", tint)
	}
}
