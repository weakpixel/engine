// Package feature declares the engine's editor features and presets: the
// toggles an editor shows for an object ("Animation", "Collision",
// "Dynamic body") and the starting points it offers for new objects and
// prefabs ("Physics crate"). They are all here, one file per category, so
// there is one place to read and change them.
//
// Features and presets are editor data only (see the feature and preset
// markers in doc/guide/god/game-object-definition.md): no
// run-time code reads them, and files never name them. Only editor builds
// link this package (editor/host and the js/wasm wpix-editor); a shipped
// game carries none of it. The types here are never instantiated: wpix gen
// reads their markers and fields, registers them with god and writes
// godspecs/feature.god.json.
package feature

//go:generate go run github.com/weakpixel/engine/tools/wpix gen
