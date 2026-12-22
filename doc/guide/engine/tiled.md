# Loading Tiled maps

Author levels in [Tiled](https://www.mapeditor.org/) and load its formats as assets: maps (`*.tmj`), external tilesets (`*.tsj` JSON or `*.tsx` XML) and worlds (`*.world`).
Maps are read in JSON only: save them as `*.tmj` (a `*.tmx` map is not read). A map or tileset that kept a generic name loads by its explicit key (`level.json`, `tiles.json` or `tiles.xml`, also with `Engine.LoadMap`), and a world may list maps named `*.json` (a `*.tmx` entry is an error). The tileset atlas loader recognizes a Tiled tileset in a plain `.json` or `.xml` by its content. Prefer the suffixes: the asset library groups files by name only.
The loader is an adapter: it turns a Tiled map into the engine's [tile model](tilemaps.md) (`Map`, `Layer`, `Cell`, `Shape`) and keeps what only Tiled has (object layers, groups, custom properties, classes) in a separate value, `Map.Tiled`.
Everything that draws, culls, animates or collides uses the engine model, so a map behaves the same whatever file it came from.

Two packages, both in the engine module:

| Package | Job |
| --- | --- |
| `tiled` | The file model and decoding of the formats, plus the checks one file allows. Standard library only, so tools can use it without Ebiten. |
| `tilemap` | The adapter from `tiled` to the tile model, the asset types `Tileset`, `Map`, `TiledWorld` with loaders and handles, and `SpawnTiledWorld`. |

## Quick start

With `game.Engine` the loaders and the extract are already wired:

```go
e.Start(func(e *game.Engine) {
	level, err := e.LoadMap("world-1.world", tilemap.SpawnOptions{}) // or "level-1.tmj"
	if err != nil {
		log.Fatal(err)
	}
	// level.Spawned() turns true in the tick the world is loaded.
})
```

Without it, register the loaders after the render ones and spawn once the map is ready:

```go
render.RegisterLoaders(srv, render.LoaderOptions{})
tilemap.RegisterLoaders(srv) // after render: tilesets use render.Atlas

h, err := tilemap.LoadMapSync(srv.Global(), "world-1/level-1.tmj")
layers, err := tilemap.Spawn(w, tilemap.MapStoreOf(srv), h, tilemap.SpawnOptions{BaseLayer: 0})
```

Drawing needs `tilemap.NewTilemapExtract(w)` in the render stage, see [Tilemaps](tilemaps.md#quick-start).

## What is supported

| Feature | Support |
| --- | --- |
| Orientation | `orthogonal` only. Isometric, staggered and hexagonal are load errors. |
| Map size | finite, and infinite (chunked) maps |
| Layer data | JSON array (CSV), base64 uncompressed, base64 + zlib, base64 + gzip. zstd is a load error. |
| Tilesets | external `*.tsj` or `*.tsx` (single image or image collection; a missing or broken one gives placeholder tiles, see [missing tilesets and images](tilemaps.md#missing-tilesets-and-images)); embedded image collections. An **embedded single-image tileset is a load error**: export it to a `.tsj` or `.tsx` file (Tiled: Tileset > Export Tileset As). See [XML tilesets](#xml-tilesets). |
| Tile flips | horizontal, vertical, diagonal (rotations), see [Flips](tilemaps.md#flips) |
| Tile animations | yes, one clock for the whole engine |
| Tileset options | `tileoffset`, `tilerendersize` `tile` and `grid` with `fillmode: stretch`. `preserve-aspect-fit` is a load error. |
| Image layers | offset, opacity, tint, parallax, `repeatx`, `repeaty` |
| Shader properties | `shader` and `shaderParams` on a tile or image layer, see [shaders](shaders.md#tile-layers) |
| Group layers | offset, opacity, tint, parallax and visibility compose into the children |
| Layer options | offset, opacity, `tintcolor`, parallax, `visible`; map `renderorder` (all four) and `parallaxoriginx/y` |
| Objects | every shape (rectangle, point, ellipse, polygon, polyline, text, tile object) as data. Object templates (`template`) are a load error: detach them in Tiled. |
| Custom properties | every type (string, int, float, bool, color, file, object, class) as data. Defaults of custom types from the `.tiled-project` are **not** applied (the project file is not read). |
| Per-tile collision | the tile's object group, converted to `tilemap.Shape`s (rectangles, ellipses, polygons and points keep their kind; polylines, text boxes and tile objects become polygons with the same bounding box), see [collision grid](tilemaps.md#collision-grid) |
| Worlds | `*.world` with a `maps` list. Worlds with `patterns` are a load error. |
| Other | `transparentcolor` (color keys on tileset or layer images) is a load error: use an image with alpha. A format `version` whose major part is not 1 is a load error. Wang sets, terrains and editor settings are ignored. |

Unsupported features are always errors, never silently dropped. Each error names the feature, and all problems of a file are reported at once (`errors.Join`), for example:

```
asset: load tilemap.Map forest/a.tmj: unsupported Tiled feature: orientation: "isometric" (only "orthogonal" is supported)
layer "entities/props": object 7: unsupported Tiled feature: object templates: "door.tx"; detach the template in Tiled
```

Unknown fields are ignored: Tiled adds fields between versions.

### XML tilesets

A `*.tsx` tileset decodes to the same `tiled.Tileset` as the same tileset saved as `*.tsj`, with the same checks and errors, so the two formats are interchangeable.
`tiled.DecodeTileset` tells them apart by content: data whose first character (after white space and a byte order mark) is `<` is XML.
A map's `source` may name either format.

| XML only | Support |
| --- | --- |
| `trans` on an `<image>` | the `transparentcolor` load error |
| Image data in the file (`<image><data>`) | load error: `unsupported Tiled feature: embedded image data`; save the image as a file |
| Members of a `class` property | their types are dropped, as in JSON: members are untyped and their values inferred (see `tiled.Property`) |
| A string with line breaks (the element's text) | read like the `value` attribute |

## Asset kinds and keys

| Kind | Key | Load with | Handle | Depends on |
| --- | --- | --- | --- | --- |
| `tilemap.Tileset` | `"tiles/temple.tsj"` or `"tiles/temple.tsx"` | `tilemap.LoadTileset` | `tilemap.TilesetHandle` | `render.Atlas` of the same key (single image) or one `render.Sprite` per tile image (collection) |
| `tilemap.Map` | `"level-1.tmj"` | `tilemap.LoadMap` | `tilemap.MapHandle` | its external tilesets, image-layer images, embedded collection images |
| `tilemap.TiledWorld` | `"world-1.world"` | `tilemap.LoadTiledWorld` | `tilemap.TiledWorldHandle` | its maps |

Each has `Load…`, `Load…Sync`, `Hold…` and a store facade (`tilemap.MapStoreOf(srv).Get(h)`, `tilemap.TiledWorldStoreOf(srv)`), like the other kinds ([assets.md](assets.md#game-facing-handles)).
Paths inside the files are relative to the file, as Tiled writes them. A tileset shared by several maps loads once. Image-layer images load even when the layer is invisible, because the game may show it later.
`tilemap.SpawnTiledWorld(w, worlds, maps, h, opts)` spawns every map of a world at `opts.Pos` plus the map's position.

A single-image tileset (`*.tsj` or `*.tsx`) is also an **atlas**: `render.LoadAtlas(sc, "tiles/temple.tsj")` cuts it by `tilewidth`/`tileheight`, `margin`, `spacing` and `columns`, and `render.LoadSprite(sc, "tiles/temple.tsj#92")` is the sprite of local tile 92. The `Tileset` asset takes its sprites from there. Loading a collection tileset as an atlas fails ("collection tileset has no single image; load it as tilemap.Tileset").

## How a Tiled map becomes a Map

- **Tile ids.** Tiled's GIDs may leave gaps between tilesets. The adapter gives every tile a dense, map-wide id and rewrites the cells, so `Map.Tile(id)` stays a table lookup. The flip bits move along.
- **Layers.** Tile and image layers become `Map.Layers`, flattened in draw order with the effective offset, opacity, tint, parallax and visibility of every group they are in. Object and group layers do not draw; they are only in `Map.Tiled`.
- **Bounds.** A finite map is `Width x Height` cells. An infinite map is the union of its tile layers' cells; its chunks are merged into one dense grid per layer, which costs `W*H*4` bytes per layer, also for sparse maps.
- **Collision shapes.** A tile's object group becomes `Tile.Shapes` in tile pixels.
- **Tileset data.** `Tile.Class` and `Tile.Props` stay `tiled.Properties`: a Tiled tileset is the tileset format.

## The Tiled view

`Map.Tiled` is nil for a map that did not come from Tiled. For a Tiled map it holds:

| Field | |
| --- | --- |
| `Infinite`, `Width`, `Height` | the Tiled map's size attributes (cells) |
| `Background`, `Class`, `Props` | map attributes (`Background` is not drawn by the engine) |
| `Layers []TiledLayer` | **every** Tiled layer in draw order: depth-first, bottom to top, a group before its children |

A `TiledLayer` has `Kind` (`Tiles`, `Objects`, `Image`, `Group`), `Name`, `Path` (`"entity-group/entities"`), `Parent` (index of its group in `Layers`, or -1), `Class`, `Props` (its own; Tiled does not inherit properties), the effective `Offset`, `Objects []tiled.Object` and `DrawOrder` (object layers), and `MapLayer`, the index of the drawable layer in `Map.Layers`, or -1 for object and group layers.

```go
m := tilemap.MapStoreOf(srv).Get(h)
td := m.Tiled // nil without Tiled data

tl, ok := td.LayerByPath("entity-group/entities")                    // the first in draw order
tl, ok = td.LayerByPathKind("entity-group/entities", tilemap.Objects) // Tiled allows equal paths
tl = td.LayerOf(&m.Layers[2])                                        // the Tiled layer of a drawable layer

for tl, obj := range td.Objects() { ... }
for tl, obj := range td.ObjectsOfClass("baby-chick") { ... }
tl, obj, ok := td.FindObject("player")
world := tilemap.ObjectPos(tl, obj, mapPos) // mapPos + layer offset + obj.X, obj.Y
```

The `TiledData` queries are safe on a nil receiver: they find nothing.

A `tiled.Object` has `ID`, `Name`, `Class`, `Shape` (`ShapeRect`, `ShapePoint`, `ShapeEllipse`, `ShapePolygon`, `ShapePolyline`, `ShapeText`, `ShapeTile`), `X`, `Y`, `Width`, `Height`, `Rotation` (degrees), `Visible`, `Points`, `GID`/`Flip` (tile objects), `Text` and `Props`.

**Class vs type.** Tiled 1.9 renamed an object's and a tile's `type` to `class`, but files saved for compatibility still write `type`. `Class` is `class` when set, else `type`.

### Properties

`tiled.Properties` is an ordered list with typed getters that return `(value, ok)`; `ok` is false when the property is missing or has another type:

```go
mode, ok := tl.Props.String("layer-render-mode")
mass, ok := obj.Props.Float("mass")    // an "int" property widens to float64
static, ok := tile.Props.Bool("static")
c, ok := props.Color("glow")           // tiled.Color; gfx.Color(c) converts
ref, ok := props.Object("target")      // an object ID
stats, ok := props.Class("stats")      // the members the file sets, by name
```

Getters: `String`, `File`, `Int`, `Float`, `Bool`, `Color`, `Object`, `Class`, and `Get` for the raw `Property{Name, Type, PropertyType, Value}`.

The engine interprets no custom property except the layer properties `shader` and `shaderParams`. Give your own conventions meaning in `LayerFor` and in your systems.

## Spawning with Tiled data

`SpawnOptions.LayerFor(m, layer, drawIndex)` receives the drawable layer. A game that routes by Tiled groups or properties reads `m.Tiled.LayerOf(layer)`, and its group is `m.Tiled.Layers[tl.Parent]`:

```go
opts.LayerFor = func(m *tilemap.Map, l *tilemap.Layer, i int) (int, bool) {
	tl := m.Tiled.LayerOf(l)
	if mode, ok := tl.Props.String("layer-render-mode"); ok && mode == "ysort" {
		return ysortLayer, true
	}
	return base + i, true
}
```

A layer invisible in Tiled spawns with `Hidden: true`.
`TileLayer.Shader` and `Params` come from the properties `shader` (a `.kage` key relative to the map) and `shaderParams` (up to four comma-separated numbers). A bad `shaderParams` fails the map load. A missing or broken shader file does not: the layer draws without a shader and the shader's own error is reported ([missing tilesets and images](tilemaps.md#missing-tilesets-and-images)).

## Where to place objects

Place **Game Objects** (anything that becomes an entity) in a GOD level (`*.level.json`) laid over the map, not in a Tiled object layer. The level editor validates every component against its schema and handles prefabs and overrides; Tiled objects are untyped and the engine never turns them into entities. `LoadMap` and `LoadLevelBase` spawn `<map>.level.json` with its map by default (see [engine.md](engine.md#tiled-maps)); `SpawnOptions.NoDocuments` loads the map alone.

Room exits and spawn points are Game Objects too (see [rooms.md](rooms.md)); a spawn name also matches a named Tiled object.

Use Tiled objects for **map data** that is not an entity: regions, trigger areas, paths and named points. Read them in a system once the level has spawned (`Level.Spawned()`), through `Map.Tiled`.

Preview a map, a tileset or a world with `wpix-editor <file>`: layers toggle, objects are outlined and named, tile ids, collision shapes and animations show on a tileset, and a world shows its maps with the levels that use them.

## Costs

| | |
| --- | --- |
| Load | decode on a worker (JSON, base64, zlib/gzip); `Finish` runs the adapter: flattens layers, remaps ids, builds the tile table and checks every cell |
| Memory | the engine model plus `TiledData` (objects and properties) |
