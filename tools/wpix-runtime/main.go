//go:build !editor && !js

// Command wpix-runtime runs a game written in goscript only: the folder has
// a game.gs, an optional game.json and an assets folder, and no Go code.
//
//	wpix-runtime [--world key [--room id] [--spawn name]] [--shot file.png [--shot-at ticks]] [dir]
//	wpix-runtime --script file.gs [--shots folder] [dir]
//	wpix-runtime --test [--run regexp] [-v] [--json] [dir]
//
// dir defaults to the current folder; without a dir and without a game.gs
// there, the command runs the exported game in the folder of its own
// executable: game.gs and the packed assets next to it, no hot reload
// (wpix export builds that folder). The command runs game.gs's main, which
// describes the game, builds the engine from the description and opens the
// window. Loose files are watched: changed assets reload in place, and a
// changed game.gs or game.json restarts the game in the same window (a version that fails
// prints its errors and the old game keeps running). --world opens the game
// in a room of that world instead of its own first one, also after a
// restart. --shot saves a picture of the game and quits, without showing a
// window, and --script runs a goscript file with the game that takes pictures and
// ends it (package internal/shotenv has the flags). --test runs the tests the game has in goscript, without a window,
// and ends with exit code 1 when one fails (see test.go). Built with -tags editor
// it runs the level editor host instead (see main_editor.go). See
// doc/guide/engine/script-games.md.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/game/scriptgame"
	"github.com/weakpixel/engine/internal/shotenv"
	"github.com/weakpixel/engine/support/project"
)

func main() { os.Exit(run(os.Args[1:])) }

// chooseLayout picks the game to run: the folder named by args, else the
// working folder when it has a game.gs, else the exported game next to the
// executable.
func chooseLayout(args []string) (layout, error) {
	if len(args) > 0 {
		return findLayout(args[0])
	}
	if _, err := os.Stat(project.ScriptGameFile); err != nil {
		if l, err := findExported(); err == nil {
			return l, nil
		}
	}
	return findLayout(".")
}

// run is main without os.Exit: it returns the exit code.
func run(args []string) int {
	fs := flag.NewFlagSet("wpix-runtime", flag.ContinueOnError)
	var start scriptgame.Start
	fs.StringVar(&start.World, "world", "", "asset key of the world to open instead of the game's own (*.world.json)")
	fs.StringVar(&start.Room, "room", "", "room of --world to open (default: the world's default room)")
	fs.StringVar(&start.Spawn, "spawn", "", "spawn point of the room to start on")
	var tests testFlags
	fs.BoolVar(&tests.test, "test", false, "run the tests of the game (*_test.gs) instead of the game, without a window")
	fs.StringVar(&tests.run, "run", "", "with --test, run only the tests whose name matches this regular expression")
	fs.BoolVar(&tests.verbose, "v", false, "with --test, list the tests that passed and what they printed")
	fs.BoolVar(&tests.json, "json", false, "with --test, write one JSON object per line (package support/testreport)")
	var shot shotenv.Flags
	shot.RegisterScript(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if tests.test {
		tests.shots, shot.Shots = shot.Shots, ""
	}
	if err := errors.Join(tests.check(start), shot.Check()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if err := checkStartFlags(start); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if tests.test && shot.Active() {
		fmt.Fprintln(os.Stderr, "--shot and --script do not work with --test: a test takes pictures with t.Shot, and --shots names their folder")
		return 2
	}
	l, err := chooseLayout(fs.Args())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if tests.test {
		if tests.shots != "" {
			if err := shotenv.CheckDisplay(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
		return runTests(l, tests, os.Stdout, os.Stderr)
	}
	if err := checkStart(l, start); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if shot.Active() {
		if err := errors.Join(shotenv.CheckDisplay(), shot.Apply()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	p, err := newPlayer(l, start, os.Stdout, nil, watchInterval)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer p.Close()
	p.once = shot.Active()
	if err := ebiten.RunGame(p); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if p.once && p.errs > 0 {
		fmt.Fprintf(os.Stderr, "the game reported %d errors\n", p.errs)
	}
	if p.once {
		return p.exitCode(nil)
	}
	return 0
}
