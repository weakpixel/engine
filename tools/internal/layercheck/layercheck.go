// Package layercheck checks a script game's game.json against its asset
// library: that prefabs name screen layers it lists, and that the shaders of
// its room transitions exist.
package layercheck

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/weakpixel/engine/asset/library"
	"github.com/weakpixel/engine/gameconfig"
	"github.com/weakpixel/engine/project"
)

// Findings returns an error for every prefab under the library root whose
// "layer" is not in the "screenLayers" of the game's game.json, and for every
// entry of its "transitions" whose shader is not in the library. The game is
// the project the root belongs to. A Go game sets both in code, so it gets no
// findings, and neither does a game.json that does not parse: running the
// game reports that.
func Findings(root string) ([]library.Finding, error) {
	config, err := gameConfig(root)
	if err != nil || config == nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, l := range config.ScreenLayers {
		names[l.ID] = true
	}
	fsys := os.DirFS(root)
	out := missingShaders(fsys, config.Transitions)
	err = fs.WalkDir(fsys, ".", func(key string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || library.KindOf(key) != library.KindPrefab {
			return err
		}
		data, err := fs.ReadFile(fsys, key)
		if err != nil {
			return err
		}
		var doc struct {
			Layer string `json:"layer"`
		}
		if json.Unmarshal(data, &doc) == nil && doc.Layer != "" && !names[doc.Layer] {
			out = append(out, library.Finding{Severity: library.Error, Path: key,
				Msg: fmt.Sprintf("layer: %s has no screen layer %q", gameconfig.FileName, doc.Layer)})
		}
		return nil
	})
	return out, err
}

// missingShaders returns an error for each transition whose shader is not in
// the library fsys.
func missingShaders(fsys fs.FS, transitions []gameconfig.Transition) []library.Finding {
	var out []library.Finding
	for _, t := range transitions {
		if _, err := fs.Stat(fsys, t.Shader); err != nil {
			out = append(out, library.Finding{Severity: library.Error, Path: gameconfig.FileName,
				Msg: fmt.Sprintf("transitions: %q: no shader %q", t.Name, t.Shader)})
		}
	}
	return out
}

// gameConfig returns the settings of the script game root belongs to, empty
// ones without a game.json; nil when there is nothing to check against.
func gameConfig(root string) (*gameconfig.Config, error) {
	_, settings, err := project.Load(root)
	if err != nil || settings == "" {
		return nil, nil
	}
	dir := filepath.Dir(settings)
	if _, err := os.Stat(filepath.Join(dir, project.ScriptGameFile)); err != nil {
		return nil, nil
	}
	text, err := os.ReadFile(filepath.Join(dir, gameconfig.FileName))
	if errors.Is(err, fs.ErrNotExist) {
		return &gameconfig.Config{}, nil
	}
	if err != nil {
		return nil, err
	}
	c, err := gameconfig.Parse(gameconfig.FileName, text)
	if err != nil {
		return nil, nil
	}
	return c, nil
}
