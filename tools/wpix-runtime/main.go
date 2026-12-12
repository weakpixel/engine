//go:build !editor

// Command wpix-runtime runs a game written in goscript only: the folder has
// a game.gs and an assets folder, and no Go code.
//
//	wpix-runtime [dir]
//
// dir defaults to the current folder. The command runs game.gs's main, which
// describes the game, builds the engine from the description and opens the
// window. Loose files are watched: changed assets reload in place, and a
// changed game.gs restarts the game in the same window (a version that fails
// prints its errors and the old game keeps running). Built with -tags editor
// it runs the level editor host instead (see main_editor.go). See
// doc/guide/engine/script-games.md.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/hajimehoshi/ebiten/v2"
)

func main() { os.Exit(run(os.Args[1:])) }

// run is main without os.Exit: it returns the exit code.
func run(args []string) int {
	fs := flag.NewFlagSet("wpix-runtime", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	dir := "."
	if fs.NArg() > 0 {
		dir = fs.Arg(0)
	}
	l, err := findLayout(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	p, err := newPlayer(l, os.Stdout, nil, watchInterval)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer p.Close()
	w, h := p.game.WindowSize()
	ebiten.SetWindowSize(w, h)
	ebiten.SetWindowTitle(p.game.Title())
	if err := ebiten.RunGame(p); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
