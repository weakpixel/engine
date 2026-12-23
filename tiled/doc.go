// Package tiled reads Tiled's tilesets (*.tsj and *.tsx, [DecodeTileset]) and
// maps (*.tmj and *.tmx, [DecodeMap]) in the JSON format
// (https://doc.mapeditor.org/en/stable/reference/json-map-format/) and the XML
// format (https://doc.mapeditor.org/en/stable/reference/tmx-map-format/), which
// decode to the same [Tileset] and [Map]. It decodes one file at a time into
// a plain Go model and checks what can be checked from that file alone; it
// loads no images, resolves no paths and imports the standard library only.
//
// Package render (the *.tsj and *.tsx atlas format) and package tilemap (the
// Tileset asset) are thin adapters over this package. Games do not load maps:
// package worldmap/tiledimport converts one to a native world for the editor's
// preview.
//
// Decoding is lenient about fields it does not model: Tiled adds fields
// between versions and its files are written by a tool, so unknown fields are
// ignored. Features the engine does not support (non-orthogonal maps, zstd,
// object templates, embedded single-image tilesets, image
// sub-rectangles, transparent color keys, a format version other than 1.x)
// are errors, never silently dropped. Every problem of a file is reported at
// once, joined with [errors.Join].
//
// The guide is doc/guide/engine/tilemaps.md.
package tiled
