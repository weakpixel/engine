package recipes_test

import (
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
)

// Pause pauses and resumes the game.
var (
	pauseActions = &input.Actions{}
	Pause        = pauseActions.Button("pause", "Pause or resume the game.")
)

const pauseBindings = `{
  "version": 1,
  "mappings": {
    "gameplay": { "bindings": { "pause": [{ "control": "key:Escape" }, { "control": "pad:start" }] } }
  }
}`

// NewPauseMenu returns the pause scene. The zero SceneOptions freeze the
// game below it; DrawBelow keeps the game visible under the menu's layers.
func NewPauseMenu(e *game.Engine) *game.Scene {
	menu := game.NewScene("pause", game.SceneOptions{DrawBelow: true, Layer: 1000})
	menu.OnEnter(func(e *game.Engine, s *game.Scene) {
		// Own deletes the label when the scene is popped.
		s.Own(ecs.NewEntity2(e.World(),
			gfx.Transform{Pos: gfx.Vec2{X: 140, Y: 80}},
			gfx.Label{Text: "Paused", Layer: 1000}))
	})
	menu.AddSystem(game.StageInput, func(*system.Context) {
		if e.Input().Player(0).State().JustPressed(Pause) {
			e.Pop()
		}
	})
	return menu
}

// AddPauseKey pushes menu when Pause is pressed during the game.
func AddPauseKey(e *game.Engine, menu *game.Scene) {
	e.AddSystem(game.StageInput, func(*system.Context) {
		if e.Input().Player(0).State().JustPressed(Pause) {
			e.Push(menu)
		}
	})
}

func TestPauseMenu(t *testing.T) {
	e, src := newEngine(t, game.Config{Width: 320, Height: 180}, pauseActions, pauseBindings)
	AddPauseKey(e, NewPauseMenu(e))
	ticks := 0
	e.AddSystem(game.StageSimulate, func(*system.Context) { ticks++ })
	labels := ecs.NewView1[gfx.Label](e.World())
	press := func() {
		src.Frame.Keys.Set(input.KeyEscape)
		update(t, e, 1)
		src.Frame.Keys.Clear(input.KeyEscape)
		update(t, e, 1)
	}

	update(t, e, 3)
	press()
	if e.Top().Name() != "pause" {
		t.Fatalf("top scene %q after Escape, want pause", e.Top().Name())
	}
	frozen := ticks
	update(t, e, 10)
	if ticks != frozen {
		t.Errorf("the game ran %d ticks under the pause menu", ticks-frozen)
	}
	if count(labels.Each()) != 1 {
		t.Errorf("%d labels under the pause menu, want 1", count(labels.Each()))
	}

	press()
	if e.Top() != e.Root() || count(labels.Each()) != 0 {
		t.Fatalf("after the second Escape: top %q, %d labels", e.Top().Name(), count(labels.Each()))
	}
	update(t, e, 5)
	if ticks == frozen {
		t.Error("the game did not resume")
	}
}
