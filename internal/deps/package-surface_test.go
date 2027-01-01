package deps

import (
	"os"
	"path/filepath"
	"testing"
)

// TestPackageSurface keeps the public package tree intentional. Namespace
// directories are allowed to contain packages, but a new first-level source
// package must be added to this inventory before it can enter the module.
func TestPackageSurface(t *testing.T) {
	rootDir := filepath.Join("..", "..")
	allowed := map[string]string{
		"editor":                     "editor runtime and host contracts",
		"formats":                    "public file formats",
		"game":                       "primary game facade",
		"game/scriptgame":            "script-only game loader",
		"game/scriptgame/scripttest": "runner of a script game's tests",
		"gfx":                        "components and render data",
		"godspecs":                   "the engine's GOD files, embedded for wpix",
		"goscript":                   "standalone scripting language",
		"input":                      "input model and sources",
		"internal":                   "engine-only packages",
		"render":                     "renderer and render-facing assets",
		"render/extract":             "render extraction systems",
		"runtime":                    "runtime domains and optional systems",
		"support":                    "host and document support",
		"tools":                      "commands and tool implementation",
		"web":                        "web build support",
		"xmath":                      "standalone game math",
	}

	entries, err := os.ReadDir(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == ".git" {
			continue
		}
		if _, ok := allowed[entry.Name()]; !ok && hasGoFiles(t, filepath.Join(rootDir, entry.Name())) {
			t.Errorf("unclassified first-level Go package directory %q", entry.Name())
		}
	}

	for path, owner := range map[string]string{
		"runtime/anim":          "runtime",
		"runtime/anim/animbody": "runtime",
		"runtime/asset":         "runtime",
		"runtime/assetkind":     "runtime",
		"runtime/camera":        "runtime",
		"runtime/collision":     "runtime",
		"runtime/god":           "runtime",
		"runtime/hierarchy":     "runtime",
		"runtime/motion":        "runtime",
		"runtime/particles":     "runtime",
		"runtime/physics":       "runtime",
		"runtime/prefab":        "runtime",
		"runtime/resolver":      "runtime",
		"runtime/room":          "runtime",
		"runtime/script":        "runtime",
		"runtime/sound":         "runtime",
		"runtime/speech":        "runtime",
		"runtime/tilemap":       "runtime",
		"runtime/tween":         "runtime",
		"runtime/worldmap":      "runtime",
		"formats/animfile":      "formats",
		"formats/atlasfile":     "formats",
		"formats/fileformat":    "formats",
		"formats/fxfile":        "formats",
		"formats/shaderparam":   "formats",
		"formats/textureatlas":  "formats",
		"formats/tiled":         "formats",
		"formats/tilesetedit":   "formats",
		"formats/worldfile":     "formats",
		"support/gameconfig":    "support",
		"support/jsonedit":      "support",
		"support/project":       "support",
		"support/release":       "support",
		"support/testreport":    "support",
		"support/tiledimport":   "support",
		"support/worldedit":     "support",
	} {
		if _, err := os.Stat(filepath.Join(rootDir, path)); err != nil {
			t.Errorf("documented %s package owner %q is missing: %v", path, owner, err)
		}
	}
}

func hasGoFiles(t *testing.T, dir string) bool {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".go" {
			return true
		}
	}
	return false
}
