package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/weakpixel/engine/project"
)

// layout is where a script game's files are.
type layout struct {
	// Dir is the project folder.
	Dir string
	// GameFile is the path of game.gs.
	GameFile string
	// Assets is the asset root folder.
	Assets string
}

// findLayout finds the script game in dir: game.gs there, and the asset root
// from the .weakpixel.json found from dir (assets.root), else the assets
// folder next to game.gs. It fails when game.gs or the asset folder is
// missing.
func findLayout(dir string) (layout, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return layout{}, err
	}
	l := layout{Dir: abs, GameFile: filepath.Join(abs, project.ScriptGameFile)}
	if _, err := os.Stat(l.GameFile); err != nil {
		return layout{}, fmt.Errorf("no %s in %s: run wpix-runtime in a script game's folder", project.ScriptGameFile, abs)
	}
	l.Assets = filepath.Join(abs, "assets")
	settings, _, err := project.Load(abs)
	if err != nil {
		return layout{}, err
	}
	if settings != nil && settings.AssetsRoot != "" {
		l.Assets = settings.AssetsRoot
	}
	if info, err := os.Stat(l.Assets); err != nil || !info.IsDir() {
		return layout{}, fmt.Errorf("asset folder %s not found", l.Assets)
	}
	return l, nil
}
