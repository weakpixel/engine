//go:build editor && js && wasm

// Built with -tags editor for the browser, wpix-runtime is the level editor
// of a script game: the host page (the Studio's) passes the texts of game.gs
// and game.json in globalThis.weakpixelHost (gameScript, gameConfig) and the assets over HTTP, and the
// game is described exactly as in the native editor (see main_editor.go).
// There is no file watcher: the host loads the page again when one of them
// changes, or sends the new post effects of game.json (livePage). A game
// that does not load shows no game; its errors, with positions, go to the
// host as "error" messages.
package main

import (
	"log"

	"github.com/weakpixel/engine/editor/host"
	"github.com/weakpixel/engine/editor/hostlink"
)

func main() {
	page := scriptPage(host.PageFromHost())
	g, err := loadHostGame(hostlink.GameScript(), hostlink.GameConfig())
	if err != nil {
		g, page = failedPage(page, err)
	} else {
		page = livePage(page)
	}
	if err := host.RunPage(g, page); err != nil {
		log.Fatal(err)
	}
}
