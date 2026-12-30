# Screen layers

A screen layer is a layer of a [world](worlds.md) that is fixed to the screen: a status display, a dialog box, a minimap, a pause menu.
What is on it ignores the camera, and its position is a position on the screen, with (0, 0) in the top-left corner.

It is an `objects` layer with `"screen": true`, in the `layers` of the world file:

```json
"layers": [
  { "id": "ground", "kind": "tiles", "tilesets": ["forest"] },
  { "id": "actors", "kind": "objects" },
  { "id": "status", "kind": "objects", "screen": true },
  { "id": "menus", "kind": "objects", "screen": true,
    "effect": { "shader": "global/menus/blur.kage", "params": [320, 180, 0, 0], "sampleBelow": true } }
]
```

You choose the names, and no name has a meaning to the engine.
A screen layer keeps its place in the list like any other layer: put it last to draw above the world, or first for a backdrop that stands still.
Each world has its own; a world without one simply has no menus of that kind.

- [Putting something on it](#putting-something-on-it)
- [The effect](#the-effect)
- [Menus](#menus)
- [While the game runs](#while-the-game-runs)
- [Without a world](#without-a-world)
- [In the editor](#in-the-editor)

## Putting something on it

Everything placed on a screen layer gets the component [`ScreenSpace`](components.md#screenspace), the parts of a prefab and attached objects included.
You need not add it yourself, so the same prefab works on a screen layer and in a room.

**For the whole world**, such as the status display: spawn it in [the world script](worlds.md#the-world-script).

```go
// forest/lib/setup/setup.gs
package setup

func Enter(from, spawn) {
	prefab.SpawnOnLayer("global/hud/status.prefab.json", room.Layer("status"))
}
```

`prefab.SpawnOnLayer(key, layer, overrides...)` is `prefab.Spawn` onto a layer, whichever it is.
The `Layer` of the prefab's sprites and labels, from 0 to 99, is then their order within that layer; one outside that range stays as it is, and so does an attached object that takes its layer [from its parent](hierarchy.md).

**For one room**, such as a hint or a sign in a corner: place the object in the room, with `"layer": "status"`.
It shows only while that room is the current one, also when the game has loaded the rooms next to it for an [open border](rooms.md#open-borders).
The current room is the one whose own layer effects show ([`Engine.ApplyRoomEffects`](worlds.md#a-rooms-own-effects)).

**An object built in code** needs the component and the layer:

```go
world.Spawn(comp.Transform{Pos: vec2(8, 8)}, comp.ScreenSpace{},
	comp.Label{Text: "Hi", Layer: room.Layer("status") + 1})
```

In Go, `prefab.Prefab.SpawnOnLayer(layer, overrides...)` spawns a prefab on `e.WorldLayers().Base("status")`.

## The effect

A screen layer can have an `effect` with the fields of [every world layer](worlds.md#layers), [`glow`](worlds.md#a-layer-that-glows) included, and a room can change it with [its own effects](worlds.md#a-rooms-own-effects).
One thing differs: the shader of a screen layer runs only while something is on the layer.
So the blur of a pause menu comes and goes with the menu.

## Menus

A menu is a [scene](engine.md#scenes) opened on a layer.
In `game.gs`:

```go
pause := engine.Scene("pause", engine.SceneOptions{DrawBelow: true, PauseTime: true})
pause.System(engine.Input, "menu", "global/lib/menu", "Pause")
```

Anywhere in a script:

```go
scene.PushOnLayer("pause", room.Layer("menus"))
```

The system of the scene spawns its content on the layer the scene was opened on.
Closing the scene deletes it, so the system makes it again the next time:

```go
// global/lib/menu/menu.gs
package menu

type Pause struct {
	panel Entity
}

func (p *Pause) Update(dt) {
	if !world.Alive(p.panel) {
		p.panel = prefab.SpawnOnLayer("global/ui/pause.prefab.json", scene.Layer())
	}
	if input.Player(0).JustPressed("pause") {
		scene.Pop()
	}
}
```

| Script | Go | Does |
| --- | --- | --- |
| `scene.PushOnLayer(name, layer)` | `e.PushOnLayer(s, layer)` | Open a scene on a render layer |
| `scene.ReplaceOnLayer(name, layer)` | `e.ReplaceOnLayer(s, layer)` | Put it in the place of the top scene |
| `scene.Layer()` | `s.Layer()` | The layer the scene was opened on; an error (in Go `false`) after a plain `Push` |

With `DrawBelow` off, a scene opened on a layer hides everything on the layers below it: a full-screen inventory.
A screen layer does not pause the game; that is `PauseTime` of the scene.

A change to another world closes the open scenes and deletes what the world script spawned, because the next world has layers of its own.

## While the game runs

Scripts and Go code change a screen layer with the calls that [every world layer](worlds.md#layers) has:

```go
room.SetLayerVisible("status", false)
room.SetLayerParam("menus", 2, 0.5) // Params.z of the shader
```

Ask for `room.Layer(id)` when you spawn and do not keep the number: another world has its layers in other places.

## Without a world

A Go game without worlds has no screen layers.
It gives its objects `gfx.ScreenSpace` and a render layer of its choice.
Worlds use the render layers 0 to 9999, so those from 10000 up are free for the game, also for a [group](post-processing.md#layer-groups) with an effect ([a pause menu](../recipes/pause-menu.md) in code).

## In the editor

The room view shows the objects on a screen layer inside the camera frame, where a game screen shows them, and saves their screen positions.
What a world script spawns shows in Play only.

Recipes: [a menu room and a pause overlay](../recipes/menu-and-overlay.md), [a pause menu](../recipes/pause-menu.md).
