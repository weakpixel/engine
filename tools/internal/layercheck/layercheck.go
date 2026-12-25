// Package layercheck checks that the prefabs of a script game name screen
// layers that its game.json lists.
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
// "layer" is not in the "screenLayers" of the game's game.json. The game is
// the project the root belongs to. A Go game sets its layers in code, so it
// gets no findings, and neither does a game.json that does not parse: running
// the game reports that.
func Findings(root string) ([]library.Finding, error) {
	names, ok, err := layerNames(root)
	if err != nil || !ok {
		return nil, err
	}
	var out []library.Finding
	fsys := os.DirFS(root)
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

// layerNames returns the screen layers of the script game root belongs to; ok
// is false when there is nothing to check against.
func layerNames(root string) (names map[string]bool, ok bool, err error) {
	_, settings, err := project.Load(root)
	if err != nil || settings == "" {
		return nil, false, nil
	}
	dir := filepath.Dir(settings)
	if _, err := os.Stat(filepath.Join(dir, project.ScriptGameFile)); err != nil {
		return nil, false, nil
	}
	names = map[string]bool{}
	text, err := os.ReadFile(filepath.Join(dir, gameconfig.FileName))
	if errors.Is(err, fs.ErrNotExist) {
		return names, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	c, err := gameconfig.Parse(gameconfig.FileName, text)
	if err != nil {
		return nil, false, nil
	}
	for _, l := range c.ScreenLayers {
		names[l.ID] = true
	}
	return names, true, nil
}
