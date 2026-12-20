# Worlds and rooms

A **world** is one `*.world.json` file: its named draw layers, its tilesets and all of its rooms. A **room** is one screen or area of it: tile and image layers plus placed Game Objects. The engine loads one room at a time with `Engine.LoadRoom`, and the [room director](rooms.md) moves between rooms and worlds.

The world format is the engine's own. Rooms feed the same [tile model](tilemaps.md) as [Tiled maps](tiled.md), so drawing, chunks, culling, animated tiles, hot reload and the collision grid work the same for both. Tiled files keep working; a game can use either or both.

| Package | Job |
| --- | --- |
| `worldmap/worldfile` | The document types, `Decode`, `DecodeRoom`, `Validate` (standard library only) |
| `worldmap` | The `World` asset kind, `LayerTable`, installing a world's layers into the renderer |
| `tilemap` | Builds a room's `tilemap.Map` from the key `<file>.world.json#<room>` |
| `game` | `Engine.LoadRoom`, `LoadRoomData`, `SetWorldData` |

- [The document](#the-document)
- [Layers and bands](#layers-and-bands)
- [Map layers](#map-layers)
- [Objects](#objects)
- [Loading a room](#loading-a-room)
- [The layer table](#the-layer-table)
- [Moving between rooms](#moving-between-rooms)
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
    { "id": "background", "name": "Background" },
    { "id": "actors", "name": "Actors", "ySort": true },
    { "id": "foreground", "name": "Foreground",
      "effect": { "shader": "shaders/heat-haze.kage", "params": [1, 0, 0, 0], "sampleBelow": true } }
  ],
  "tilesets": [ { "id": "terrain", "source": "tiles/terrain.tsj" } ],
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
      "mapLayers": [
        { "kind": "image", "id": "sky", "layer": "background", "image": "bg/sky.png",
          "repeatX": true, "parallax": { "x": 0.2, "y": 1 } },
        { "kind": "tiles", "id": "ground", "layer": "background", "tileset": "terrain",
          "cellOrigin": { "x": 0, "y": 21 }, "width": 4, "height": 1,
          "tiles": [0, 1, 2, { "id": 3, "flip": ["horizontal"] }] }
      ],
      "objects": [
        { "id": "player", "layer": "actors", "components": {
            "Transform": { "Pos": { "X": 48, "Y": 320 }, "Rot": 0, "Scale": { "X": 1, "Y": 1 } },
            "Sprite": { "Sprite": "chars/player.png", "Layer": 0 } } },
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
      "mapLayers": [],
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
| `layers` | The draw layers, back to front ([bands](#layers-and-bands)). At most 100 |
| `tilesets` | `id` (the name rooms use) and `source`, the asset key of an external `.tsj` tileset ([tiled.md](tiled.md#asset-kinds-and-keys)). A tileset's own tile size describes the artwork and may differ from `tileSize`, as in Tiled |
| `editor` | Data only editors read: the world grid, the default layer of new objects and per-layer snap grids. The runtime ignores it |
| `rooms` | Every room of the world. A room is never a file of its own |

A room has an `id` (unique in the world), an optional `name`, its `position` in world pixels (top-left corner, may be negative), its `size`, its `mapLayers` and its `objects`.

Asset keys in the document (tileset sources, images, shaders, prefabs, component asset fields) are relative to the asset root, as in [GOD documents](game-objects.md). The asset library's reference scan, `packages.<name>.uses` fences and packs treat a world like any other document ([asset-library.md](asset-library.md)).

## Layers and bands

`layers` is the world's draw order, back to front. Every room uses it; a room cannot add or reorder layers. `id` is the stable key, `name` the editor label.

Layer `i` owns the 100 render layers `[100*i, 100*i + 99]`, called its **band**. The band's base `100*i` is sublayer 0. World content therefore uses render layers 0 to 9999. Negative render layers and those from 10000 up belong to the game (HUD, lights, menu scenes); a world never touches them.

| Layer field | Effect |
| --- | --- |
| `ySort: true` | `render.LayerOptions{YSort: true}` on all 100 sublayers of the band. Sublayers never interleave by Y; items in one sublayer sort by their `SortY` ([draw order](rendering.md#draw-order)) |
| `effect` | One [layer group](post-processing.md) over the whole band: `shader`, `params`, `blend`, `clear`, `sampleBelow` as in `render.GroupOptions`. Without it the band draws straight to the screen |

Reordering `layers` moves every band by multiples of 100 and changes no room content. Game code never writes band numbers: it looks them up by id in the [layer table](#the-layer-table).

## Map layers

`mapLayers` is an ordered list. `kind` is `tiles` or `image`.

| Field | Meaning |
| --- | --- |
| `id` | Unique in the room |
| `name` | Optional label |
| `layer` | Optional world layer id. Without it the map layer is **data only**: part of the room's `Map` (queries, collision) but never spawned or drawn |
| `sublayer` | 0 to 99, default 0. The layer draws at `base + sublayer` of its band |
| `offset`, `opacity`, `tint`, `parallax`, `visible`, `shader`, `shaderParams` | The per-layer options of [tilemaps.md](tilemaps.md#the-map-value) |

**Tile layers** name one world tileset in `tileset` and give `cellOrigin`, `width`, `height` and a row-major `tiles` array of exactly `width*height` entries. An entry is `null` (empty), a zero-based tile id of the tileset, or `{ "id": n, "flip": ["horizontal", "vertical", "diagonal"] }` with any subset of the flips. Cell `(x, y)` sits at room-local `(cellOrigin + (x, y)) * tileSize` plus the layer's `offset`, anchored like every tile ([placement](tilemaps.md#placement-and-coordinates), [flips](tilemaps.md#flips)).

**Image layers** give `image` (a sprite key), `repeatX` and `repeatY`, and are placed like [Tiled image layers](tiled.md).

**Collision.** `collisionLayer` on a tile layer names a collision layer registered with `collision.NameLayers`. `LoadRoom` builds a [collision grid](tilemaps.md#collision-grid) from that layer's tile shapes (exact shapes included), places it at the room's position (`NewCollisionGridAt`, negative positions too) and adds it to `collision.SpaceOf(e.World())` with that layer; unloading the room removes it. A room without `collisionLayer` layers creates no `Space`, so collision stays opt-in. `worldmap.AddCollision(w, m, room, pos)` does the same without `game.Engine` and returns a `*RoomCollision` with `Grids()` and `Remove()`. A data-only tile layer with `collisionLayer` is invisible collision terrain:

```json
{ "kind": "tiles", "id": "walls", "tileset": "terrain", "collisionLayer": "wall",
  "cellOrigin": { "x": 0, "y": 22 }, "width": 4, "height": 1, "tiles": [5, 5, 5, 5] }
```

```go
collision.NameLayers(map[collision.Layers]string{wall: "wall"}) // at startup, before LoadRoom
```

In one band, map layers draw in list order and before the band's objects of the same sublayer (tile extraction runs before sprite extraction).

## Objects

A room's `objects` is one [GOD document](../god/game-object-definition.md#document): one scope for entity references and ids unique in the room. A record is a GOD object record plus an optional `layer`, a world layer id. The loader removes `layer` and hands the rest to `god`.

- **Objects that draw nothing** (exits, spawn points, triggers, script-only objects) need no `layer`.
- **An object that draws** (`Sprite`, `NineSlice`, `Label` or `ParticleEmitter`, also from its prefab) needs a `layer`; without one the room fails to load.
- **The authored `Layer` is a sublayer offset.** At spawn, after prefab expansion and before any system runs, every drawn component of a root (no `hierarchy.Parent`) or of a `LayerAbsolute` child gets `base + Layer`. An offset outside 0 to 99 fails the room.
- **Relative children are left alone.** The [hierarchy](hierarchy.md#draw-layer) derives a `LayerRelative` child's layer from its parent plus `LayerOffset`, as everywhere. A chain of offsets that leaves the band is not checked.
- **Prefab instances.** The record's `layer` applies to the instance's root and its `LayerAbsolute` parts, so the prefab's own order (a shadow under the body, a sword over the hero) survives:

```json
{ "id": "chest", "layer": "actors", "prefab": "prefabs/chest.prefab.json", "components": {} }
```

- **Position.** The `Transform.Pos` of every object without a `Parent` is moved by the room's `position`; children follow through the hierarchy. Object positions in the document are room-local.
- **References across bands** work: `layer` changes where an object draws, not its reference scope.

## Loading a room

```go
level, err := e.LoadRoom("forest.world.json", "start", tilemap.SpawnOptions{Chunked: true})
if err != nil {
	log.Fatal(err)
}
// later: e.CameraRig().Bounds = level.Bounds()
```

`LoadRoom(worldKey, roomID, opts)` loads one room and returns a `*game.Level`. `roomID` `""` loads the world's `defaultRoom`.

- **Two scopes.** The world document and its tilesets load into a **world scope** shared by every loaded room of that world. The room's own assets (its `Map`, images, prefabs, component assets) load into the level's scope. `UnloadLevel` releases the room; the world scope is released with the last room of that world. Moving between rooms of one world therefore never reloads its tilesets.
- **The map.** The room's map layers become the asset `<worldKey>#<roomID>`, a `tilemap.Map`, spawned at the room's `position`. Each drawn map layer goes to `base + sublayer` of its band; data-only layers spawn nothing. `opts.Chunked` applies as for any map; `opts.BaseLayer` and `opts.LayerFor` are ignored, because bands decide the layers.
- **Objects** spawn as one GOD document once the map spawns and the room's prefabs are Ready, with the layer resolution and position above.
- **Layers.** When the room spawns, the engine installs its world's [layer table](#the-layer-table) into `Engine.Layers` and `Engine.Groups`, replacing the previous world's (its Y-sort cleared and its effect groups removed). Unloading the last room of the installed world uninstalls it.
- **Packages.** With an [asset library](asset-library.md#engine), `LoadRoom` first mounts the world's package and the packages it uses, and holds the packs in the world scope, so a second room of the same world mounts nothing. With loose files it starts at once; from a pack the room spawns in the assets stage of the tick in which the packs are mounted.
- **The level.** `Level.Spawned()`, `Progress()`, `Done()`, `Err()`, `Objects()` and `Maps()` behave as for `LoadLevelBase` ([engine.md](engine.md#levels)). `Level.Bounds()` is the room's `position` plus `size`. `Level.Room()` returns the world key and room id (both `""` for other levels), and `Level.LayerTable()` the room's world layers.

**Text instead of the file.** A tool that holds a world's text ahead of the saved file (an editor with unsaved edits) calls `e.SetWorldData(worldKey, data)`: the asset server then reads the world document from `data` instead of `Config.FS`, until it is called again (`nil` goes back to the file). The text is copied. A loaded World and the loaded maps of its rooms reload from a new text at the next `Update`, as when the file changes on disk; the same text again reloads nothing. Only the asset server sees the text: code that reads `Config.FS` itself still reads the file. `e.LoadRoomData(worldKey, roomID, data, opts)` is `SetWorldData` followed by `LoadRoom`; the room decodes the text set when it spawns and waits until its map was reloaded from that text, so its map and its objects never come from two versions. `opts.NoDocuments` spawns a room's map without its objects and loads none of its prefabs, with `LoadRoom` and `LoadRoomData` alike.

| Panic | When |
| --- | --- |
| `game: SetWorldData "<key>": want a .world.json world` | A key without the `.world.json` suffix |
| `game: SetWorldData "<key>": Config.FS is nil` | An engine without `Config.FS` |

`tilemap.Spawn` also takes a room map directly (`tilemap.LoadMapSync(sc, "forest.world.json#start")`) for tools and tests; it then spawns with `BaseLayer`/`LayerFor` like any map, skips data-only layers and spawns no objects.

## The layer table

```go
t := e.WorldLayers()           // the installed world's table; the zero table if none
actors := t.Base("actors")     // 100 * index of "actors"
over := t.Layer("actors", 10)  // base + 10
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

`RoomExit.Target` is a room id when the current room is a world room, and a base key otherwise. `RoomExit.World` names another world document; `""` is the current one. The director's `StartWorld(worldKey, roomID, spawn)` enters the first room, `GoTo(roomID, spawn, room.InWorld(worldKey))` changes worlds from code, and the layer tables swap while the screen is covered. See [rooms.md](rooms.md).

## Editing the text

`worldmap/worldedit` changes a world's text for tools and editor hosts. It imports the standard library, `worldmap/worldfile` and `jsonedit` only, so it runs without Ebiten.
Every function takes the whole world text and returns the whole new text through minimal `jsonedit` splices (indentation, key order and the other rooms keep every byte), or an error and no text.
It refuses an input that is not a valid world, and the result always validates, so a host makes one undo step of each call. Errors start with `worldedit: `.

| Function | Does |
| --- | --- |
| `CreateLayer(doc, layer, index)` | Insert a layer at `index` (0 is the back). The id must be new and not empty, and a world has at most 100 layers |
| `RenameLayer(doc, id, newID)` | Rename a layer and rewrite every reference: the `layer` of objects and map layers in every room, `editor.defaultLayer` and the key of `editor.layerGrids` |
| `MoveLayer(doc, id, index)` | Move a layer to `index`; the layers between shift one band, rooms are not touched |
| `SetLayer(doc, layer)` | Set `name`, `ySort` and `effect` of `layer.ID`; an empty name, false `ySort` and nil `effect` remove the field |
| `DeleteLayer(doc, id)` | Delete a layer and its content (below); returns what it removed |
| `SetObjectLayer(doc, room, id, layer)` | Put an object on a layer; `""` removes its layer |
| `MoveRoom`, `CreateRoom`, `ResizeRoom` | Write a room's position, add an empty room, set a room's rectangle with the `LayerShift`s and `ObjectEdit`s that keep its content in place |
| `SetTiles`, `ResizeTileLayer` | Write painted cells of a tile layer, or replace its `cellOrigin`, size and `tiles` |
| `SetObjectComponent`, `SetObjectField`, `AddObject` | Write one component (an override `{}` drops its entry), an asset field, or append an object record |
| `RoomText(doc, room)`, `EditRoom(doc, room, f)` | Read a room's JSON as written, or run `f` on it and splice its result back. A room has its own `objects`, so a host runs its level edits on it unchanged; `f` may not change the room's `id` |
| `CreateMapLayer(doc, room, layer, index)` | Insert a map layer with only the fields that are set. A tile layer without `width`, `height` and `tiles` is empty and grows as it is painted |
| `DeleteMapLayer`, `RenameMapLayer`, `MoveMapLayer` | Delete a room's map layer, change its id (ids are per room), or move it in the room's list |
| `SetMapLayer(doc, room, layer)` | Set every field but the id, the kind and the tile data (`cellOrigin`, `width`, `height`, `tiles`); only changed fields are written, and a zero value removes one |
| `AddTileset`, `RemoveTileset`, `RenameTileset` | Add a tileset (`id`, `source`), remove one no tile layer uses (the error names each `room/layer` that does), or rename one and every tile layer's `tileset` |
| `RenameRoom(doc, id, newID)` | Rename a room and rewrite `defaultRoom` and the `Target` of every `RoomExit` of this world (`World` empty) that goes to it |
| `DeleteRoom(doc, id)` | Delete a room; the last room is refused, and `defaultRoom` moves to the first room left. Returns the `ExitRef`s of exits in other rooms that still go to it, and leaves them |
| `DuplicateRoom(doc, id, newID, pos)` | Append a copy of a room at `pos`, as written; object and map layer ids stay |
| `SetRoomName`, `SetDefaultRoom` | Set or remove (`""`) a room's `name`; make a room the `defaultRoom` |
| `SetWorldGrid`, `SetLayerGrid`, `SetDefaultLayer` | Set or remove (`nil`, `""`) `editor.worldGrid`, an `editor.layerGrids` entry, `editor.defaultLayer`. A grid needs positive sides and a layer must exist; a block left empty is removed |

`DeleteLayer` deletes what is drawn in the layer: in every room its objects and its map layers, with every object that is attached to a removed object through its `Parent` (whatever its layer, because a `Parent` naming a missing object stops the room from loading).
It also removes `editor.defaultLayer` when it names the layer, and its `editor.layerGrids` entry. Data-only map layers (no `layer`) stay.
`Removed` lists, per room, the ids of the objects and map layers that went. Other references to a removed object inside components need the component schemas, so they are not found here; `LoadRoom` and the offline checks report them.

```go
text, removed, err := worldedit.DeleteLayer(text, "clouds")
text, err = worldedit.RenameLayer(text, "actors", "mobs")
```

`worldfile.New(name, tileSize)` returns the text of a new world: one layer `main`, no tilesets, and the default room `start` of 20 by 12 tiles at the origin.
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
| Duplicate tileset id, tileset not loadable | `tilesets[<id>]` |
| Duplicate room id, missing or unknown `defaultRoom`, unknown room in `LoadRoom` | `rooms[<id>]`, `defaultRoom` |
| Unknown `kind`, duplicate map layer id, unknown `layer` or `tileset`, `sublayer` outside 0 to 99 | `rooms[<room>].mapLayers[<id>].<field>` |
| `tiles` length not `width*height`, bad tile id or flip name | `rooms[<room>].mapLayers[<id>].tiles[<n>]` |
| Unknown `collisionLayer` name | `rooms[<room>].mapLayers[<id>].collisionLayer` |
| Duplicate object id, unknown `layer`, drawing object without `layer`, `Layer` offset outside 0 to 99, GOD errors | `rooms[<room>].objects[<id>]...` |
| A world effect overlaps a game layer group | `layers[<id>].effect` |

`wpix mcp`'s offline check reports the same errors for a `*.world.json`, plus each room's objects against the game's GOD ([tools.md](../tools.md)).

## Costs

| | |
| --- | --- |
| Load | The World asset (layers, tilesets, effect shaders) loads once per world scope. The first room of a world decodes the whole document (its top level and every room's header). Later rooms decode only their own map layers and objects: the map loader keeps the last two decoded documents and reuses one while the file's bytes are unchanged (it still reads the file, and compares the bytes). Building a room's `Map` and spawning it costs what a Tiled map and a level of the same size cost. `BenchmarkLoadRoom` (one room of 32x32 tiles and 20 objects in a 50-room world of about 350 KB) takes about 1.6 ms |
| Per tick | Nothing new: room maps draw through `TilemapExtract`, objects are ordinary entities |
| Y-sorted bands | Draw their tile layers tile by tile, because [chunks](tilemaps.md#chunk-pre-rendering) cannot sort against sprites |
| Band effects | One screen-sized offscreen image per band with an `effect`, plus one composite draw per frame |
