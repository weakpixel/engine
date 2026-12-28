package recipes_test

import (
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/runtime/tween"
	"github.com/weakpixel/engine/runtime/worldmap"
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

// menuLayers are the layers above every room.
var menuLayers = []worldmap.ScreenLayer{{ID: "menus"}} // game.Config.ScreenLayers

// NewPauseMenu returns the pause scene. The zero SceneOptions freeze the
// game below it; PauseTime stops its clock, so its animations stand still
// too; DrawBelow keeps the game visible under the menu, which is on the
// screen layer "menus". blink is the cursor's clip.
func NewPauseMenu(e *game.Engine, blink gfx.ClipHandle) *game.Scene {
	layer := e.ScreenLayers().Base("menus")
	menu := game.NewScene("pause", game.SceneOptions{DrawBelow: true, Layer: layer, PauseTime: true})
	menu.OnEnter(func(e *game.Engine, s *game.Scene) {
		// Own deletes the label and the cursor when the scene is popped.
		s.Own(ecs.NewEntity2(e.World(),
			gfx.Transform{Pos: gfx.Vec2{X: 140, Y: 80}},
			gfx.Label{Text: "Paused", Layer: layer}))
		// The cursor keeps blinking and bobbing on real time.
		cursor := ecs.NewEntity4(e.World(),
			gfx.Transform{Pos: gfx.Vec2{X: 128, Y: 80}},
			gfx.Sprite{Layer: layer}, gfx.Animator{Clip: blink}, gfx.UnscaledTime{})
		s.Own(cursor)
		tween.To(e.Tweens(), cursor, tween.Pos, gfx.Vec2{X: 128, Y: 76}, 0.4).Repeat(-1).Yoyo().Unscaled()
	})
	menu.AddSystem(game.StageInput, "close menu", func(*game.Context) {
		if e.Input().Player(0).State().JustPressed(Pause) {
			e.Pop()
		}
	})
	return menu
}

// AddPauseKey pushes menu when Pause is pressed during the game.
func AddPauseKey(e *game.Engine, menu *game.Scene) {
	e.AddSystem(game.StageInput, "open menu", func(*game.Context) {
		if e.Input().Player(0).State().JustPressed(Pause) {
			e.Push(menu)
		}
	})
}

func TestPauseMenu(t *testing.T) {
	e, src := newEngine(t, game.Config{Width: 320, Height: 180, ScreenLayers: menuLayers}, pauseActions, pauseBindings)
	var blink gfx.ClipHandle // a real game loads the cursor's clip
	AddPauseKey(e, NewPauseMenu(e, blink))
	// A sprite of the game that drifts to the right.
	drifter := ecs.NewEntity2(e.World(), gfx.Transform{}, gfx.Sprite{})
	tween.To(e.Tweens(), drifter, tween.Pos, gfx.Vec2{X: 1000}, 10)
	driftX := func() float32 { return ecs.GetComp[gfx.Transform](e.World(), drifter).Pos.X }
	cursors := ecs.NewView2[gfx.Transform, gfx.UnscaledTime](e.World())
	ticks := 0
	e.AddSystem(game.StageSimulate, "count ticks", func(*game.Context) { ticks++ })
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
	frozen, x := ticks, driftX()
	var cursorY float32
	for _, c := range cursors.Each() {
		cursorY = c.Comp1.Pos.Y
	}
	update(t, e, 10)
	if ticks != frozen {
		t.Errorf("the game ran %d ticks under the pause menu", ticks-frozen)
	}
	if driftX() != x {
		t.Errorf("a sprite under the menu moved from %v to %v", x, driftX())
	}
	for _, c := range cursors.Each() {
		if c.Comp1.Pos.Y == cursorY {
			t.Error("the cursor stands still under PauseTime")
		}
	}
	if count(labels.Each()) != 1 {
		t.Errorf("%d labels under the pause menu, want 1", count(labels.Each()))
	}

	press()
	if e.Top() != e.Root() || count(labels.Each()) != 0 {
		t.Fatalf("after the second Escape: top %q, %d labels", e.Top().Name(), count(labels.Each()))
	}
	update(t, e, 5)
	if ticks == frozen || driftX() == x {
		t.Error("the game did not resume")
	}
}
