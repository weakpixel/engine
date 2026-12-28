package mcpserver

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/formats/fileformat"
)

func TestCheckAssetKey(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"a.tsj": "{}", "b.sheet.json": "{}", "a.anim.json": "{}", "music/m.ogg": "", "s.ogg": "", "x.png": "", "f.ttf": "", "n.gs": "",
		"a.xml":    `<TextureAtlas/>`,
		"b.xml":    `<map/>`,
		"h.json":   `{"frames":[],"meta":{"app":"Aseprite"}}`,
		"any.json": `{}`,
	} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tl := &tools{p: &Project{AssetRoot: root}}
	for _, tt := range []struct{ field, key, want string }{
		{"sprite", "x.png", ""},
		{"sprite", "a.tsj#1", ""},
		{"sprite", "a.xml#coin", ""},
		{"sprite", "b.sheet.json#0", "use a Tiled tileset"},
		{"sprite", "h.json#h 0", ""},
		{"clip", "h.json#run", ""},
		{"runtime/sound", "music/m.ogg", ""},
		{"music", "s.ogg", ""},
		{"font", "f.ttf#16", ""},
		{"runtime/script", "n.gs", ""},
		{"voice", "chirpy", ""},
		{"own", "any.json", ""}, // a game's own asset kind

		{"runtime/script", "x.png", "is a texture, the field takes a script"},
		{"sprite", "a.anim.json#run", "is a anim, the field takes a sprite"},
		{"sprite", "any.json", "is a file of no known kind"},
		{"sprite", "b.xml", "is a map, the field takes a sprite"},
		{"sprite", "gone.png", "does not exist"},
	} {
		got := tl.checkAssetKey(tt.field, tt.key)
		if tt.want == "" && got != "" || !strings.Contains(got, tt.want) {
			t.Errorf("%s = %s: %q, want %q", tt.field, tt.key, got, tt.want)
		}
	}
}

// TestListAssetsKinds: list_assets can filter by every kind of the library.
func TestListAssetsKinds(t *testing.T) {
	for _, k := range fileformat.Kinds() {
		for _, s := range k.Suffixes() {
			if kind := string(library.KindOf("a" + s)); !slices.Contains(assetKinds, kind) {
				t.Errorf("list_assets has no kind %s", kind)
			}
		}
	}
}
