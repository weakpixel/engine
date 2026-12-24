//go:build js && wasm && !editor

// Command wpix-runtime in the browser runs a script game served next to the
// page: game.gs and the asset library over HTTP (see websource.go). `wpix
// run --web` serves it with the asset folder and pushes changes, `wpix
// export --target web` writes a static site. With "?dev" in the page URL the
// page listens to the dev server's change stream, which reloads game.gs and
// the assets.
package main

import (
	"fmt"
	"log"
	"strings"
	"syscall/js"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/asset/httpfs"
	"github.com/weakpixel/engine/scriptgame"
)

func main() {
	loc := js.Global().Get("location")
	base := js.Global().Get("URL").New(".", loc.Get("href")).Get("href").String()
	var watch func(string) <-chan []string
	if strings.Contains(loc.Get("search").String(), "dev") {
		watch = httpfs.WatchChanges
	}
	src, err := newWebSource(base, watch)
	if err != nil {
		log.Fatal(err)
	}
	p, err := newPlayer(src, scriptgame.Start{}, logWriter{}, nil, watchInterval)
	if err != nil {
		log.Fatal(err)
	}
	defer p.Close()
	ebiten.SetWindowTitle(p.game.Title())
	if err := ebiten.RunGame(p); err != nil {
		log.Fatal(err)
	}
}

// logWriter sends script output to the browser console.
type logWriter struct{}

func (logWriter) Write(b []byte) (int, error) {
	fmt.Print(string(b))
	return len(b), nil
}
