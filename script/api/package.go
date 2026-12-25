// Package api holds the Go functions that scripts call as the engine's
// namespaces: sound, camera, prefab, math, rect, scene, room, screen, particles,
// anim, speech, collision, physics and debug (input, log, level, the
// collision queries that are ranged and the speech constants are in
// package script, which needs the runtime for them). Each function is
// marked // +script:export with its namespace and script name, takes the
// script call's *game.Context where it needs the Engine, and calls the
// subsystem the way a Go system does. `wpix gen` writes the glue to
// zz__script.go; script.Install registers it.
//
// The functions live here, not in the subsystem packages, so camera,
// sound and prefab stay free of game and script imports. The guide is
// doc/guide/engine/scripting.md#engine-namespaces.
package api

//go:generate go run github.com/weakpixel/engine/tools/wpix gen
