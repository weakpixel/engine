//go:build js && wasm

package main

import "github.com/weakpixel/engine/editor/app"

// main is the engine's own wpix-editor: the tools and the prefab stage of
// package app with no game extension.
func main() { app.Main(app.Extension{}) }
