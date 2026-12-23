// Package tilemap holds the tile model: the tile and image layers of a room as
// an asset, drawn through the render queue.
//
// It has a data half and a runtime half. The data half is the asset types
// [Tileset] (*.tsj, *.tsx) and [Map] (one room of a world, key
// "<file>.world.json#<room>"), which [RegisterLoaders] makes loadable; a Map
// is a self-contained, read-only value with its layers in draw order and a
// tile table for O(1) lookups. The runtime half is the [TileLayer] component,
// [Spawn], which creates one entity per layer, and [TilemapExtract], which
// queues one render.Item per visible tile. [NewCollisionGrid] builds a
// solid-cell lookup from the tiles' collision shapes.
//
// Parsing a tileset file and its checks are package tiled's job; the sprites
// of a single-image tileset are cut by the render atlas loader (the same *.tsj
// key loaded as a render.Atlas). The package makes no Ebiten calls.
//
// The engine gives no meaning to the class and the custom properties of a
// tile: game code reads them. The guide is doc/guide/engine/tilemaps.md.
package tilemap
