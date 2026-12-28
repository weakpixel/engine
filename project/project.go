// Package project loads .weakpixel.json, the project settings file that gives
// the tools (`wpix gen`, `wpix doc`, `wpix mcp`, `wpix-editor`) and editor
// hosts their defaults. The format is described in doc/guide/project-file.md.
// It imports the standard library only.
package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// FileName is the name of the settings file.
const FileName = ".weakpixel.json"

// SnapModes are the values of "editor.snap", the names of the editor's snap
// modes (editor.SnapMode): whole world units, multiples of the grid step,
// no rounding. The package does not import the editor, which needs Ebiten.
var SnapModes = []string{"pixel", "grid", "free"}

// snapModeNames lists SnapModes for an error message: "pixel, grid or free".
func snapModeNames() string {
	n := len(SnapModes)
	return strings.Join(SnapModes[:n-1], ", ") + " or " + SnapModes[n-1]
}

// Settings is the content of a .weakpixel.json. Paths are absolute: Load
// resolves them against the directory of the file. A path that the file
// leaves out is "".
type Settings struct {
	// Dir is the directory holding the settings file (the project root).
	Dir string

	// Engine is the Weakpixel engine release a script project pins
	// ("engine"), such as "v0.3.0"; "" when the file leaves it out. A
	// project with a go.mod takes its engine version from there instead.
	Engine string

	// GODSpecs is the folder go generate writes every package's GOD into
	// ("god.specs"), and the default input of god-doc. "" when the file
	// leaves it out: [DefaultSpecs] is the default then.
	GODSpecs string
	// GODOut is where god-doc -format god writes the merged project GOD
	// ("god.out").
	GODOut string
	// GODDocOut is god-doc's default output directory ("godDoc.out").
	GODDocOut string

	// SchemaOut is the folder `wpix schema` writes the JSON schemas
	// into ("schema.out").
	SchemaOut string

	// AssetsRoot is the asset library root ("assets.root").
	AssetsRoot string
	// AssetsPrefabs is the folder of new prefabs under AssetsRoot, a
	// slash-separated relative path ("assets.prefabs").
	AssetsPrefabs string

	// EditorGame is the directory of the package the editor builds
	// ("editor.game").
	EditorGame string
	// EditorTags are the build tags of the editor's wasm build
	// ("editor.tags"); nil when the file leaves them out.
	EditorTags []string
	// EditorTools is the directory of the game's own wpix-editor main
	// package, which calls editor/app's Main with the game's extension
	// ("editor.tools"). Hosts build it instead of the engine's
	// tools/wpix-editor for the tools and the prefab stage; "" for the
	// engine's. The engine itself does not read it.
	EditorTools string
	// EditorSnap is the drag snap mode ("editor.snap"): one of SnapModes,
	// or "" when the file leaves it out, which hosts take as "pixel".
	EditorSnap string
	// EditorGrid is the value of "editor.grid" (greater than 0), nil when the
	// file leaves it out. No editor uses it: the grids of a world are in its
	// document.
	EditorGrid *float64
	// EditorScreenshots is the folder a host saves screenshots to
	// ("editor.screenshots"), "" for the host's default (screenshots next
	// to the settings file).
	EditorScreenshots string
	// EditorPrefabBackground is the prefab stage's background colour as
	// "#rrggbb" ("editor.prefab.background"), "" for the default.
	EditorPrefabBackground string
	// EditorPrefabGrid is the prefab stage's grid step in world units
	// ("editor.prefab.grid", greater than 0); nil for the default, 16.
	EditorPrefabGrid *float64
	// EditorRate holds the editor build's tick rates ("editor.rate"); a
	// nil field keeps the host's default.
	EditorRate EditorRate
}

// EditorRate is "editor.rate": the tick rates of the editor build in ticks
// per second (see editor.Rates). Nil keeps the default.
type EditorRate struct {
	// Idle is the rate while nothing happens in edit mode (0 or more).
	Idle *int `json:"idle,omitempty"`
	// Active is the rate while the user works in the view (1 or more).
	Active *int `json:"active,omitempty"`
	// Hidden is the rate while the view is not on screen (0 or more; 0
	// stops ticks).
	Hidden *int `json:"hidden,omitempty"`
}

