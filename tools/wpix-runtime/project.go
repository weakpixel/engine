package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/weakpixel/engine/game/scriptgame"
	"github.com/weakpixel/engine/support/gameconfig"
	"github.com/weakpixel/engine/support/project"
)

// layout is where a script game's files are.
type layout struct {
	// Dir is the project folder.
	Dir string
	// GameFile is the path of game.gs.
	GameFile string
	// Assets is the asset root folder.
	Assets string
	// Exported marks the folder of an exported game: the packed asset
	// library and game.gs next to the executable, with no hot reload.
	Exported bool
}

// configFile is the path of game.json, which need not exist.
func (l layout) configFile() string { return filepath.Join(l.Dir, gameconfig.FileName) }

// readGame implements source. The stamp is taken first, so a save while the
// files are read shows as another version.
func (l layout) readGame() (scriptgame.Source, stamp, error) {
	version, err := l.gameStamp()
	if err != nil {
		return scriptgame.Source{}, stamp{}, err
	}
	src, err := scriptgame.ReadSource(os.DirFS(l.Dir))
	src.Name, src.ConfigName = l.GameFile, l.configFile()
	return src, version, err
}

// gameStamp implements source. The stamps are the modification times.
func (l layout) gameStamp() (stamp, error) {
	game, err := os.Stat(l.GameFile)
	if err != nil {
		return stamp{}, err
	}
	s := stamp{game: game.ModTime().String()}
	config, err := os.Stat(l.configFile())
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return stamp{}, err
	}
	s.config = config.ModTime().String()
	return s, nil
}

// assetFS implements source.
func (l layout) assetFS() fs.FS { return os.DirFS(l.Assets) }

// watching implements source: an exported game is a packed library that
// does not change.
func (l layout) watching() bool { return !l.Exported }

// assetChanges implements source.
func (layout) assetChanges() <-chan []string { return nil }

// findExported finds the exported game next to the executable: game.gs and
// the packed asset library in the folder that holds the executable.
func findExported() (layout, error) {
	exe, err := os.Executable()
	if err != nil {
		return layout{}, err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exportedLayout(filepath.Dir(exe))
}

// exportedLayout is the exported game in dir: game.gs and a packed library
// in assets/ (the catalog and the packs), with no .weakpixel.json lookup.
func exportedLayout(dir string) (layout, error) {
	l := layout{
		Dir: dir, GameFile: filepath.Join(dir, project.ScriptGameFile),
		Assets: filepath.Join(dir, "assets"), Exported: true,
	}
	if _, err := os.Stat(l.GameFile); err != nil {
		return layout{}, fmt.Errorf("no %s next to the program in %s", project.ScriptGameFile, dir)
	}
	if info, err := os.Stat(l.Assets); err != nil || !info.IsDir() {
		return layout{}, fmt.Errorf("no assets folder next to the program in %s", dir)
	}
	return l, nil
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
