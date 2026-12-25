# Tile model

The tile model is the engine's own; a room of a [world](worlds.md) fills it.
Behavior and API are in the [tilemaps guide](../guide/engine/tilemaps.md) and the [tileset guide](../guide/engine/tiled.md).

## Why a model of our own

Drawing, chunks, culling, animation and collision used to read Tiled types (`tiled.SplitGID`, `tiled.Object`, `tiled.Flip`).
That tied the runtime to one file format and to Tiled's quirks (sparse GIDs, object and group layers inside the drawable list).
The runtime model has no `tiled` types in its hot code.
That is what made it possible to drop the Tiled map loader later without touching the renderer.

## Decisions

- **Tiled tilesets (`.tsj`, `.tsx`) stay the tileset format.** `Tile` keeps the tileset data they carry (`Class`, `Props`). Only collision shapes became engine types (`Shape`), because collision consumes them.
- **Cells are `tilemap.Cell`.** A `uint32` with a map-wide tile id and the flip bits `FlipH`, `FlipV`, `FlipD`.
- **Tile ids are dense and map-wide,** so `Map.Tile(id)` is an O(1) table.
- **`Map.Layers` holds tile and image layers only,** with their own draw options. Objects are Game Objects of the room, not part of the map.
- **`Map.Bounds()` is stored.** The builder sets it to the room's size.
- **One unexported builder.** `buildMap(mapSpec)` takes neutral input (cell size, tilesets, layers, bounds) and produces every `Map`; the room loader fills the spec.
- **The lookup by position lives on `game.Room`.** `TileAt(layer, pos)` knows the room's place in the world, so a caller needs no map handle and no coordinate conversion. `Map.CellAt` stays for code that has only a map.

## Chunks

- **Tile layers draw in chunks by default, and the world's layer can turn them off** (`chunked`).
  It used to be a spawn option that the editor set and the room director did not, so a layer shader ran per chunk in the editor and per tile in the game.
  The world file is the one place that both read, so there is no spawn option beside it.
- **Shaded layers are included.**
  They gain the most, because every tile is a draw call of its own otherwise.
  A shader that uses the place inside its image tells a chunk from a tile, which is what `"chunked": false` is for.
- **Where chunks would change the picture of plain tiles, the layer draws tile by tile by itself.**
  `buildMap` notes per layer what its cells use (`cellShape`): scaled, animated and overhanging tiles.
  Only the tint is checked per tick, since game code can fade a layer.
  `Layer.PerTile` names the reason, and the editor passes it on to its host.
  The alternative, painting a chunk at a higher resolution or splitting it by draw order, costs more memory and code for rare layers.
- **A reload that changes `chunked` reaches spawned layers,** like the shader, unless game code wrote the field.

## Missing parts

A tileset or image the map cannot load must not hide the rest of the map, as a missing sprite does not hide a room.
Maps declare their tilesets, images and shaders with `asset.OptionalDep`, so the map is finished once they have settled and `asset.DepErr` says which failed.
A failed tileset becomes `Tile.Placeholder` tiles, which keeps the tile numbering: the room builder counts the highest id the whole world uses.
Placeholder tiles are sized to one cell by `buildMap`, which knows the sprite placeholder's size, and are tiles to every consumer (`Map.Tile`, cell checks, the extract, the chunk baker) but have no shapes.
When the file comes back, the asset server finishes the degraded map again (see the asset module's design page).

## Performance gate

Allocation tests are unchanged, `TestChunkedMatchesTiles` and `TestSpawnedLayerMatchesTiles` stay pixel-identical, and `BenchmarkTilemapExtract` and `BenchmarkTilemapFrame` stay within noise of `bench/engine-baseline.txt`.

## Not built

- A margin of neighbor tiles around each chunk, so that a shader that samples neighboring texels meets no border; a layer `effect` does that today.
- A native tileset format.
