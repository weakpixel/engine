//go:build editor && !js

// Built with -tags editor, wpix-runtime runs the level editor host on the
// game in the current folder instead of the game (releases have it as
// wpix-level-editor):
//
//	wpix-level-editor [--open key[#room] [--play]] [--shot file.png | --script file.gs] [dir]
//
// The same game.gs main describes the engine, the script systems run in Play,
// and the first level is not started (the editor opens its own file). --shot
// saves a picture of a room or a prefab, or with --play of the running game,
// and quits, without showing a window (package internal/shotenv has the flags).
// The browser build of the editor reads game.gs through the host page (see
// main_editor_js.go).
package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"

	"github.com/weakpixel/engine/editor/host"
	"github.com/weakpixel/engine/formats/fileformat"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/internal/shotenv"
	"github.com/weakpixel/engine/runtime/script"
)

func main() { os.Exit(runEditor(os.Args[1:])) }

// editorFlags are the flags of the level editor.
type editorFlags struct {
	open string
	play bool
	shot shotenv.Flags
}

// check returns an error for flags that do not go together.
func (f editorFlags) check() error {
	err := f.shot.Check()
	if f.open == "" && (f.play || f.shot.Active()) {
		err = errors.Join(err, errors.New("--play, --shot and --script need --open"))
	}
	if f.shot.Script != "" && !f.play {
		err = errors.Join(err, errors.New("--script needs --play: the script runs with the systems of the game"))
	}
	return err
}

// runEditor is main without os.Exit: it returns the exit code.
func runEditor(args []string) int {
	set := flag.NewFlagSet("wpix-level-editor", flag.ContinueOnError)
	var f editorFlags
	set.StringVar(&f.open, "open", "", "asset `key` of the world (one room of it with #room) or prefab to open")
	set.BoolVar(&f.play, "play", false, "start Play in the file of --open")
	f.shot.RegisterScript(set)
	if err := set.Parse(args); err != nil {
		return 2
	}
	if err := f.check(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	dir := "."
	if set.NArg() > 0 {
		dir = set.Arg(0)
	}
	if err := openEditor(dir, f); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// openEditor runs the editor on the game in dir until it ends.
func openEditor(dir string, f editorFlags) error {
	l, err := findLayout(dir)
	if err != nil {
		return err
	}
	if f.shot.Active() {
		if err := errors.Join(shotenv.CheckDisplay(), f.shot.Apply()); err != nil {
			return err
		}
	}
	src, _, err := l.readGame()
	if err != nil {
		return err
	}
	errs := 0
	g, err := hostGame(src, func() (fs.FS, error) { return os.DirFS(l.Assets), nil }, func(cfg game.Config) game.Config {
		if f.shot.Active() {
			cfg.OnAssetError = func(err error) { errs++; fmt.Fprintln(os.Stderr, err) }
		}
		return cfg
	})
	if err != nil {
		return err
	}
	if f.shot.Active() {
		// An error makes the picture wrong: it ends with exit code 1.
		count := func(e *game.Engine) { script.Of(e.World()).AlsoReport(func(error) { errs++ }) }
		setup := g.Setup
		g.Setup = func(e *game.Engine) { setup(e); count(e) }
		g.Prefab = func(e *game.Engine) {
			script.Install(e, script.Config{Output: os.Stdout})
			e.AddRunner(game.StageSimulate, "behaviors", script.Behaviors())
			count(e)
		}
	}
	page := host.PageFromHost()
	page.Ending = func() {
		if errs > 0 {
			shotenv.EndWithin(endGrace, 1)
		}
	}
	if f.open != "" {
		page.Path, page.Play = f.open, f.play
		if fileformat.KindOf(f.open) == fileformat.KindPrefab {
			page.Stage = host.StagePrefab
		}
	}
	if err := host.RunPage(g, livePage(scriptPage(page))); err != nil {
		return err
	}
	if errs > 0 {
		return fmt.Errorf("the game reported %d errors", errs)
	}
	return nil
}
