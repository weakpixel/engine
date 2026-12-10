// Package app is the body of the js/wasm wpix-editor: the tools of every
// asset kind and the prefab stage, in one program that the editor hosts
// load into a web page.
//
// The engine's own wpix-editor is
//
//	app.Main(app.Extension{})
//
// A game that needs its own code in the prefab stage (real Go types of its
// components, its own systems or drawing) builds its own wpix-editor: a
// main package that imports the game's packages and calls [Main] with an
// [Extension], named in .weakpixel.json as editor.tools so the hosts build
// it instead of the engine's. See doc/guide/engine/editor.md, "A game's own
// wpix-editor".
//
// [Main] exists only in the js/wasm build; [Extension] builds everywhere,
// so a game can share its hooks with native code and tests.
package app
