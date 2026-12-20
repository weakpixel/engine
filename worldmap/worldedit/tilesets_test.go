package worldedit

import (
	"testing"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

func TestAddTileset(t *testing.T) {
	doc := []byte(testWorld)
	got, err := AddTileset(doc, worldfile.Tileset{ID: "cave", Source: "tiles/cave.tsj"})
	if err != nil {
		t.Fatal(err)
	}
	f := mustWorld(t, got)
	if len(f.Tilesets) != 3 || f.Tilesets[2] != (worldfile.Tileset{ID: "cave", Source: "tiles/cave.tsj"}) {
		t.Errorf("tilesets = %+v", f.Tilesets)
	}
	if roomText(t, got, "a") != roomText(t, doc, "a") {
		t.Error("the rooms changed")
	}
	bad := []struct {
		name string
		ts   worldfile.Tileset
		want string
	}{
		{"no id", worldfile.Tileset{Source: "x.tsj"}, "a tileset needs an id"},
		{"no source", worldfile.Tileset{ID: "x"}, `tileset "x" needs a source`},
		{"taken", worldfile.Tileset{ID: "t", Source: "x.tsj"}, `already has a tileset "t"`},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			_, err := AddTileset(doc, c.ts)
			wantErr(t, err, c.want)
		})
	}
}

func TestRemoveTileset(t *testing.T) {
	doc, err := AddTileset([]byte(testWorld), worldfile.Tileset{ID: "cave", Source: "tiles/cave.tsj"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := RemoveTileset(doc, "cave")
	if err != nil {
		t.Fatal(err)
	}
	if f := mustWorld(t, got); len(f.Tilesets) != 2 || f.Tilesets[0].ID != "t" {
		t.Errorf("tilesets = %+v", f.Tilesets)
	}
	_, err = RemoveTileset(doc, "t")
	wantErr(t, err, `tileset "t" is used by the tile layers ground, data`)
	_, err = RemoveTileset(doc, "x")
	wantErr(t, err, `the world has no tileset "x"`)
}

func TestRenameTileset(t *testing.T) {
	doc := []byte(testWorld)
	got, err := RenameTileset(doc, "t", "forest")
	if err != nil {
		t.Fatal(err)
	}
	f := mustWorld(t, got)
	if f.Tilesets[0].ID != "forest" {
		t.Errorf("tileset id = %q", f.Tilesets[0].ID)
	}
	for _, id := range []string{"ground", "data"} {
		if l, _ := f.Layer(id); l.Tilesets[0] != "forest" {
			t.Errorf("layer %s uses %v", id, l.Tilesets)
		}
	}
	if roomText(t, got, "b") != roomText(t, doc, "b") {
		t.Error("cells without a set changed")
	}

	// A cell that names the tileset gets the new id.
	got, err = RenameTileset(doc, "u", "rock")
	if err != nil {
		t.Fatal(err)
	}
	r, _ := mustWorld(t, got).Room("b")
	if c := r.Layers["ground"].Tiles[1]; c.Set != "rock" || c.ID != 1 {
		t.Errorf("cell %+v", c)
	}
	if roomText(t, got, "c") != roomText(t, doc, "c") {
		t.Error("room c changed")
	}
	if same, err := RenameTileset(doc, "t", "t"); err != nil || string(same) != string(doc) {
		t.Errorf("a rename to the same id changed the text (err %v)", err)
	}
	bad := []struct {
		name, id, newID, want string
	}{
		{"unknown", "x", "y", `no tileset "x"`},
		{"empty", "t", "", "a tileset needs an id"},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			_, err := RenameTileset(doc, c.id, c.newID)
			wantErr(t, err, c.want)
		})
	}
	two, _ := AddTileset(doc, worldfile.Tileset{ID: "cave", Source: "c.tsj"})
	_, err = RenameTileset(two, "t", "cave")
	wantErr(t, err, `already has a tileset "cave"`)
}
