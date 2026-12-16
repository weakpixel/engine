//go:build editor && !js

// Built with -tags editor, wpix-runtime runs the level editor host on the
// game in the current folder instead of the game: the same game.gs main
// describes the engine, the script systems run in Play, and the first level
// is not started (the editor opens its own file). The browser build of the
// editor reads game.gs through the host page (see main_editor_js.go).
package main

import (
	"io/fs"
	"log"
	"os"

	"github.com/weakpixel/engine/editor/host"
)

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	l, err := findLayout(dir)
	if err != nil {
		log.Fatal(err)
	}
	src, err := os.ReadFile(l.GameFile)
	if err != nil {
		log.Fatal(err)
	}
	g, err := hostGame(l.GameFile, src, func() (fs.FS, error) { return os.DirFS(l.Assets), nil }, nil)
	if err != nil {
		log.Fatal(err)
	}
	if err := host.RunPage(g, scriptPage(host.PageFromHost())); err != nil {
		log.Fatal(err)
	}
}