// file is the JSON layout of the settings file.
type file struct {
	Engine *string `json:"engine"`
	GOD    *struct {
		Specs string `json:"specs"`
		Out   string `json:"out"`
	} `json:"runtime/god"`
	GODDoc *struct {
		Out string `json:"out"`
	} `json:"godDoc"`
	Schema *struct {
		Out string `json:"out"`
	} `json:"schema"`
	Assets *struct {
		Root    string `json:"root"`
		Prefabs string `json:"prefabs"`
	} `json:"assets"`
	Editor *struct {
		Game   string   `json:"game"`
		Tags   []string `json:"tags"`
		Tools  string   `json:"tools"`
		Snap   string   `json:"snap"`
		Grid   *float64 `json:"grid"`
		Shots  string   `json:"screenshots"`
		Prefab *struct {
			Background string   `json:"background"`
			Grid       *float64 `json:"grid"`
		} `json:"runtime/prefab"`
		Rate *EditorRate `json:"rate"`
	} `json:"editor"`
}

// Load finds the settings file by walking up from dir to the first
// directory that has one, and reads it. The walk stops at the root of the Go
// module holding dir (the first directory with a go.mod), or at a script game's
// folder (one with a game.gs), so a nested module never picks up the settings
// of an enclosing one and, for example, writes its GOD files into another
// module's specs folder. Without a file it returns
// nil settings, an empty path and no error. Unknown keys and other problems
// with the file are all reported in one error that names the file.
func Load(dir string) (*Settings, string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, "", err
	}
	for {
		path := filepath.Join(dir, FileName)
		data, err := os.ReadFile(path)
		switch {
		case err == nil:
			s, err := parse(data, dir)
			if err != nil {
				return nil, path, fmt.Errorf("%s: %w", path, err)
			}
			return s, path, nil
		case !errors.Is(err, fs.ErrNotExist):
			return nil, path, err
		}
		parent := filepath.Dir(dir)
		if parent == dir || isModuleRoot(dir) {
			return nil, "", nil
		}
		dir = parent
	}
}

// DefaultGODSpecs is the folder, relative to the module root, that holds the
// GOD files when no file or no "god.specs" key sets one. It is build output
// (ignored by git).
const DefaultGODSpecs = "build/god"

// DefaultSpecs returns the default GOD specs folder for the project around
// dir: build/god below the module holding dir (below dir itself when no
// go.mod is found). Settings.GODSpecs, when set, wins over it.
func DefaultSpecs(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return filepath.FromSlash(DefaultGODSpecs)
	}
	for d := abs; ; {
		if isModuleRoot(d) {
			return filepath.Join(d, filepath.FromSlash(DefaultGODSpecs))
		}
		parent := filepath.Dir(d)
		if parent == d {
			return filepath.Join(abs, filepath.FromSlash(DefaultGODSpecs))
		}
		d = parent
	}
}

// ScriptGameFile is the main script of a script-only game. Its folder is a
// project root like a Go module's.
const ScriptGameFile = "game.gs"

