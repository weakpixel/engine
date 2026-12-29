# Screen layers

A screen layer is a named layer that belongs to the game and draws above every [world](worlds.md): a HUD, a dialog box, a minimap, a pause menu.
You choose the names and their order, and each layer can have an effect, which is a shader over everything on it.
The engine gives no name a meaning, and a game without screen layers behaves as before.

A script game lists them back to front in [`game.json`](game-config.md):

```json
{
  "screenLayers": [
    { "id": "status" },
    { "id": "menus",
      "effect": { "shader": "global/menus/blur.kage", "params": [320, 180, 0, 0], "sampleBelow": true } }
  ]
}
```

A Go game sets the same list in its config:

```go
e := game.New(game.Config{
	ScreenLayers: []worldmap.ScreenLayer{
		{ID: "status"},
		{ID: "menus", Effect: &worldfile.Effect{Shader: "global/menus/blur.kage", SampleBelow: true}},
	},
})
```

`effect` has the fields of a [world layer's effect](worlds.md#layers): `shader`, `params`, `blend`, `clear`, `sampleBelow` and [`glow`](worlds.md#a-layer-that-glows).
Unlike a world layer's, its shader runs only while something is on the layer, so the effect of a pause screen comes and goes with its prefab.
Its shader loads into the global scope at the start.

A screen layer sets the order and the effect, nothing else:

- It does not fix objects to the screen. A sprite or label that must stay in place while the camera moves has the [`ScreenSpace`](components.md#screenspace) component; one that does not, such as fog above every room, moves with the world.
- It does not pause the game. That is a [scene](engine.md#scenes) with `PauseTime`.

## Putting a prefab on a layer

A legacy prefab may name its layer once, beside `objects`, for all its objects. New code should choose the layer at the spawn site, so the prefab remains reusable:

```json
{
  "layer": "menus",
  "objects": [
    { "id": "menu", "components": {
        "Transform": { "Pos": { "X": 140, "Y": 80 } },
        "Label": { "Text": "Paused", "Layer": 1 } } }
  ]
}
```

- `Layer` of a `Sprite`, `NineSlice`, `ParallaxPanel`, `Label` or `ParticleEmitter` is then the order within the layer, from 0 to 99.
- This holds for every spawn from code and scripts, also for a component passed as an override. An override whose `Layer` is outside 0 to 99 keeps that number as it is.
- An attached object that takes its layer [from its parent](hierarchy.md) keeps doing so.
- A prefab built from another one is on that one's layer unless it names its own. The layer of a prefab nested as a part is ignored: the outer prefab decides.
- An instance placed in a room is drawn on the world layer the room gives it.

Scripts use `prefab.SpawnOnLayer` with the value returned by `screen.Layer`:

```go
prefab.SpawnOnLayer("global/hud/coin.prefab.json", screen.Layer("status"),
	comp.Transform{Pos: vec2(12, 28)})
```

This preserves the prefab's component and asset values and moves every drawable root or part into the selected band. A child whose layer comes from its parent keeps its hierarchy-relative placement. Existing top-level `layer` fields remain supported for compatibility.

## In a scene

`Layer` of a scene's options hides what is below it when `DrawBelow` is off. In `game.gs` it takes a name:

```go
engine.Scene("pause", engine.SceneOptions{Layer: "menus", DrawBelow: true, PauseTime: true})
```

## While the game runs

Scripts change a layer through `screen`, with the calls [`room`](worlds.md#layers) has for the layers of a world:

```go
screen.SetLayerParam("menus", 2, 0.5)            // Params.z of the shader
screen.SetLayerClear("menus", rgba(0, 0, 0, 128))
screen.SetLayerVisible("status", false)
world.Spawn(comp.Transform{Pos: vec2(8, 8)}, comp.ScreenSpace{},
	comp.Label{Text: "Hi", Layer: screen.Layer("status")}) // an object built in code
```

| Script | Go | Does |
| --- | --- | --- |
| `screen.Layer(id)` | `e.ScreenLayers().Base(id)` | The first render layer of the layer; add 1 to 99 for the order within it |
| `screen.SetLayerVisible(id, on)`, `LayerVisible(id)` | `e.SetScreenLayerVisible(id, on)`, `ScreenLayerVisible(id)` | Hide and show the layer |
| `screen.SetLayerParam(id, i, v)`, `LayerParam(id, i)` | `e.SetScreenLayerParam(id, i, v)`, `ScreenLayerParam(id, i)` | Set and read one number of the effect's `Params` |
| `screen.SetLayerClear(id, color)`, `LayerClear(id)` | `e.SetScreenLayerClear(id, color)`, `ScreenLayerClear(id)` | Set and read the effect's clear color |
| `screen.SetLayerGlow(id, strength)`, `LayerGlow(id)` | `e.SetScreenLayerGlow(id, strength)`, `ScreenLayerGlow(id)` | Set and read the strength of the effect's glow |
| `screen.ResetLayer(id)` | `e.ResetScreenLayer(id)` | Take back every change of the layer |
| | `e.ScreenLayerGroup(id)` | Change any other option of the [group](post-processing.md#layer-groups) but its range |

A change lasts until the next one, in every room and world.
The level editor takes all of them back when Play stops (`e.ResetScreenLayers`).
The calls allocate nothing.
A layer needs an effect in the list before code can change it.
The Go methods panic for a wrong use, such as `game: SetScreenLayerParam: unknown layer "<id>"`, with the texts of the [world layer methods](worlds.md#layers).

## Render layers

Layer `i` of the list owns the 100 render layers from `10000 + 100*i`, and a game has at most 100 screen layers.
A world uses 0 to 9999, so the two never overlap.
You need these numbers only to keep a range of your own free: `engine.Group` and `render.GroupConfig.Add` work on any layer that no screen layer with an effect uses, and `engine.Group` refuses every screen layer.

## Errors

| Where | Message |
| --- | --- |
| `game.json` | `game.json:4:5: screenLayers: ...`: a missing or repeated `id`, more than 100 layers, a bad effect |
| `game.gs` | `engine.Scene: Layer: game.json has no screen layer "<id>"`, and `engine.Group: ... belong to the screen layer "<id>" of game.json; give that layer an effect instead` |
| A prefab | `layer: the game has no screen layer "<id>"`, and `<component>.Layer <n> is outside 0..99`; the prefab fails to load. [`wpix assets check`](../tools.md#assets) reports an unknown layer in a script game before it runs |
| A script | `the game has no screen layer "<id>"`, `screen layer "<id>" has no effect` |
| Go, panics | `game: Config.ScreenLayers: ...`, `game: SetScreenLayerVisible: unknown layer "<id>"` |

The [editor](editor.md)'s prefab stage is a content preview: it shows plain prefab content and never applies a screen-layer effect or backdrop. Screen-layer effects remain game-owned settings from `game.json`.

Recipes: [a menu room and a pause overlay](../recipes/menu-and-overlay.md), [a pause menu](../recipes/pause-menu.md).
