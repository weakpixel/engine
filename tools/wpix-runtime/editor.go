//go:build editor

package main

import (
	"errors"
	"io/fs"
	"os"

	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/editor/bridge"
	"github.com/weakpixel/engine/editor/host"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/scriptgame"
	"github.com/weakpixel/engine/runtime/script"
	"github.com/weakpixel/engine/support/gameconfig"
)

// hostGame loads the files of the game (their names are in its error
// positions) and describes the game to the level editor host: the engine
// config from the description, and Setup (the script systems, behaviors and
// scenes) without Start, because the editor opens the world itself. assets
// returns the game's own asset files (nil for none: a browser page serves
// them). What scripts print goes to standard output, in a browser its
// console; their errors reach the host page (host.Build). tune, when not nil, changes the engine config (tests). Native and
// browser mains share it.
func hostGame(src scriptgame.Source, assets func() (fs.FS, error), tune func(game.Config) game.Config) (host.Game, error) {
	src.Direct, src.Tests = true, true
	g, err := scriptgame.Load(src)
	if err != nil {
		return host.Game{}, err
	}
	return host.Game{
		FS:    assets,
		World: g.FirstRoomPath(),
		Config: func(fsys fs.FS) (game.Config, error) {
			var cfg game.Config
			if tune != nil {
				cfg = tune(cfg)
			}
			return g.Config(cfg, fsys)
		},
		Setup: func(e *game.Engine) { g.Setup(e, script.Config{Output: os.Stdout}) },
	}, nil
}

// loadHostGame is hostGame for the texts of game.gs and game.json a host page
// passes: no game.gs is an error, since there is no game to edit, and "" for
// game.json is a game without the file.
func loadHostGame(text, config string) (host.Game, error) {
	if text == "" {
		return host.Game{}, errors.New("game.gs: the host page passed no game.gs text")
	}
	src := scriptgame.Source{Name: scriptgame.GameFile, Text: []byte(text), ConfigName: gameconfig.FileName}
	if config != "" {
		src.Config = []byte(config)
	}
	return hostGame(src, nil, nil)
}

// scriptPage returns p with a Connect that advertises the game.script,
// game.config and game.run-world capabilities, so a host knows that this
// build opens script games, that it reads game.json, and that the runtime of
// its release runs a chosen world.
func scriptPage(p host.Page) host.Page {
	connect := p.Connect
	p.Connect = func(cfg editor.Config) (*bridge.Bridge, bool) {
		if connect == nil {
			return nil, false
		}
		b, ok := connect(cfg)
		if ok {
			b.AddCapability(bridge.CapGameScript)
			b.AddCapability(bridge.CapGameConfig)
			b.AddCapability(bridge.CapGameRunWorld)
		}
		return b, ok
	}
	return p
}

// livePage returns p with a Connect that lets the host change the post effects
// of game.json while the page runs. It is only for a game that loaded: a host
// loads a failed page again on every change, which may repair it.
func livePage(p host.Page) host.Page {
	connect := p.Connect
	p.Connect = func(cfg editor.Config) (*bridge.Bridge, bool) {
		if connect == nil {
			return nil, false
		}
		b, ok := connect(cfg)
		if ok {
			b.OnPostEffects(func(list []byte) error {
				effects, err := scriptgame.ParsePost(list)
				if err != nil {
					return err
				}
				return b.Engine().ReconfigurePost(effects)
			})
		}
		return b, ok
	}
	return p
}

// failedPage returns the page that shows no game for game files whose load
// failed with err: p connects to the host as usual and reports every error
// of err (one message each, with its position) right after "ready". The game
// it runs is an empty one, so the host stays connected and the Problems of
// the host stay current until the next page.
func failedPage(p host.Page, err error) (host.Game, host.Page) {
	connect := p.Connect
	p.Connect = func(cfg editor.Config) (*bridge.Bridge, bool) {
		if connect == nil {
			return nil, false
		}
		b, ok := connect(cfg)
		if ok {
			for _, e := range splitErrors(err) {
				b.ReportError(e)
			}
		}
		return b, ok
	}
	p.Path = ""
	return host.Game{
		Config: func(fs.FS) (game.Config, error) { return game.Config{}, nil },
	}, p
}

// splitErrors returns the errors that err joins, or err alone.
func splitErrors(err error) []error {
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		return j.Unwrap()
	}
	return []error{err}
}
