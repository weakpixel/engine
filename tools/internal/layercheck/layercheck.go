// Package layercheck checks a script game's game.json against its asset
// library: that the tile layers of worlds name collision layers it lists, and
// that the shaders of its room transitions and post effects exist.
package layercheck

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/support/gameconfig"
	"github.com/weakpixel/engine/support/project"
)

// Findings returns an error for every tile layer of a world under the library
// root whose "collisionLayer" is not in the "collisionLayers" of the game's
// game.json, and for every entry of its "transitions" and "post" whose shader
// is not in the library. The game is
// the project the root belongs to. A Go game sets them in code, so it gets no
// findings, and neither does a game.json that does not parse: running the
// game reports that.
func Findings(root string) ([]library.Finding, error) {
	config, err := gameConfig(root)
	if err != nil || config == nil {
		return nil, err
	}
	collision := map[string]bool{}
	for _, l := range config.CollisionLayers {
		collision[l.Name] = true
	}
	fsys := os.DirFS(root)
	out := append(missingShaders(fsys, config.Transitions), missingPostShaders(fsys, config.Post)...)
	err = fs.WalkDir(fsys, ".", func(key string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if library.KindOf(key) != library.KindWorld {
			return nil
		}
		data, err := fs.ReadFile(fsys, key)
		if err != nil {
			return err
		}
		out = append(out, unknownCollisionLayers(key, data, collision)...)
		return nil
	})
	return out, err
}

// unknownCollisionLayers returns an error for each layer of the world key
// whose collision layer is not in names.
func unknownCollisionLayers(key string, data []byte, names map[string]bool) []library.Finding {
	f, err := worldfile.Decode(data)
	if err != nil {
		return nil // the library check reports it
	}
	var out []library.Finding
	for _, l := range f.Layers {
		if l.CollisionLayer != "" && !names[l.CollisionLayer] {
			out = append(out, library.Finding{Severity: library.Error, Path: key,
				Msg: fmt.Sprintf("layers[%s].collisionLayer: %s has no collision layer %q", l.ID, gameconfig.FileName, l.CollisionLayer)})
		}
	}
	return out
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

// missingPostShaders returns an error for each post effect whose shader is
// not in the library fsys.
func missingPostShaders(fsys fs.FS, post []gameconfig.PostEffect) []library.Finding {
	var out []library.Finding
	for _, fx := range post {
		if fx.Shader == "" {
			continue
		}
		if _, err := fs.Stat(fsys, fx.Shader); err != nil {
			out = append(out, library.Finding{Severity: library.Error, Path: gameconfig.FileName,
				Msg: fmt.Sprintf("post: %q: no shader %q", fx.Name, fx.Shader)})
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
