# A pause menu

Esc (or Start on a pad) freezes the game and shows "Paused" on top of it; pressing it again resumes.

Uses: [scenes](../engine/engine.md#scenes) and [time](../engine/engine.md#time) of `game`, [input actions](../engine/input.md), [tweens](../engine/tweens.md).

Declare the action and bind it:

```go
// Pause pauses and resumes the game.
var (
	pauseActions = &input.Actions{}
	Pause        = pauseActions.Button("pause", "Pause or resume the game.")
)
```

```json
{
  "version": 1,
  "mappings": {
    "gameplay": { "bindings": { "pause": [{ "control": "key:Escape" }, { "control": "pad:start" }] } }
  }
}
```

The menu needs no world, so it takes a render layer above every one:

```go
// menuLayer is the render layer of the menu, above every world: worlds use
// the layers 0 to 9999.
const menuLayer = 10000
```

The menu is a `game.Scene`, and a root system pushes it:

```go
// NewPauseMenu returns the pause scene. The zero SceneOptions freeze the
// game below it; PauseTime stops its clock, so its animations stand still
// too; DrawBelow keeps the game visible under the menu. blink is the
// cursor's clip.
func NewPauseMenu(e *game.Engine, blink gfx.ClipHandle) *game.Scene {
	menu := game.NewScene("pause", game.SceneOptions{DrawBelow: true, PauseTime: true})
	menu.OnEnter(func(e *game.Engine, s *game.Scene) {
		// Own deletes the label and the cursor when the scene is popped.
		// ScreenSpace keeps both in place wherever the camera is.
		s.Own(ecs.NewEntity3(e.World(),
			gfx.Transform{Pos: gfx.Vec2{X: 140, Y: 80}},
			gfx.Label{Text: "Paused", Layer: menuLayer}, gfx.ScreenSpace{}))
		// The cursor keeps blinking and bobbing on real time.
		cursor := ecs.NewEntity5(e.World(),
			gfx.Transform{Pos: gfx.Vec2{X: 128, Y: 80}},
			gfx.Sprite{Layer: menuLayer}, gfx.ScreenSpace{},
			gfx.Animator{Clip: blink}, gfx.UnscaledTime{})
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
```

```go
// AddPauseKey pushes menu when Pause is pressed during the game.
func AddPauseKey(e *game.Engine, menu *game.Scene) {
	e.AddSystem(game.StageInput, "open menu", func(*game.Context) {
		if e.Input().Player(0).State().JustPressed(Pause) {
			e.Push(menu)
		}
	})
}
```

```go
AddPauseKey(e, NewPauseMenu(e, blink))
```

How it works:

- `e.Push` and `e.Pop` only queue the change; it happens at the start of the next `Update`, so no system sees a half-switched stack.
- The zero `SceneOptions` freeze everything below: the game's systems and their input stop, so the same Esc press is not read twice.
- `PauseTime` stops the game clock while the menu is up: sprite clips, animated tiles, particles, tweens, the follow camera and the shader `Time` under the menu stand still. The menu's own systems see the real tick as `ctx.Time.Delta`, and popping the menu restores the game's time scale.
- The cursor keeps moving on real time: `gfx.UnscaledTime` keeps its sprite clip playing, and `Unscaled()` does the same for its tween.
- `DrawBelow` keeps the game visible, and `menuLayer` puts the menu's items above every room.
- In a game with worlds the menu can stand on a [screen layer](../engine/screen-layers.md#menus) instead, which can blur the game behind it: open the scene with `e.PushOnLayer`, as in [a pause overlay](menu-and-overlay.md).
- `Own` hands the label and the cursor to the scene, which deletes them when popped. A real menu adds buttons the same way and reads `ui.*` actions in its `StageInput` system.

Tested in [pause-menu_test.go](pause-menu_test.go).
