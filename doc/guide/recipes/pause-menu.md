# A pause menu

Esc (or Start on a pad) freezes the game and shows "Paused" on top of it; pressing it again resumes.

Uses: [scenes](../engine/engine.md#scenes) of `game`, [input actions](../engine/input.md).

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

The menu is a `game.Scene`, and a root system pushes it:

```go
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
```

```go
// AddPauseKey pushes menu when Pause is pressed during the game.
func AddPauseKey(e *game.Engine, menu *game.Scene) {
	e.AddSystem(game.StageInput, func(*system.Context) {
		if e.Input().Player(0).State().JustPressed(Pause) {
			e.Push(menu)
		}
	})
}
```

```go
AddPauseKey(e, NewPauseMenu(e))
```

How it works:

- `e.Push` and `e.Pop` only queue the change; it happens at the start of the next `Update`, so no system sees a half-switched stack.
- The zero `SceneOptions` freeze everything below: the game's systems and their input stop, so the same Esc press is not read twice. Engine systems keep running, so animations and particles under the menu keep playing.
- `DrawBelow` keeps the game visible, and `Layer: 1000` puts the menu's items on layers from 1000 up. Give the game's layers lower numbers.
- `Own` hands the label to the scene, which deletes it when popped. A real menu adds buttons the same way and reads `ui.*` actions in its `StageInput` system.

Tested in [pause-menu_test.go](pause-menu_test.go).
