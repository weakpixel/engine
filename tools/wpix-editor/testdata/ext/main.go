//go:build js && wasm

// Command ext is a game's own wpix-editor, as a project names it in
// .weakpixel.json (editor.tools): the engine's tools and prefab stage, with
// the game's package spin linked as real Go types and its system in the
// prefab stage.
package main

import (
	"github.com/weakpixel/engine/editor/app"
	"github.com/weakpixel/engine/tools/wpix-editor/testdata/ext/spin"
)

func main() { app.Main(app.Extension{Prefab: spin.Install}) }
