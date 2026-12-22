package tilemap

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// A Tiled map whose external tileset is missing still builds: the cells in
// the missing tileset's gid range are placeholder tiles, and the tilesets
// after it keep their gids. The missing file's own error is the only report.
func TestTiledMissingExternalTileset(t *testing.T) {
	// t.tsj has gids 1-4, "gone" 5-8 (6 is the highest used), tall 9.
	for _, gone := range []string{"gone.tsj", "gone.tsx"} {
		t.Run(gone, func(t *testing.T) {
			files := tilesetFiles(t)
			files["m.tmj"] = textFile(`{"orientation":"orthogonal","width":3,"height":1,"tilewidth":8,"tileheight":8,
				"tilesets":[{"firstgid":1,"source":"t.tsj"},{"firstgid":5,"source":"` + gone + `"},{"firstgid":9,"source":"tall.tsj"}],
				"layers":[{"type":"tilelayer","name":"l","width":3,"height":1,"data":[1,6,9]}]}`)
			srv, errs := missingServer(t, files)
			h, err := LoadMapSync(srv.Global(), "m.tmj")
			if err != nil {
				t.Fatalf("a missing tileset fails the map: %v", err)
			}
			m := MapStoreOf(srv).Get(h)
			if len(m.Tilesets) != 3 || m.Tilesets[1].First != 5 || m.Tilesets[2].First != 7 {
				t.Fatalf("tilesets %+v", m.Tilesets)
			}
			l := &m.Layers[0]
			ids := []uint32{l.Cells[0].Tile(), l.Cells[1].Tile(), l.Cells[2].Tile()}
			if ids[0] != 1 || ids[1] != 6 || ids[2] != 7 {
				t.Fatalf("cells %v, want tiles 1, 6 and 7", ids)
			}
			for id, want := range map[uint32]bool{1: false, 5: true, 6: true, 7: false} {
				tile, ok := m.Tile(id)
				if !ok || tile.Placeholder != want {
					t.Errorf("Tile(%d) placeholder=%v ok=%v, want placeholder=%v", id, tile != nil && tile.Placeholder, ok, want)
				}
			}
			if _, ok := m.Tile(8); ok {
				t.Error("an id past the tall tileset is a tile")
			}
			if len(*errs) != 1 || !strings.Contains((*errs)[0].Error(), gone) || strings.Contains((*errs)[0].Error(), "m.tmj") {
				t.Errorf("reported %v, want the missing tileset's error alone", *errs)
			}
		})
	}
}

// Missing image layers and shaders do not fail a Tiled map either.
func TestTiledMissingImageLayer(t *testing.T) {
	files := tilesetFiles(t)
	files["m.tmj"] = textFile(`{"orientation":"orthogonal","width":1,"height":1,"tilewidth":8,"tileheight":8,
		"tilesets":[{"firstgid":1,"source":"t.tsj"}],
		"layers":[{"type":"imagelayer","name":"sky","image":"nope.png"},
			{"type":"tilelayer","name":"l","width":1,"height":1,"data":[1],
				"properties":[{"name":"shader","type":"string","value":"fx/nope.kage"}]}]}`)
	srv, errs := missingServer(t, files)
	h, err := LoadMapSync(srv.Global(), "m.tmj")
	if err != nil {
		t.Fatal(err)
	}
	if m := MapStoreOf(srv).Get(h); len(m.Layers) != 2 || !m.Layers[0].Image.IsZero() || !m.Layers[1].Shader.IsZero() {
		t.Errorf("layers %+v", m.Layers)
	}
	if len(*errs) != 2 {
		t.Fatalf("reported %v, want the image's and the shader's error", *errs)
	}
	for _, want := range []string{"nope.png", "fx/nope.kage"} {
		if !slices.ContainsFunc(*errs, func(err error) bool { return strings.Contains(err.Error(), want) }) {
			t.Errorf("no error names %s: %v", want, *errs)
		}
	}
}

// A tileset that fails to decode (and a missing image layer file) no longer
// fails the map that uses it: each failure is reported by its own asset.
func TestTiledBrokenPartsAreReported(t *testing.T) {
	files := fstest.MapFS{
		"m.tmj": textFile(`{"orientation":"orthogonal","width":1,"height":1,"tilewidth":8,"tileheight":8,
			"tilesets":[{"firstgid":1,"source":"tiles/t.tsj"}],"layers":[]}`),
		"tiles/t.tsj": textFile(`{"image":"t.png","tilewidth":8,"tileheight":8,"columns":1,"tilecount":1,"fillmode":"preserve-aspect-fit"}`),
		"tiles/t.png": pngFile(t, 8, 8),
	}
	srv, errs := missingServer(t, files)
	if _, err := LoadMapSync(srv.Global(), "m.tmj"); err != nil {
		t.Fatalf("a broken tileset fails the map: %v", err)
	}
	if len(*errs) != 1 || !strings.Contains((*errs)[0].Error(), "tiles/t.tsj") || !strings.Contains((*errs)[0].Error(), "fillmode") {
		t.Errorf("reported %v", *errs)
	}
}
