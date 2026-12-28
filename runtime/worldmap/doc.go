// Package worldmap is the runtime side of native worlds (*.world.json): the
// [World] asset kind, the [LayerTable] that maps a world's layer ids to bands
// of render layers, and [Install], which puts a world's Y-sort and band
// effects into the renderer's configuration.
//
// A world's layer i owns the render layers [i*Stride, i*Stride+Stride-1];
// world content therefore uses [0, MaxLayers*Stride-1], and the rest of
// int16 belongs to the game. Rooms are loaded by game.Engine.LoadRoom; their
// maps are tilemap.Map assets with the key "<world>#<room>".
//
// The document format and its errors are in package worldfile; the guide is
// doc/guide/engine/worlds.md.
package worldmap