// isModuleRoot reports whether dir holds a go.mod, or a game.gs, the root of a
// game without Go code.
func isModuleRoot(dir string) bool {
	for _, name := range []string{"go.mod", ScriptGameFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

// parse decodes a settings file found in dir.
func parse(data []byte, dir string) (*Settings, error) {
	if err := checkKeys(data); err != nil {
		return nil, err
	}
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	s := &Settings{Dir: dir}
	abs := func(p string) string {
		if p == "" || filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(dir, filepath.FromSlash(p))
	}
	if f.GOD != nil {
		s.GODSpecs = abs(f.GOD.Specs)
		s.GODOut = abs(f.GOD.Out)
	}
	if f.GODDoc != nil {
		s.GODDocOut = abs(f.GODDoc.Out)
	}
	if f.Schema != nil {
		s.SchemaOut = abs(f.Schema.Out)
	}
	var errs []error
	if f.Engine != nil {
		s.Engine = *f.Engine
		if !engineVersion.MatchString(s.Engine) {
			errs = append(errs, fmt.Errorf("engine: %q is not a release version such as v0.3.0", s.Engine))
		}
	}
	if a := f.Assets; a != nil {
		s.AssetsRoot = abs(a.Root)
		s.AssetsPrefabs = path.Clean(filepath.ToSlash(a.Prefabs))
		if a.Prefabs == "" {
			s.AssetsPrefabs = ""
		} else if path.IsAbs(s.AssetsPrefabs) || s.AssetsPrefabs == ".." || strings.HasPrefix(s.AssetsPrefabs, "../") {
			errs = append(errs, fmt.Errorf("assets.prefabs: %q must be a folder inside assets.root", a.Prefabs))
		}
	}
	if e := f.Editor; e != nil {
		s.EditorGame = abs(e.Game)
		s.EditorTags = e.Tags
		s.EditorTools = abs(e.Tools)
		s.EditorSnap = e.Snap
		s.EditorScreenshots = abs(e.Shots)
		s.EditorGrid = e.Grid
		if e.Snap != "" && !slices.Contains(SnapModes, e.Snap) {
			errs = append(errs, fmt.Errorf("editor.snap: %q is not %s", e.Snap, snapModeNames()))
		}
		if e.Grid != nil && !(*e.Grid > 0) {
			errs = append(errs, fmt.Errorf("editor.grid: %v is not greater than 0", *e.Grid))
		}
		if p := e.Prefab; p != nil {
			s.EditorPrefabBackground, s.EditorPrefabGrid = p.Background, p.Grid
			if p.Background != "" && !hexColor.MatchString(p.Background) {
				errs = append(errs, fmt.Errorf("editor.prefab.background: %q is not a #rrggbb colour", p.Background))
			}
			if p.Grid != nil && !(*p.Grid > 0) {
				errs = append(errs, fmt.Errorf("editor.prefab.grid: %v is not greater than 0", *p.Grid))
			}
		}
		if r := e.Rate; r != nil {
			s.EditorRate = *r
			for _, c := range []struct {
				name string
				v    *int
				min  int
			}{{"idle", r.Idle, 0}, {"active", r.Active, 1}, {"hidden", r.Hidden, 0}} {
				if c.v != nil && *c.v < c.min {
					errs = append(errs, fmt.Errorf("editor.rate.%s: %d is below %d", c.name, *c.v, c.min))
				}
			}
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return s, nil
}

// engineVersion is the form of "engine": v, a semantic version and an
// optional pre-release suffix.
var engineVersion = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?$`)

// hexColor is the colour form of editor.prefab.background.
var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// known lists the allowed keys per object path ("" is the top level). A
// key whose own path is a key of known holds an object.
var known = map[string][]string{
	"":              {"engine", "runtime/god", "godDoc", "schema", "assets", "editor"},
	"runtime/god":           {"specs", "out"},
	"godDoc":        {"out"},
	"schema":        {"out"},
	"assets":        {"root", "prefabs"},
	"editor":        {"game", "tags", "tools", "snap", "grid", "screenshots", "runtime/prefab", "rate"},
	"editor.prefab": {"background", "grid"},
	"editor.rate":   {"idle", "active", "hidden"},
}

// checkKeys reports every unknown key of data at once, so a typo never
// passes silently. json.Decoder.DisallowUnknownFields would stop at the
// first one.
func checkKeys(data []byte) error {
	var top map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&top); err != nil {
		return err
	}
	return errors.Join(checkObject("", top)...)
}

// checkObject checks the keys of the object at path, and those of its
// nested objects.
func checkObject(path string, obj map[string]json.RawMessage) []error {
	var errs []error
	for _, key := range slices.Sorted(maps.Keys(obj)) {
		full := key
		if path != "" {
			full = path + "." + key
		}
		if !slices.Contains(known[path], key) {
			errs = append(errs, fmt.Errorf("unknown key %q", full))
			continue
		}
		if _, isObject := known[full]; !isObject {
			continue
		}
		var sub map[string]json.RawMessage
		if err := json.Unmarshal(obj[key], &sub); err != nil {
			errs = append(errs, fmt.Errorf("%s: want an object", full))
			continue
		}
		errs = append(errs, checkObject(full, sub)...)
	}
	return errs
}

// Keys lists the allowed keys per object path ("" is the top level), for
// tools that describe the file, such as `wpix schema`.
func Keys() map[string][]string { return maps.Clone(known) }
