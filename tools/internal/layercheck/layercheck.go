// Package layercheck checks what the library check does not know: the
// collision categories in prefabs, worlds and scripts, and that the shaders
// of the room transitions and post effects in a script game's game.json
// exist.
package layercheck

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/support/gameconfig"
	"github.com/weakpixel/engine/support/project"
)

// Findings returns an error for every old or wrong collision setting of a
// collider or a tile layer under the library root, and for every entry of
// "transitions" and "post" in game.json whose shader is not in the library.
// For a script game it adds a warning for each category that a collider
// reacts to and nothing has. A Go game sets such things in code, so it gets
// only the first, and a game.json that does not parse is left out: running
// the game reports that.
func Findings(root string) ([]library.Finding, error) {
	fsys := os.DirFS(root)
	use, err := readCategories(fsys)
	if err != nil {
		return nil, err
	}
	out := use.findings
	dir, isScript := scriptGame(root)
	if !isScript {
		return out, nil
	}
	if text, err := os.ReadFile(filepath.Join(dir, project.ScriptGameFile)); err == nil {
		use.addScript(text)
	}
	out = append(out, use.unmatched()...)
	config, err := gameConfig(dir)
	if err != nil || config == nil {
		return out, err
	}
	return append(append(out, missingShaders(fsys, config.Transitions)...), missingPostShaders(fsys, config.Post)...), nil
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

// scriptGame returns the folder of the script game that the library root
// belongs to, and false when it belongs to none.
func scriptGame(root string) (dir string, ok bool) {
	_, settings, err := project.Load(root)
	if err != nil || settings == "" {
		return "", false
	}
	dir = filepath.Dir(settings)
	_, err = os.Stat(filepath.Join(dir, project.ScriptGameFile))
	return dir, err == nil
}

// gameConfig returns the settings of the script game in dir, nil when it has
// no game.json or one that does not parse.
func gameConfig(dir string) (*gameconfig.Config, error) {
	text, err := os.ReadFile(filepath.Join(dir, gameconfig.FileName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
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
