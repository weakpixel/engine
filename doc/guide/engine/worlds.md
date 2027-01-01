# Worlds and rooms

A **world** is one `*.world.json` file: its named draw layers, its tilesets and all of its rooms. A **room** is one screen or area of it: the content it puts on the world's layers (painted tiles, a picture, placed Game Objects). The engine loads one room at a time with `Engine.LoadRoom`, and the [room director](rooms.md) moves between rooms and worlds.

The world format is the engine's own. Rooms feed the [tile model](tilemaps.md) every tile layer uses: chunks, culling, animated tiles, hot reload and the collision grid. Worlds are the only level format: a game does not load Tiled maps, but [Tiled tilesets](tiled.md) supply the tiles.

| Package | Job |
| --- | --- |
| `worldmap/worldfile` | The document types, `Decode`, `DecodeRoom`, `Validate` (standard library only) |
| `worldmap` | The `World` asset kind, `LayerTable`, installing a world's layers into the renderer |
| `tilemap` | Builds a room's `tilemap.Map` from the key `<file>.world.json#<room>` |
| `game` | `Engine.LoadRoom`, `LoadRoomData`, `ReplaceRoomData`, `SetWorldData` |

- [The document](#the-document)
- [Layers](#layers)
- [Camera](#camera)
- [Custom properties](#custom-properties)
- [Room content](#room-content)
- [Objects](#objects)
- [The world script](#the-world-script)
- [Loading a room](#loading-a-room)
- [The layer table](#the-layer-table)
- [Moving between rooms](#moving-between-rooms)
- [Editing the text](#editing-the-text)
- [Errors](#errors)
- [Costs](#costs)

## The document

```json
{
  "format": "weakpixel.world",
  "version": 0,
  "name": "Forest",
  "defaultRoom": "start",
  "tileSize": { "x": 16, "y": 16 },
  "layers": [
    { "id": "sky", "kind": "image", "name": "Sky", "image": "bg/sky.png",
      "repeatX": true, "parallax": { "x": 0.2, "y": 1 } },
    { "id": "ground", "kind": "tiles", "name": "Ground", "tilesets": ["terrain", "cave"] },
    { "id": "actors", "kind": "objects", "name": "Actors", "ySort": true },
    { "id": "foreground", "kind": "objects", "name": "Foreground",
      "effect": { "shader": "shaders/heat-haze.kage", "params": [1, 0, 0, 0], "sampleBelow": true } }
  ],
  "tilesets": [
    { "id": "terrain", "source": "tiles/terrain.tsj" },
    { "id": "cave", "source": "tiles/cave.tsj" }
  ],
  "editor": {
    "worldGrid": { "cellSize": { "x": 16, "y": 16 }, "origin": { "x": 0, "y": 0 } },
    "defaultLayer": "actors",
    "layerGrids": { "actors": { "cellSize": { "x": 8, "y": 8 }, "origin": { "x": 0, "y": 0 } } }
  },
  "rooms": [
    {
      "id": "start",
      "name": "Start",
      "position": { "x": 0, "y": 0 },
      "size": { "x": 640, "y": 360 },
      "layers": {
        "ground": { "cellOrigin": { "x": 0, "y": 21 }, "width": 4, "height": 1,
                    "tiles": [0, 1, { "set": "cave", "id": 2 }, { "id": 3, "flip": ["horizontal"] }] }
      },
      "objects": [
        { "id": "player", "layer": "actors", "components": {
            "Transform": { "Pos": { "X": 48, "Y": 320 }, "Rot": 0, "Scale": { "X": 1, "Y": 1 } },
            "Sprite": { "ID": "chars/player.png", "Layer": 0 } } },
        { "id": "to-loft", "components": {
            "Transform": { "Pos": { "X": 624, "Y": 300 }, "Rot": 0, "Scale": { "X": 1, "Y": 1 } },
            "RoomExit": { "Target": "loft", "World": "", "Spawn": "from-start", "Size": { "X": 16, "Y": 48 },
                          "Trigger": 0, "Action": "", "Transition": "" } } }
      ]
    },
    {
      "id": "loft",
      "position": { "x": 640, "y": 0 },
      "size": { "x": 320, "y": 360 },
      "layers": { "sky": { "image": "bg/loft-sky.png" } },
      "objects": [
        { "id": "from-start", "components": {
            "Transform": { "Pos": { "X": 16, "Y": 300 }, "Rot": 0, "Scale": { "X": 1, "Y": 1 } },
            "SpawnPoint": { "Name": "from-start" } } }
      ]
    }
  ]
}
```

| Field | Meaning |
| --- | --- |
| `format`, `version` | Always `"weakpixel.world"`; the version is 0 and changes without compatibility code until the first release |
| `name` | A label for editors |
| `defaultRoom` | The room `LoadRoom` loads for the room id `""`. Must name a room |
| `tileSize` | The cell size of every tile layer of every room, in pixels |
| `camera` | Optional. The [camera block](#camera) every room inherits |
| `borders` | Optional. `"open"` lets a traveler walk from one room into the next across an edge that two open rooms share; `"slide"` does too, but the view stays in the room and slides to the next one; `"closed"`, the default, does not. Every room inherits it ([open borders](rooms.md#open-borders)) |
| `script` | Optional. The [script library](scripting.md#script-libraries) that says what is in the world, as its folder: `"forest/lib/setup"` ([the world script](#the-world-script)) |
| `props` | Optional. The world's [custom properties](#custom-properties) |
| `layers` | The world's layers, back to front, each of one kind; every room uses exactly these ([layers](#layers)). At most 100 |
| `tilesets` | `id` (the name tile layers and cells use) and `source`, the asset key of an external `.tsj` or `.tsx` tileset ([tiled.md](tiled.md#tilesets)). On a tile layer its tiles should [fit the world's tile size](#the-tile-grid) |
| `editor` | Data only editors read: the world grid, the default layer of new objects and per-layer snap grids. The runtime ignores it |
| `rooms` | Every room of the world. A room is never a file of its own |

A room has an `id` (unique in the world), an optional `name`, its `position` in world pixels (top-left corner, may be negative), its `size`, an optional [`camera`](#camera) block, optional `borders` that go over the world's, optional [`props`](#custom-properties), optional [`effects`](#a-rooms-own-effects), its `layers` (its [content](#room-content) of the world's tile and image layers) and its `objects`.

A tileset file that is missing or cannot be loaded does not fail the world or its rooms: the cells of that tileset draw as placeholder tiles, the other cells draw as usual, and the tileset's own load error is reported once ([missing tilesets and images](tilemaps.md#missing-tilesets-and-images)). `World.Tilesets[i]` is then a failed handle (`TilesetStore.Err` says why). The same holds for an image of an image layer and an effect shader.

Asset keys in the document (tileset sources, images, shaders, prefabs, component asset fields) are relative to the asset root, as in [GOD documents](game-objects.md). The asset library's reference scan, `packages.<name>.uses` fences and packs treat a world like any other document ([asset-library.md](asset-library.md)).

## Layers

`layers` is the world's draw order, back to front. Every room uses exactly these layers and only places content on them; a room cannot add, reorder or restyle a layer, except for [its own effects](#a-rooms-own-effects). `id` is the stable key, `name` the editor label, and `kind` (required) says what a room puts on the layer:

| Kind | A room places | Layer fields |
| --- | --- | --- |
| `tiles` | Painted cells | `tilesets` (required: one or more world tileset ids, in order), `collisionCategory`, `oneWay`, `dataOnly`, `chunked`, and the draw options |
| `image` | One picture | `image` (the default picture, a sprite key), `repeatX`, `repeatY`, `scroll`, and the draw options |
| `objects` | Game Objects whose `layer` names it | `ySort`, `screen` |

The draw options are `offset`, `opacity`, `tint`, `parallax`, `shader` and `shaderParams`, as in [tilemaps.md](tilemaps.md#the-map-value); they apply in every room. A field of another kind is an error, and so is a layer without a kind. A layer of any kind can carry [`props`](#custom-properties).

**A picture that moves by itself.** `"scroll": { "x": 12, "y": 0 }` on an image layer moves its picture 12 pixels per second to the right, for drifting clouds. The picture repeats along an axis it scrolls on. The scroll is the same in every room, and two rooms with the same picture show it at the same place, so it goes on when the hero walks from one to the other. For a view in one room only, place a [`ParallaxPanel`](components.md#parallaxpanel).

**Visibility.** `visible` (any kind, default `true`) says whether the layer is drawn when a room loads. A hidden layer still spawns its tiles, image and objects (collision, queries and scripts see them); only drawing is off, for the whole band. Game code turns a layer on or off at run time:

```go
e.SetWorldLayerVisible("fx", false) // hide the band of the installed world's layer "fx"
shown := e.WorldLayerVisible("fx")
```

Scripts call `room.SetLayerVisible("fx", false)` and `room.LayerVisible("fx")`. The setting lasts while the world stays installed, across its rooms, and starts again from the file when another world installs or a [reload](#loading-a-room) changes the layer's `visible`. It costs one bit per render layer and no work per entity: the renderer drops items on hidden layers when it sorts ([LayerConfig.SetHidden](rendering.md#hidden-layers)). The editor's eye is a [separate flag](editor.md) that never changes the file.

| Panic | When |
| --- | --- |
| `game: SetWorldLayerVisible: unknown layer "<id>"` | No installed world, or a layer id it does not have |

**Changing an effect.** The `effect` of a layer (in the table below) is a start value too: game code changes it while the game runs, for a storm, nightfall or a haze that grows. Scripts set one number of the shader's `Params` (0 is `Params.x`, 3 is `Params.w`) or the clear color, and read a number back to ease from it:

```go
// Rougher water: ease the wave height towards 6 pixels.
func Update(self, dt) {
	now := room.LayerParam("water", 0)
	room.SetLayerParam("water", 0, math.Lerp(now, 6, dt))
}

// Night: the light map's clear color is the ambient light.
room.SetLayerClear("lights", rgba(40, 40, 70, 255))
```

| Script | Go | Does |
| --- | --- | --- |
| `room.SetLayerParam(id, i, v)`, `LayerParam(id, i)` | `e.SetWorldLayerParam(id, i, v)`, `WorldLayerParam(id, i)` | Set and read one number of `Params` |
| `room.SetLayerClear(id, color)`, `LayerClear(id)` | `e.SetWorldLayerClear(id, color)`, `WorldLayerClear(id)` | Set and read the clear color |
| `room.SetLayerGlow(id, strength)`, `LayerGlow(id)` | `e.SetWorldLayerGlow(id, strength)`, `WorldLayerGlow(id)` | Set and read the strength of the [glow](#a-layer-that-glows); 0 is none |
| `room.ResetLayer(id)` | `e.ResetWorldLayer(id)` | Take back every change of the layer, its visibility too |
| | `e.ResetWorldLayers()` | The same for every layer |

Go code changes any other option of the layer's [group](post-processing.md#layer-groups), except its range, through `WorldLayerGroup`:

```go
if g, ok := e.WorldLayerGroup("water"); ok {
	o := e.Groups().Options(g)
	o.Blend = render.BlendAdditive
	e.Groups().Set(g, o)
}
```

A change lasts as long as one of the visibility: across the rooms of the world, until another world installs or a reload changes the layer's `effect`. For a room that needs an effect of its own, such as a darker cave, write [its own effects](#a-rooms-own-effects) in the file: a script that sets them in `RoomEnter` runs only after the transition, so the room would show the old values first. The layer needs an `effect` in the file: a script call on a layer without one, on an unknown layer or without a world is an error, the Go methods panic, and `WorldLayerGroup` reports false. That also holds for a layer that only rooms give an effect: [the calls for the active room](#a-rooms-own-effects) are for those. The calls allocate nothing. The level editor takes every change back when Play stops.

| Panic | When |
| --- | --- |
| `game: <Method>: unknown layer "<id>"` | A method of the table above: no installed world, or a layer id it does not have |
| `game: <Method>: layer "<id>" has no effect` | The same, except the resets, for a layer without an `effect` in the file |
| `game: <Method>: param <i> is not in 0..3` | `SetWorldLayerParam`, `WorldLayerParam` |

### A layer that glows

With `glow` in its `effect`, the bright parts of a layer shine over what is around them: torches, neon signs, lava or magic. Equally bright things on other layers, such as a white wall, stay crisp.

```json
{ "id": "lights", "kind": "objects", "effect": { "glow": { "threshold": 0.5, "strength": 1.5, "radius": 1 } } }
```

| Field | Range | Meaning |
| --- | --- | --- |
| `threshold` | 0 to 1, default 0.7 | The brightness above which a pixel glows. It is the largest of red, green and blue |
| `strength` | 0 to 10, default 1 | Scales the glow; 0 is none |
| `radius` | 0 to 4, default 1 | How far it reaches: 1 is about 8 pixels each way |

- `"glow": {}` is a glow with the defaults.
- Layers in front of the layer cover its glow. It is added to the picture whatever the effect's `blend` is.
- It is made of the layer as it is before the effect's `shader`, so what only the shader draws does not glow.
- [An effect over several layers](#one-effect-over-several-layers) glows as one picture.
- [A room](#a-rooms-own-effects) can set its own `glow`, all three fields at once, and turn it off with `"glow": { "strength": 0 }`. Its values ease between rooms with an open border.
- It costs five draws a frame per layer that glows, most of them small. For a glow of the whole screen use [bloom](post-processing.md#bloom).

### One effect over several layers

An effect normally covers its own layer. With `effectFrom` it also covers the layers behind it, down to the named one, and draws them all as one picture: water with a back and a front layer that ripples once, or a fog that bends ground, plants and actors together.

```json
{ "id": "water-back", "kind": "tiles", "tilesets": ["water"] },
{ "id": "fish", "kind": "objects" },
{ "id": "water-front", "kind": "tiles", "tilesets": ["water"], "effectFrom": "water-back",
  "effect": { "shader": "fx/water.kage", "sampleBelow": true } }
```

- The layers it covers have no effect of their own, neither in the world nor in a room.
- `effectFrom` counts for [the effects of rooms](#a-rooms-own-effects) too, so a room can change the effect of all of them, and it can stand on a layer that only rooms give an effect.
- Calls such as `room.SetLayerParam` name the layer that has the effect.
- A hidden layer is left out of the picture. The effect stops when all of its layers are hidden.
- An edit of the layer list keeps the layers together: see `MoveLayer` under [Editing the text](#editing-the-text).

### A room's own effects

A room can have its own effect on any layer while it is the active room: a dark crypt in a bright world, a fog that only the swamp has, or no water effect in a dry cave.

```json
"rooms": [
  { "id": "crypt", "effects": { "lights": { "clear": "#101018" } } },
  { "id": "swamp", "effects": { "fog": { "shader": "fx/fog.kage", "params": [0.4, 0, 0, 0], "sampleBelow": true } } },
  { "id": "cave", "effects": { "water": { "off": true } } }
]
```

`effects` is keyed by layer id. An entry has the fields of a layer's `effect`, and what it leaves out is the world's. The layer needs no `effect` in the world: the entry then starts from an empty one.

| Field | Meaning, and how to set nothing where the world has something |
| --- | --- |
| `shader` | The room's shader; `""` for none. The world's `params` are for the world's shader, so `params` that are absent beside a `shader` are zero |
| `params` | All four numbers |
| `blend` | `"normal"` is the default |
| `clear` | `"#00000000"` is transparent |
| `sampleBelow` | `false` turns it off |
| `glow` | `{ "strength": 0 }` turns it off |
| `off` | `true` shows no effect in this room. No other field may be set beside it |

- **The room wins.** While the room is active it shows its own effect, whatever the calls above set: they change and read the world's value. So night can fall while the hero is in the crypt, and it shows once the hero is outside.
- **When it changes.** With the [room director](rooms.md) the effects change at the swap of a transition, so the new room never shows with the old look. Across [open and slide borders](rooms.md#open-borders) they change for the whole screen when the hero enters the room, also for the part of the old room still in view, and ease there: within half a second (`Config.EffectEase`), or as long as the slide takes.
- **What eases.** `params`, `clear` and `glow` move to the new values, and turn back from where they are when the hero does. An effect without a shader, such as a darkness with `"blend": "multiply"`, also fades in and out where the other room has none. Another shader or blend mode shows at once, and so does an effect with a shader that the other room does not have. To ease one, such as a fog in one room, give the layer the shader in the world with `params` that make it invisible, and let the room set its own `params`
- **Without the director**, the last room that spawned without `SpawnOptions.KeepEffects` is the active one. `Engine.ApplyRoomEffects(r)` picks another loaded room, and `Engine.EaseRoomEffects(r, seconds)` does so over time. When the active room unloads, the last loaded room that was active before takes over, or else the world's effects show.
- **A reload** changes the effects of the active room at once.
- **Loading.** The shaders of all rooms load with the world, so a room shows its effect from its first frame. A layer draws straight to the screen in a room without an effect on it, at no cost.

**Changing it while the room is active.** These calls change what the active room shows, for a storm that grows in one room:

```go
// The storm in the swamp: ease the fog's strength towards 1.
func Update(self, dt) {
	now := room.OwnLayerParam("fog", 0)
	room.SetOwnLayerParam("fog", 0, math.Lerp(now, 1, dt))
}
```

| Script | Go | Does |
| --- | --- | --- |
| `room.SetOwnLayerParam(id, i, v)`, `OwnLayerParam(id, i)` | `e.SetRoomLayerParam(id, i, v)`, `RoomLayerParam(id, i)` | Set and read one number of the `Params` the room shows |
| `room.SetOwnLayerClear(id, color)`, `OwnLayerClear(id)` | `e.SetRoomLayerClear(id, color)`, `RoomLayerClear(id)` | Set and read the clear color the room shows |
| `room.SetOwnLayerGlow(id, strength)`, `OwnLayerGlow(id)` | `e.SetRoomLayerGlow(id, strength)`, `RoomLayerGlow(id)` | Set and read the strength of the glow the room shows |
| | `e.RoomLayerEffect(id)` | Reports whether the layer shows an effect in the active room |

They work on every layer that shows an effect in the active room, the room's own or the world's, and never change the world's value. A change ends when another room becomes the active one, and entering the room again starts from the file. `room.ResetLayer`, a reload that changes the room's entry and Stop in the level editor take it back too. The active room is the one the hero is in, not the one of the object whose script calls. The calls allocate nothing.

| Panic | When |
| --- | --- |
| `game: ApplyRoomEffects: not a spawned room` | `nil`, a document without a world, a room that has not spawned, or an unloaded one |
| `game: <Method>: unknown layer "<id>"` | A `RoomLayer` method of the table: no installed world, or a layer id it does not have |
| `game: <Method>: layer "<id>" has no effect in the active room` | The same, for a layer that shows none |
| `game: <Method>: param <i> is not in 0..3` | `SetRoomLayerParam`, `RoomLayerParam` |

### Bands and layer fields

Layer `i` owns the 100 render layers `[100*i, 100*i + 99]`, called its **band**. The band's base `100*i` is sublayer 0. Tile and image layers draw at their band's base; objects draw at `base + Layer` ([objects](#objects)). World content therefore uses render layers 0 to 9999. Negative render layers and those from 10000 up belong to the game; a world never touches them. For a HUD, dialogs or menus, use a [screen layer](screen-layers.md) of the world.

| Layer field | Effect |
| --- | --- |
| `ySort: true` | Objects layers only. `render.LayerOptions{YSort: true}` on all 100 sublayers of the band. Sublayers never interleave by Y; items in one sublayer sort by their `SortY` ([draw order](rendering.md#draw-order)) |
| `screen: true` | Objects layers only. A [screen layer](screen-layers.md): everything on it is fixed to the screen, its positions are screen positions, and what a room places on it shows only while that room is the current one |
| `effect` | Any kind. One [layer group](post-processing.md) over the whole band: `shader`, `params`, `blend`, `clear`, `sampleBelow` and [`glow`](#a-layer-that-glows) as in `render.GroupOptions`. The shader also runs while nothing is on the layer, except on a [screen layer](screen-layers.md#the-effect), and not while the layer is hidden. Without `effect` the band draws straight to the screen |
| `effectFrom` | Any kind. The id of a layer further back: the effect then covers [that layer, this one and all between them](#one-effect-over-several-layers) |
| `dataOnly: true` | Tile layers only. The layer is part of each room's `Map` (queries, collision) but never spawned or drawn |
| `chunked: false` | Tile layers only, default `true`. Draws the layer tile by tile instead of in [pre-rendered chunks](tilemaps.md#chunk-pre-rendering), which costs more: for a shader that works on each tile by itself |

Reordering `layers` moves every band by multiples of 100 and changes no room content. Game code never writes band numbers: it looks them up by id in the [layer table](#the-layer-table).

### The tile grid

`tileSize` is one grid for the whole world: every tile layer of every room uses it. In a world with a tile layer, two rules keep tiles inside its cells:

- **Rooms sit on whole tiles.** The `position` and `size` of every room, and the cell size and origin of `editor.worldGrid`, are multiples of `tileSize`.
- **Tilesets fit the cell.** The tiles of every tileset on a tile layer are exactly `tileSize` large (in an image collection, every image), without a `tileoffset`. A tileset with `tilerendersize` `grid` fits at every size, because its tiles are scaled to the cell. For larger art, cut it into tiles of `tileSize`, or place it as an object.

Objects are free: they can be at any position.

The level editor and the [`worldedit` functions](#editing-the-text) keep rooms and the world grid on whole tiles. A world that breaks a rule still loads and draws: the level editor warns about its rooms and its world grid, and [`wpix assets check`](../tools.md#assets) about these and its tilesets. A layer's `offset` is a draw option and may be any value.

In Go, `worldfile.File` has `HasTiles`, `WholeTiles(v)` and `OffTiles()` (an error for each value off the grid), and `tiled.Tileset` has `FitsCell(w, h)`.

## Camera

A world and each of its rooms can carry a `camera` block that sets how the [follow camera](camera.md) behaves while the room is loaded. Every field is optional, and so is the block.

```json
{
  "camera": { "mode": "smooth", "zoom": { "mode": "fit", "integer": true }, "blend": 0.4 },
  "rooms": [
    { "id": "start", "camera": { "mode": "static", "anchor": { "x": 480, "y": 90 } } },
    { "id": "loft", "camera": { "axes": "x", "zoom": { "mode": "fixed", "value": 2 } } },
    { "id": "yard", "camera": { "mode": "spring", "spring": { "damping": 0.7 }, "lookAhead": { "on": true, "distance": 40 } } }
  ]
}
```

| Field | Values | Sets |
| --- | --- | --- |
| `mode` | `default`, `smooth`, `deadzone`, `spring`, `lookahead`, `static` | `Rig.Mode` ([modes](camera.md#modes)) |
| `axes` | `both`, `x`, `y` | `Rig.Axes` ([axes](camera.md#following-one-axis)) |
| `anchor` | `{ "x", "y" }`, pixels from the room's top-left corner; only in a room's block. Absent is the room's center | `Rig.Anchor` (mode `static`, [static camera](camera.md#static-camera)) |
| `zoom` | `{ "mode", "value", "integer" }`; `mode` is `manual`, `fixed`, `fit`, `fill`, `fit-width` or `fit-height`, and `value` is the zoom of `fixed` | `Rig.Zoom` ([zoom policy](camera.md#zoom-policy)) |
| `blend` | seconds, 0 or more | `Rig.Blend` ([blending](camera.md#blending)) |
| `smooth` | `{ "time" }`, seconds | `Rig.Smooth` (modes `smooth`, `lookahead`) |
| `deadZone` | `{ "on", "size": { "x", "y" } }`; `on` adds the stage to another mode, `size` is the window's full size in pixels (the rig takes half) | `Rig.DeadZone` |
| `spring` | `{ "frequency", "damping" }`, Hz and ratio | `Rig.Spring` (mode `spring`) |
| `lookAhead` | `{ "on", "distance", "time", "minSpeed" }`; pixels, seconds, pixels per second | `Rig.LookAhead` |
| `teleport` | pixels, 0 or more; 0 is off | `Rig.TeleportDistance` |

Every field of these objects is optional, and a value of 0 means the engine's default ([parameters](camera.md#parameters-and-defaults)), except `teleport` and `on`, where 0 and `false` turn the feature off. Bounds, shake and the offset are not part of the block: the bounds are the room's rectangle. A part of a room gets its own camera from a [camera zone](camera.md#camera-zones).

**Which value wins.** A field is resolved from the top: the game's own settings (`Config.CameraRig`, or what the game set before the first room), then the world's block, then the room's block, then the [zone](camera.md#camera-zones) the target is in, then what [`SetCameraFollow`](camera.md#changing-the-camera-while-the-game-runs) changed. A field a block does not set inherits. `zoom` merges as one unit: a room that sets `zoom` replaces the world's whole `zoom` (its mode, value and `integer`), because they only make sense together. `smooth`, `deadZone`, `spring` and `lookAhead` merge field by field, so a room that sets only `spring.damping` keeps the world's `spring.frequency`, and `"deadZone": { "on": false }` turns off a dead zone the world turned on; only a dead zone's `size` is replaced as one unit. `"mode": "manual"` and `"blend": 0` are values, so a room can turn the world's policy or easing off.

**When it applies.** The engine applies the block when a room spawns, with or without the room director, so `LoadRoom` alone behaves the same as a room entered through an exit:

- The rig gets the resolved settings (`Rig.SetSettings`) and the room's rectangle (`position` plus `size`) as `Rig.Bounds`, and snaps.
- When the last room unloads, the game's own settings come back. The bounds stay.
- When another room spawns while the first is loaded (the director loads the next room before it unloads the old one), the newest room's settings apply, and unloading the room that applied them hands the rig to another loaded room, if there is one.
- A reload of the world (a changed file, or new text from `SetWorldData`) applies the settings again without a snap, so `blend` eases the change. Bounds the game set after the spawn stay. Everything that reads a spawned room's camera block or size later (`Room.Camera`, `ApplyRoomCamera`, `SetCameraBase`, an unload handing the rig to another room) uses the world's latest version, not the text the room spawned from.
- Code has the last word: the director's `OnEnter` runs after the settings are applied, and what it sets stays until the next room or reload.

**Control from code.**

| API | Does |
| --- | --- |
| `Config.NoRoomCamera` | Applies nothing: neither the blocks nor the room's bounds nor camera zones |
| `Room.Camera()` | The settings a room asks for: `CameraBase()` with the world's and the room's block merged over it. The zero `Settings` for a document without a world, and before the room's world is Ready |
| `Engine.CameraBase()`, `SetCameraBase(s)` | The game's own settings. `SetCameraBase` changes them for the rig now (no room applied) or under the loaded room (the room's block stays on top, applied without a snap) |
| `Engine.SetCameraFollow(block)`, `ResetCameraFollow()` | Puts fields of a block over everything while the game runs, and takes them back ([camera](camera.md#changing-the-camera-while-the-game-runs)) |
| `Engine.ApplyRoomCamera(r)` | Makes the room `r` the one the rig uses, as if it had just spawned (settings, bounds, snap); also with `NoRoomCamera`. For several rooms loaded at once |
| `Engine.EnterRoomCamera(r)` | The same without the snap: `blend` eases the new bounds and zoom. For a target that moves from one loaded room into another |
| `tilemap.SpawnOptions.KeepCamera` | Loads a room beside the current one: it spawns without touching the camera |
| `tilemap.SpawnOptions.Gradual`, `Room.Hurry()` | Reads the objects of the room over several ticks, for at most `Config.CommitBudget` in each; `Hurry` ends that when the player waits for the room |
| `tilemap.SpawnOptions.Complete` | Spawns the room only when every asset it names is loaded or has failed. An asset of a component that also refers to an entity is found at the spawn and may load after it (`Room.Done`) |
| `game.CameraSettings(base, block)`, `CameraAnchor(room, anchor)` | The conversion of a merged block over `base`, and of its anchor, for tools |

| Panic | When |
| --- | --- |
| `game: ApplyRoomCamera: not a spawned room`, `game: EnterRoomCamera: not a spawned room` | `nil`, a document without a world, a room that has not spawned, or an unloaded one |

A game that sets settings in the middle of a room (`Rig.SetSettings`, or a field of the rig) keeps them until the next room or reload, or until the target walks into or out of a camera zone.

**Validation.** An unknown mode, axes or zoom mode, a `zoom` without a `mode`, an `anchor` in the world's block, a `fixed` zoom without a positive `value`, and a negative `blend`, `teleport`, stage time, distance, frequency, damping, speed or size are errors named by path, for example `rooms[loft].camera.zoom.value`.

## Custom properties

A world, each of its layers and each of its rooms can carry `props`: values of your own that the engine passes to the game and gives no meaning.

```json
{
  "props": { "chapter": 2, "music": "audio/forest.ogg" },
  "layers": [
    { "id": "ground", "kind": "tiles", "tilesets": ["terrain"], "props": { "friction": 0.8 } }
  ],
  "rooms": [
    { "id": "cave", "props": { "music": "audio/cave.ogg", "dark": true } }
  ]
}
```

A value is a string, a number or a bool. A color is a string like `"#ff8800"`. `null`, a list, an object, an empty name and a name used twice are errors.

```go
music, ok := r.Props().String("music")               // r is a *game.Room
chapter, ok := r.WorldProps().Int("chapter")
friction, ok := r.LayerProps("ground").Float("friction")
```

| API | Returns |
| --- | --- |
| `Room.Props()` | The room's properties: the world's with the room's own over them |
| `Room.WorldProps()` | The world's alone |
| `Room.LayerProps(id)` | A layer's. They are the same in every room; empty for an unknown layer |

All three are empty until the room has spawned. They return `worldfile.Props`, a list in file order with the getters `String`, `Int`, `Float`, `Bool`, `Color` and `Get`. A getter's `ok` is false when the property is missing or has another type. `Int` accepts a number without a fraction, `Float` any number, `Color` a string `#rrggbb` or `#rrggbbaa`. Reading allocates nothing.

Scripts call `room.Prop(name)`, `room.WorldProp(name)` and `room.LayerProp(layer, name)` for the current room, and get `nil` for a missing property ([scripting](scripting.md)).

- **Rooms inherit, name by name.** In the example the cave has its own `music` and the world's `chapter`. A room can replace a property but not remove one.
- **Read-only while the game runs.** State that changes, such as an opened door, belongs in components or resources. A reload of the world brings its new values to the rooms that are loaded.
- **A property loads nothing.** An asset file in a property is its key, relative to the asset root; the game loads it. The asset library finds the key, so it is packed with the world.

Properties of a single tile are in its tileset ([tile properties](tiled.md#tile-properties)).

## Room content

A room's `layers` is an object keyed by world layer id. A tile or image layer without an entry is empty in that room (an image layer shows its default `image`, if it has one). Objects layers have no entry: a room's objects name their layer themselves.

| Entry for | Fields |
| --- | --- |
| A tile layer | `cellOrigin`, `width`, `height` and a row-major `tiles` array of exactly `width*height` entries |
| An image layer | `image`, the picture of this room; it replaces the layer's default |

**Cells.** A `tiles` entry is `null` (empty), a zero-based tile id of the layer's **first** tileset, or `{ "set": "<tileset id>", "id": n, "flip": ["horizontal", "vertical", "diagonal"] }`. `set` picks another tileset of the layer's `tilesets` and may be left out for the first one; `flip` takes any subset of the flips ([flips](tilemaps.md#flips)). Cell `(x, y)` sits at room-local `(cellOrigin + (x, y)) * tileSize` plus the layer's `offset`, anchored like every tile ([placement](tilemaps.md#placement-and-coordinates)). Cells of several tilesets in one layer draw and collide like those of one.

**Images** are placed at the room's corner plus the layer's `offset`, with the layer's `repeatX`, `repeatY` and `scroll`.

**Collision.** `collisionCategory` on a tile layer names the [collision category](collision.md#names) of its solid tiles, the same word that a collider has in `ReactsTo`. It needs no list. `LoadRoom` builds a [collision grid](tilemaps.md#collision-grid) from that layer's cells in the room, with the tile shapes of whichever tileset each cell uses (exact shapes included), places it at the room's position (`NewCollisionGridAt`, negative positions too) and adds it to `collision.SpaceOf(e.World())` with that category; unloading the room removes it. A world without such layers creates no `Space`, so collision stays opt-in. `worldmap.AddCollision(w, m, world, pos)` does the same without `game.Engine` and returns a `*RoomCollision` with `Grids()` and `Remove()`. A `dataOnly` tile layer with `collisionCategory` is invisible collision terrain, painted in each room like any tile layer:

```json
{ "id": "walls", "kind": "tiles", "tilesets": ["terrain"], "collisionCategory": "wall", "dataOnly": true }
```

**Walls, water and spikes in one layer.** A tile can have a category of its own: the reserved property `collisionCategory` of the tile in its tileset ([reserved tile properties](tiled.md#reserved-tile-properties)). The layer decides *whether* its tiles collide, a tile decides *what* it is:

| Tile layer | Tile | The tile collides as |
| --- | --- | --- |
| `"collisionCategory": "wall"` | no property | `wall`, where it has a collision shape |
| `"collisionCategory": "wall"` | `collisionCategory` is `hazard` | `hazard` and not `wall`; the whole tile when it has no collision shape |
| none | with or without | nothing: the layer is decoration |

A layer has one collision grid per category (`tilemap.NewCategoryGrids`), so a hero gets one `Enter` for the walls and one for the spikes, also while touching both. Bodies slide over the seam between two categories as over any other. `oneWay` counts for every category of the layer. A property of another type than string, or an empty one, on a tile that the room uses is an error and the room does not load.

**One-way tiles.** `oneWay` makes the solid tiles of such a layer block from one side only, for [physics](physics.md#one-way-platforms): `"up"` is a platform the hero jumps through from below and lands on, and `"down"`, `"left"` and `"right"` block from those sides. It counts for the whole layer, so paint platforms on a layer of their own, one tile high. A body with `DropThrough` falls through.

```json
{ "id": "platforms", "kind": "tiles", "tilesets": ["terrain"], "collisionCategory": "wall", "oneWay": "up" }
```

In one band, the tile or image layer draws before objects of the same sublayer (tile extraction runs before sprite extraction); a tile, image or objects layer later in the list draws over it.

## Objects

A room's `objects` is one [GOD document](../god/game-object-definition.md#document): one scope for entity references and ids unique in the room. A record is a GOD object record plus an optional `layer`, the id of an `objects` layer of the world. The loader removes `layer` and hands the rest to `god`.

- **Objects that draw nothing** (exits, spawn points, triggers, script-only objects) need no `layer`.
- **An object that draws** (`Sprite`, `NineSlice`, `ParallaxPanel`, `Label` or `ParticleEmitter`, also from its prefab) needs a `layer`; without one the room fails to load.
- **The authored `Layer` is a sublayer offset.** At spawn, after prefab expansion and before any system runs, every drawn component of a root (no `hierarchy.Parent`) or of a `LayerAbsolute` child gets `base + Layer`. An offset outside 0 to 99 fails the room.
- **Relative children are left alone.** The [hierarchy](hierarchy.md#draw-layer) derives a `LayerRelative` child's layer from its parent plus `LayerOffset`, as everywhere. A chain of offsets that leaves the band is not checked.
- **Outside the room** an object goes on as inside: it moves, collides, runs its scripts and draws, except that a [`ParallaxPanel`](components.md#parallaxpanel) is cropped at the border. It belongs to its room wherever it is, and goes when the room unloads. An object that code or a script spawns belongs to no room and stays until something despawns it.
- **Prefab instances.** The record's `layer` applies to the instance's root and its `LayerAbsolute` parts, so the prefab's own order (a shadow under the body, a sword over the hero) survives:

```json
{ "id": "chest", "layer": "actors", "prefab": "prefabs/chest.prefab.json", "components": {} }
```

- **Position.** A root object's `Transform.Pos` is relative to the room's top-left corner. The engine adds the room's `position` when it loads the object. A root on a [screen layer](screen-layers.md), or with [`ScreenSpace`](components.md#screenspace), uses logical screen pixels instead. At `(4, 6)` it stays four pixels from the left and six from the top, even in a room at `(640, 0)`. Remove any offset you added to compensate for the room's position. Children follow their parent through the hierarchy.
- **References across bands** work: `layer` changes where an object draws, not its reference scope.

## The world script

A world can name a [script library](scripting.md#script-libraries) that builds what is in it: the hero, the status display, the music.
The game then needs no hero placed in a room, and every world can have another one.

```json
"script": "forest/lib/setup"
```

```go
// forest/lib/setup/setup.gs
package setup

import "global/lib/progress"

func Enter(from, spawn) {
	prefab.Spawn("global/hero.prefab.json", comp.game.Health{Value: progress.Health})
	prefab.SpawnOnLayer("global/status.prefab.json", room.Layer("status"))
}

func Leave(to) {
	for e := range world.Query(comp.RoomTraveler, comp.game.Health) {
		progress.Health = e.Health.Value
	}
}
```

| Function | Runs |
| --- | --- |
| `Enter(from, spawn)` | When the game enters the world, behind the covered screen, with the first room there. `from` is the key of the world left, `""` at the start, and `spawn` the name of the spawn point the hero arrives on |
| `Leave(to)` | When the game leaves the world, with everything of it still there. `to` is the key of the next world |

Both are optional, and neither runs between rooms of one world.
A `RoomTraveler` that `Enter` spawns is placed on the spawn point.

**Every world starts empty**, with a script or without one: nothing that lived in the last world comes along ([several worlds](rooms.md#several-worlds)).
What must cross is data, in a [resource](scripting.md#declaring-a-resource-in-a-library) or a variable of a library.
Keep that library in `global/`: the variables of a library of a package that only one world uses start anew when the package unmounts.
A world without a script gets its hero from a room: the one entered, or else the world's default room.

The world is entered once the library and the assets its scripts name are loaded, so a prefab is there when `Enter` spawns it.
A library that is missing or fails goes to `OnError` with the key of the world, and the world opens without it; `wpix assets check` finds a missing one before that, and functions with other parameters.
In the level editor the script runs in Play only, so while you edit a room you see its spawn points and not the hero.

Go games have the same moments in [`Config.OnEnterWorld` and `OnLeaveWorld`](rooms.md#config).
The recipe [A hero for each world](../recipes/hero-per-world.md) has a whole example.

## Loading a room

```go
r, err := e.LoadRoom("forest.world.json", "start", tilemap.SpawnOptions{})
if err != nil {
	log.Fatal(err)
}
// once it has spawned, the camera bounds are the room's rectangle (see Camera)
```

`LoadRoom(worldKey, roomID, opts)` loads one room and returns a `*game.Room`. `roomID` `""` loads the world's `defaultRoom`.

- **Two scopes.** The world document and its tilesets load into a **world scope** shared by every loaded room of that world. The room's own assets (its `Map`, images, prefabs, component assets) load into the room's scope. `UnloadRoom` releases the room; the world scope is released with the last room of that world. Moving between rooms of one world therefore never reloads its tilesets.
- **The map.** The world's tile and image layers, filled with the room's content, become the asset `<worldKey>#<roomID>`, a `tilemap.Map`, spawned at the room's `position`. Each drawn layer goes to the base of its band; `dataOnly` layers spawn nothing. `opts.Pos`, `opts.BaseLayer` and `opts.LayerFor` are ignored, because bands decide the layers.
- **Objects** spawn as one GOD document once the map spawns and the room's prefabs are Ready, with the layer resolution and position above.
- **Camera.** When the room spawns, the engine applies the [camera blocks](#camera) and the room's rectangle as the camera bounds.
- **Several rooms at once.** Rooms of one world can be loaded side by side; load the ones beside the current room with `SpawnOptions.KeepCamera` and `KeepEffects`. A repeating or parallax layer is not confined to its room, so let only one room draw its own ([`TileLayer.NoBackdrop`](tilemaps.md#spawning-and-draw-order)).
- **Layers.** When the room spawns, the engine installs its world's [layer table](#the-layer-table) into `Engine.Layers` and `Engine.Groups`, replacing the previous world's (its Y-sort cleared and its effect groups removed). Unloading the last room of the installed world uninstalls it.
- **Reloading the layers.** A reload of the installed world changes `visible`, `ySort` and `effect` under the spawned rooms at once. Only a layer whose setting differs in the new text starts from the file again; the others keep what the game changed, so painting a tile does not end the night. Added, removed or reordered layers take effect when the next room spawns, because the spawned entities are in the old bands. A new effect that overlaps a layer group of the game goes to `Config.OnAssetError`, and the layers stay as they are.
- **Packages.** With an [asset library](asset-library.md#engine), `LoadRoom` first mounts the world's package and the packages it uses, and holds the packs in the world scope, so a second room of the same world mounts nothing. With loose files it starts at once; from a pack the room spawns in the assets stage of the tick in which the packs are mounted.
- **The room.** The methods of `game.Room` are listed in [engine.md](engine.md#rooms). `Room.LayerTable()` is the room's world layers.

**Text instead of the file.** A tool that holds a world's text ahead of the saved file (an editor with unsaved edits) calls `e.SetWorldData(worldKey, data)`: the asset server then reads the world document from `data` instead of `Config.FS`, until it is called again (`nil` goes back to the file). The text is copied. A loaded World and the loaded maps of its rooms reload from a new text at the next `Update`, as when the file changes on disk; the same text again reloads nothing. Only the asset server sees the text: code that reads `Config.FS` itself still reads the file. `e.LoadRoomData(worldKey, roomID, data, opts)` is `SetWorldData` followed by `LoadRoom`; the room decodes the text set when it spawns and waits until the World and its map were reloaded from that text, so its map, its layers and its objects never come from two versions. `e.ReplaceRoomData(old, worldKey, roomID, data, opts)` is the same for a room that takes the place of `old`: `old` keeps showing and is unloaded in the tick the new room spawns, so no frame is blank. `opts.NoObjects` spawns a room's map without its objects and loads none of its prefabs, with `LoadRoom` and `LoadRoomData` alike.

| Panic | When |
| --- | --- |
| `game: SetWorldData "<key>": want a .world.json world` | A key without the `.world.json` suffix |
| `game: SetWorldData "<key>": Config.FS is nil` | An engine without `Config.FS` |

`tilemap.Spawn` also takes a room map directly (`tilemap.LoadMapSync(sc, "forest.world.json#start")`) for tools and tests; it then spawns with `BaseLayer`/`LayerFor` like any map, skips `dataOnly` layers and spawns no objects.

## The layer table

```go
t := e.WorldLayers()           // the installed world's table; the zero table if none
actors := t.Base("actors")     // 100 * index of "actors"
over := t.Layer("actors", 10)  // base + 10
```

Scripts call `room.Layer(id)`, which is `Base`: the way to put something a script spawns on a layer of the current world, such as a light on a [light map](post-processing.md#light-maps). Add 1 to 99 for the order within the layer. An unknown layer, or no world, is an error. Look the number up when you spawn, because another world has its layers in other places.

```go
world.Spawn(
	comp.Transform{Pos: pos, Scale: vec2(1, 1)},
	comp.ParticleEmitter{Effect: Flash, Layer: room.Layer("lights"), DespawnOnDone: true}, // Flash is a parameter: var Flash Effect
)
```

| Identifier | Meaning |
| --- | --- |
| `worldmap.Stride` | 100: render layers per band |
| `worldmap.MaxLayers` | 100: layers per world |
| `LayerTable.Base(id)` | The band's base layer |
| `LayerTable.Layer(id, offset)` | `Base(id) + offset` |
| `LayerTable.Len()`, `ID(i)`, `Index(id)` | The layers in draw order; `Index` returns false for an unknown id |

`in, err := worldmap.Install(world, layers, groups)` does what `LoadRoom` does, for code that drives the renderer without `game.Engine`: Y-sort on the bands of `ySort` layers and one layer group per band `effect`. `in.Uninstall()` undoes exactly that and `in.Table()` is the world's table. `Install` checks every effect range with `GroupConfig.Free` before it adds any group and returns an error naming the band that overlaps a group the game added; then nothing is installed. `worldmap.NewLayerTable(ids...)` builds a table without a world (tests, tools).

| Panic | When |
| --- | --- |
| `worldmap: unknown layer "<id>"` | `Base` or `Layer` with an id the world does not have |
| `worldmap: sublayer offset <n> outside 0..99` | `Layer` with an offset outside the band |

## Moving between rooms

`RoomExit.Target` is a room id of the current world, or of the world `RoomExit.World` names. The director's `Start(worldKey, roomID, spawn)` enters the first room, `GoTo(roomID, spawn, room.InWorld(worldKey))` changes worlds from code, and the layer tables swap while the screen is covered. See [rooms.md](rooms.md).

## Editing the text

`worldmap/worldedit` changes a world's text for tools and editor hosts. It imports the standard library, `worldmap/worldfile` and `jsonedit` only, so it runs without Ebiten.
Every function takes the whole world text and returns the whole new text through minimal `jsonedit` splices (indentation, key order and the other rooms keep every byte), or an error and no text.
It refuses an input that is not a valid world, and the result always validates, so a host makes one undo step of each call. Errors start with `worldedit: `.

When that text is applied, `support/worldchange` classifies the old and new
world semantically. Formatting and metadata are reused. Effects update in
place; painted tiles and room objects follow the normal in-place reload and
object-application paths. Layer topology, visibility/Y-sort band changes and
room layer geometry replace affected maps, while an overview room move moves
the existing map. The classifier is shared by the editor, engine hot reload
and MCP edit results; it is not part of the editor host protocol.

| Function | Does |
| --- | --- |
| `DuplicateLayer(doc, id, newID, content)` | Insert a copy of a layer directly in front of it, with its settings, custom properties and snap grid but no name. With `content`, the rooms' cells or picture and own effects are copied too. Objects never are: the copy of an objects layer is empty |
| `CreateLayer(doc, layer, index)` | Insert a layer at `index` (0 is the back), with its kind and the fields that are set. The id must be new and not empty, the fields must fit the kind (a tile layer lists at least one tileset), and a world has at most 100 layers. The layer is empty in every room |
| `RenameLayer(doc, id, newID)` | Rename a layer and rewrite every reference: the `layer` of objects and the room `layers` keys in every room, `editor.defaultLayer` and the key of `editor.layerGrids` |
| `MoveLayer(doc, id, index)` | Move a layer to `index`; the layers between shift one band, rooms are not touched. The layers its effect covers (`effectFrom`) go along. A layer that lands between covered ones is covered too, or refused when it has an effect of its own; when the lowest covered layer leaves, `effectFrom` names the next one |
| `SetLayer(doc, layer)` | Set every field of `layer.ID` but its id, kind and `props` (a kind never changes: delete the layer and create another). Only changed fields are written, and a zero value removes one. A tile layer may gain tilesets and reorder them; when the first tileset changes, every room's cells are rewritten so each keeps its tile. Removing a tileset that a room's cells use is refused, and the error names the rooms |
| `DeleteLayer(doc, id)` | Delete a layer and its content (below); returns what it removed |
| `SetObjectLayer(doc, room, id, layer)` | Put an object on an `objects` layer; `""` removes its layer |
| `MoveRoom`, `CreateRoom`, `ResizeRoom` | Write a room's position, add an empty room, set a room's rectangle with the `LayerShift`s and `ObjectEdit`s that keep its content in place. All of them refuse a rectangle that is off [the tile grid](#the-tile-grid), except that a room already off it can be moved and resized by whole tiles |
| `SetTiles`, `ResizeTileLayer` | Write painted cells of a room's entry for a tile layer, or replace its `cellOrigin`, size and `tiles`; the first stroke creates the entry. A cell's `Set` must be one of the layer's tilesets |
| `SetWorldCamera(doc, camera)`, `SetRoomCamera(doc, room, camera)` | Replace the world's or a room's whole [camera block](#camera); `nil`, or a block that sets nothing, removes it. An invalid block is an error and changes nothing |
| `SetRoomCameraAnchor(doc, room, at)` | Sets or, with `nil`, removes the `anchor` of a room's block and keeps the rest |
| `SetWorldBorders(doc, borders)`, `SetRoomBorders(doc, room, borders)` | Set the world's or a room's `borders`; `""` removes it |
| `SetProp(doc, target, name, value)`, `RenameProp(doc, target, name, to)` | Set, remove (`nil`) or rename a [custom property](#custom-properties) of a `PropTarget`: `{Room: id}`, `{Layer: id}` or, empty, the world. A property keeps its place |
| `SetRoomEffect(doc, room, layer, values)` | Set a room's [own effect](#a-rooms-own-effects) of a layer, the whole entry; `nil` removes it |
| `ClearRoomEffects(doc, layer)` | Remove the rooms' own effects of the layer, in every room |
| `RemoveLayerEffect(doc, layer, keepRooms)` | Remove the layer's effect in the world, with the rooms' own ones. `keepRooms` keeps those and completes them, so that these rooms look as before. `SetLayer` refuses to remove an effect while rooms have their own |
| `SetRoomImage(doc, room, layer, image)` | Set a room's picture of an image layer; `""` removes it, so the layer's default shows |
| `ClearRoomLayer(doc, room, layer)` | Remove a room's cells or picture of a tile or image layer |
| `SetObjectComponent`, `SetObjectField`, `AddObject` | Write one component (an override `{}` drops its entry), an asset field, or append an object record |
| `RoomText(doc, room)`, `EditRoom(doc, room, f)` | Read a room's JSON as written, or run `f` on it and splice its result back. A room has its own `objects`, so a host runs its document edits on it unchanged; `f` may not change the room's `id` |
| `AddTileset`, `RemoveTileset`, `RenameTileset` | Add a tileset (`id`, `source`), remove one with what uses it (it leaves the tile layers that list it, its cells become empty, the other cells keep their tiles; refused while it is a layer's only tileset, the error names those layers; `TilesetUsage` says what a removal takes, and the highest tile id in use), or rename one in every layer's `tilesets` and every cell's `set` |
| `RenameRoom(doc, id, newID)` | Rename a room and rewrite `defaultRoom` and the `Target` of every `RoomExit` of this world (`World` empty) that goes to it |
| `DeleteRoom(doc, id)` | Delete a room; the last room is refused, and `defaultRoom` moves to the first room left. Returns the `ExitRef`s of exits in other rooms that still go to it, and leaves them |
| `DuplicateRoom(doc, id, newID, pos)` | Append a copy of a room at `pos` (on [the tile grid](#the-tile-grid)), as written; object ids stay |
| `DuplicateRooms(doc, copies)` | The same for several rooms as one change; the exits among the copied rooms lead to the copies |
| `SetRoomName`, `SetDefaultRoom` | Set or remove (`""`) a room's `name`; make a room the `defaultRoom` |
| `SetWorldGrid`, `SetLayerGrid`, `SetDefaultLayer` | Set or remove (`nil`, `""`) `editor.worldGrid`, an `editor.layerGrids` entry, `editor.defaultLayer`. A grid needs positive sides, the world grid must fit [the tile grid](#the-tile-grid), a layer must exist, and the default layer must be an `objects` layer; a block left empty is removed |

`DeleteLayer` deletes the layer's content in every room: the room's cells or picture of a tile or image layer, or the objects of an objects layer with every object that is attached to a removed object through its `Parent` (whatever its layer, because a `Parent` naming a missing object stops the room from loading).
It also removes `editor.defaultLayer` when it names the layer, and its `editor.layerGrids` entry.
`Removed` lists, per room, the ids of the objects that went and whether the room had content of the layer. Other references to a removed object inside components need the component schemas, so they are not found here; `LoadRoom` and the offline checks report them.

```go
text, removed, err := worldedit.DeleteLayer(text, "clouds")
text, err = worldedit.RenameLayer(text, "actors", "mobs")
```

`worldfile.New(name, tileSize)` returns the text of a new world: one objects layer `main`, no tilesets, and the default room `start` of 20 by 12 tiles at the origin.
`worldfile.DecodeEditor(f.Editor)` reads the `editor` block as a `worldfile.Editor` (`WorldGrid`, `DefaultLayer`, `LayerGrids` of `worldfile.Grid`), the shape the editor and `worldedit` share.

The editor's game sends the room, tile and object edits of the viewport as messages, and `editor/bridge/hostedit` applies each to the text with one of these functions ([editor.md](editor.md#worlds)). Why some edits are messages and others direct text edits is in [editor-edits.md](../../design/editor-edits.md).

## Errors

A bad document is an error, never a panic. `LoadRoom` collects every problem with `errors.Join` and names each by its JSON path; nothing is silently mapped to a default:

```text
game: LoadRoom "forest.world.json#start": rooms[start].objects[player].layer: unknown layer "actor"
```

| Error | Path |
| --- | --- |
| Unknown or missing `format` | `format` |
| More than 100 layers, duplicate layer id | `layers`, `layers[<id>]` |
| Duplicate tileset id | `tilesets[<id>]` |
| Duplicate room id, missing or unknown `defaultRoom`, unknown room in `LoadRoom` | `rooms[<id>]`, `defaultRoom` |
| Missing or unknown `kind`, a field of another kind, missing or unknown `tilesets`, `opacity` outside 0 to 1, bad `tint` | `layers[<id>].<field>` |
| A tile with a wrong [`collisionCategory`](tiled.md#reserved-tile-properties) | `layers[<id>]: tileset "<name>": tile <n>` |
| `collisionLayer`, the old name of `collisionCategory` | `layers[<id>].collisionLayer` |
| `effectFrom` that names no layer further back; a covered layer with an effect or an `effectFrom` of its own | `layers[<id>].effectFrom`, `layers[<id>].effect` |
| `oneWay` that is no side, or without a `collisionCategory` | `layers[<id>].oneWay` |
| An entry for an unknown layer or an objects layer, cells for an image layer, an image for a tile layer | `rooms[<room>].layers[<id>]` |
| A room's own effect for an unknown layer, a bad `clear` or `blend`, `off` with other fields | `rooms[<room>].effects[<id>]` |
| `tiles` length not `width*height`, bad tile id or flip name, a `set` that is not one of the layer's tilesets | `rooms[<room>].layers[<id>].tiles[<n>]` |
| The old world format: a room with `mapLayers` | `rooms[<room>].mapLayers` |
| Duplicate object id, unknown `layer` or one that is not an objects layer, drawing object without `layer`, `Layer` offset outside 0 to 99, GOD errors | `rooms[<room>].objects[<id>]...` |
| A world effect overlaps a game layer group | `layers[<id>].effect` |

`wpix mcp`'s offline check reports the same errors for a `*.world.json`, plus each room's objects against the game's GOD ([tools.md](../tools.md)).

## Costs

| | |
| --- | --- |
| Load | The World asset (layers, tilesets, effect shaders) loads once per world scope. The first room of a world decodes the whole document (its top level and every room's header). Later rooms decode only their own content and objects: the map loader keeps the last two decoded documents and reuses one while the file's bytes are unchanged (it still reads the file, and compares the bytes). Building a room's `Map` and spawning it costs time in proportion to its cells and objects. `BenchmarkLoadRoom` (one room of 32x32 tiles and 20 objects in a 50-room world of about 350 KB) takes about 1.6 ms |
| Per tick | Nothing new: room maps draw through `TilemapExtract`, objects are ordinary entities |
| Band effects | One screen-sized offscreen image per band that shows an effect, plus one composite draw per frame. A band without an effect in the active room costs neither, but an image it had is kept until the world uninstalls |
