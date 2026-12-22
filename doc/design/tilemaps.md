# Tile model and Tiled adapter

The tile model is the engine's own; Tiled is one way to fill it.
Behavior and API are in the [tilemaps guide](../guide/engine/tilemaps.md) and the [Tiled guide](../guide/engine/tiled.md).

## Why a model of our own

Drawing, chunks, culling, animation and collision used to read Tiled types (`tiled.SplitGID`, `tiled.Object`, `tiled.Flip`).
That tied the runtime to one file format and to Tiled's quirks (sparse GIDs, object and group layers inside the drawable list).
The runtime model now has no `tiled` types in its hot code, so a second format (the native world format of the level editor) feeds the same renderer.

## Decisions

- **The files do not change.** Tiled files load as before; converting them to native worlds is a later step.
- **Tiled tilesets (`.tsj`, `.tsx`) stay the tileset format.** `Tile` keeps the tileset data they carry (`Class`, `Props`). Only collision shapes became engine types (`Shape`), because collision consumes them.
- **Cells are `tilemap.Cell`.** A `uint32` with a map-wide tile id and the flip bits `FlipH`, `FlipV`, `FlipD`. The bit layout matches Tiled's so the adapter converts with a mask and a remap, but `tilemap` owns it. Decoding costs what `tiled.SplitGID` did.
- **Tile ids are dense and map-wide.** The adapter remaps Tiled's GIDs when a map's tilesets leave gaps. `Map.Tile(id)` keeps its O(1) table.
- **`Map.Layers` holds drawable layers only,** already flattened with the effective offset, opacity, tint, parallax and visibility. Object and group layers, paths, classes, properties and the map's `Class`/`Props` live in `Map.Tiled`, which is nil for maps that did not come from Tiled.
- **`TiledData` is the Tiled view.** Every Tiled layer in draw order with a link to its drawable layer (`MapLayer`), and the object queries. `LayerFor` keeps its signature; a game that routes by groups or properties reads `Tiled.LayerOf(l)`.
- **`Map.Bounds()` is stored.** The builder sets it: finite Tiled maps `Width*Height` cells, infinite maps the union of their tile layers.
- **One unexported builder.** `buildMap(mapSpec)` takes neutral input (cell size, render order, parallax origin, tilesets, drawable layers, bounds) and produces every `Map`; the Tiled loader is an adapter that fills the spec and `TiledData`. The builder stays unexported until a second format needs it from outside `tilemap`.
- **The Tiled `.world` kind is `tilemap.TiledWorld`.** That frees "world" for the native format. The API break has no aliases (pre-release).

## Missing parts

A tileset or image the map cannot load must not hide the rest of the map, as a missing sprite does not hide a level.
Maps declare their tilesets, images and shaders with `asset.OptionalDep`, so the map is finished once they have settled and `asset.DepErr` says which failed.
A failed tileset becomes `Tile.Placeholder` tiles, which keeps the tile numbering: the room builder counts the highest id the whole world uses, the Tiled adapter the gids its layers use in the tileset's range.
Placeholder tiles are sized to one cell by `buildMap`, which knows the sprite placeholder's size, and are tiles to every consumer (`Map.Tile`, cell checks, the extract, the chunk baker) but have no shapes.
When the file comes back, the asset server finishes the degraded map again (see the asset module's design page).

## Performance gate

Allocation tests are unchanged, `TestChunkedMatchesTiles` stays pixel-identical, and `BenchmarkTilemapExtract` and `BenchmarkTilemapFrame` stay within noise of `bench/engine-baseline.txt`.

## Not built

- The native world format and its loader ([worlds.md](worlds.md)).
- Converting Tiled files to native worlds, and moving Tiled loading out of the engine module.
- A native tileset format.
