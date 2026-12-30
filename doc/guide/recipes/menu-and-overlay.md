# A menu room and a pause overlay

The game starts in a menu; Enter goes to the first room, and Esc shows "Paused" on top of the running room.

Uses: [worlds](../engine/worlds.md), [rooms](../engine/rooms.md), [prefabs](../engine/game-objects.md#prefabs), [scenes](../engine/engine.md#scenes).

A full screen, such as a title or a menu, is a room of a world. Something shown on top of a room, such as a HUD or a pause menu, is a prefab. Both are placed in the editor.

In `forest/forest.world.json`, the room `menu` holds the title, and the [screen layer](../engine/screen-layers.md) `menus` stands above every room, fixed to the screen:

```json
{
  "format": "weakpixel.world",
  "version": 0,
  "name": "Forest",
  "defaultRoom": "menu",
  "tileSize": { "x": 16, "y": 16 },
  "layers": [
    { "id": "things", "kind": "objects" },
    { "id": "menus", "kind": "objects", "screen": true }
  ],
  "tilesets": [],
  "rooms": [
    { "id": "menu", "position": { "x": 0, "y": 0 }, "size": { "x": 320, "y": 192 },
      "objects": [
        { "id": "title", "layer": "things", "components": {
            "Transform": { "Pos": { "X": 120, "Y": 60 } },
            "Label": { "Text": "Press Enter" } } }
      ] },
    { "id": "clearing", "position": { "x": 320, "y": 0 }, "size": { "x": 320, "y": 192 },
      "objects": [
        { "id": "start", "layer": "things", "components": {
            "Transform": { "Pos": { "X": 40, "Y": 150 } },
            "SpawnPoint": { "Name": "start" } } }
      ] }
  ]
}
```

The overlay is the prefab `global/ui/pause.prefab.json`. It names no layer, because the code that shows it chooses one:

```json
{
  "objects": [
    { "id": "pause", "components": {
        "Transform": { "Pos": { "X": 140, "Y": 80 } },
        "Label": { "Text": "Paused" } } }
  ]
}
```

Declare the actions and bind them:

```go
// The actions of the menus: Confirm starts the game, Pause opens and closes
// the pause overlay.
var (
	menuActions = &input.Actions{}
	Confirm     = menuActions.Button("confirm", "Start the game.")
	Overlay     = menuActions.Button("pause", "Open or close the pause overlay.")
)
```

```json
{
  "version": 1,
  "mappings": {
    "gameplay": { "bindings": { "confirm": [{ "control": "key:Enter" }], "pause": [{ "control": "key:Escape" }] } }
  }
}
```

The menu is left through the room director:

```go
// AddMenu starts the game in the room "menu" and goes on to "clearing" when
// Confirm is pressed there.
func AddMenu(e *game.Engine, rooms *room.Rooms) {
	rooms.Start("forest/forest.world.json", "menu", "")
	e.AddSystem(game.StageInput, "leave menu", func(*game.Context) {
		if rooms.Room() == "menu" && e.Input().Player(0).State().JustPressed(Confirm) {
			rooms.GoTo("clearing", "start")
		}
	})
}
```

The overlay is a `game.Scene` that spawns the prefab:

```go
// NewOverlay returns a scene that shows the prefab key over the frozen game,
// on the layer it is opened on. The scene owns the prefab's root, so closing
// it deletes the prefab.
func NewOverlay(e *game.Engine, key string) *game.Scene {
	overlay := prefab.Load(e.Assets().Global(), key)
	s := game.NewScene("pause", game.SceneOptions{DrawBelow: true, PauseTime: true})
	s.OnEnter(func(e *game.Engine, s *game.Scene) {
		layer, _ := s.Layer() // the one it was opened on
		s.Own(prefab.StoreOf(e.Assets()).Get(overlay).SpawnOnLayer(layer))
	})
	s.AddSystem(game.StageInput, "close overlay", func(*game.Context) {
		if e.Input().Player(0).State().JustPressed(Overlay) {
			e.Pop()
		}
	})
	return s
}
```

```go
// AddOverlayKey opens overlay on the world's layer "menus" when Overlay is
// pressed in any room but the menu.
func AddOverlayKey(e *game.Engine, rooms *room.Rooms, overlay *game.Scene) {
	e.AddSystem(game.StageInput, "open overlay", func(*game.Context) {
		if rooms.Room() != "menu" && !rooms.Busy() && e.Input().Player(0).State().JustPressed(Overlay) {
			e.PushOnLayer(overlay, e.WorldLayers().Base("menus"))
		}
	})
}
```

Wire them up before the first `Update`:

```go
rooms := room.Install(e, room.Config{})
AddMenu(e, rooms)
AddOverlayKey(e, rooms, NewOverlay(e, "global/ui/pause.prefab.json"))
```

How it works:

- The menu needs no code of its own: the director loads it, and unloads it when the game goes on to the next room.
- `NewOverlay` loads the prefab once, into the global scope, so it is ready long before anyone presses Esc.
- The room keeps its layers and its state while the overlay is open, because the overlay is not a room.
- A HUD works the same way without a scene: give it a screen layer of its own below `menus`, and spawn its prefab when the game [enters the world](../engine/worlds.md#the-world-script). It stays over every room of the world.
- A game with several worlds gives each one a layer `menus`; the overlay then opens in all of them.

For a pause menu built in code, with an animated cursor, see [a pause menu](pause-menu.md).

Tested in [menu-and-overlay_test.go](menu-and-overlay_test.go).
