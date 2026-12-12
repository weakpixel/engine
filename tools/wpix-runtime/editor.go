//go:build editor

package main

import (
	"io/fs"
	"os"

	"github.com/weakpixel/engine/editor/host"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/script"
	"github.com/weakpixel/engine/scriptgame"
)

// hostGame loads game.gs and describes the game to the level editor host:
// the engine config from the description, and Setup (the script systems,
// behaviors and scenes) without Start, because the editor opens the level
// itself. tune, when not nil, changes the engine config (tests).
func hostGame(l layout, tune func(game.Config) game.Config) (host.Game, error) {
	src, err := os.ReadFile(l.GameFile)
	if err != nil {
		return host.Game{}, err
	}
	g, err := scriptgame.Load(l.GameFile, src)
	if err != nil {
		return host.Game{}, err
	}
	return host.Game{
		FS:    func() (fs.FS, error) { return os.DirFS(l.Assets), nil },
		Level: g.FirstLevel(),
		Config: func(fsys fs.FS) (game.Config, error) {
			var cfg game.Config
			if tune != nil {
				cfg = tune(cfg)
			}
			return g.Config(cfg, fsys)
		},
		Setup: func(e *game.Engine) { g.Setup(e, script.Config{}) },
	}, nil
}
