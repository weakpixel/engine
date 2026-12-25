package worldedit

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

func TestDuplicateLayer(t *testing.T) {
	doc := []byte(testWorld)
	t.Run("with content", func(t *testing.T) {
		got, err := DuplicateLayer(doc, "ground", "ground2", true)
		if err != nil {
			t.Fatal(err)
		}
		f := mustWorld(t, got)
		if want := []string{"sky", "ground", "ground2", "data", "back", "actors", "front"}; !slices.Equal(layerIDs(f), want) {
			t.Errorf("layers %v, want %v", layerIDs(f), want)
		}
		if l, _ := f.Layer("ground2"); l.Kind != worldfile.KindTiles || !slices.Equal(l.Tilesets, []string{"t", "u"}) {
			t.Errorf("copy = %+v", l)
		}
		for room, cells := range map[string]int{"a": 0, "b": 2, "c": 1} {
			r, err := f.Room(room)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(r.Layers["ground2"].Tiles, r.Layers["ground"].Tiles) || len(r.Layers["ground2"].Tiles) != cells {
				t.Errorf("room %s: copy %v, original %v", room, r.Layers["ground2"].Tiles, r.Layers["ground"].Tiles)
			}
		}
	})
	t.Run("without content", func(t *testing.T) {
		got, err := DuplicateLayer(doc, "sky", "sky2", false)
		if err != nil {
			t.Fatal(err)
		}
		if l, _ := mustWorld(t, got).Layer("sky2"); l.Image != "sky.png" {
			t.Errorf("copy = %+v", l)
		}
		rooms := func(d []byte) []byte { return d[bytes.Index(d, []byte(`"rooms"`)):] }
		if !bytes.Equal(rooms(got), rooms(doc)) {
			t.Error("the rooms changed")
		}
	})
	t.Run("objects layer", func(t *testing.T) {
		got, err := DuplicateLayer(doc, "back", "back2", true)
		if err != nil {
			t.Fatal(err)
		}
		f := mustWorld(t, got)
		if l, _ := f.Layer("back2"); l.Name != "" {
			t.Errorf("the copy has the name %q", l.Name)
		}
		if strings.Contains(string(got), `"layer": "back2"`) {
			t.Error("objects were copied")
		}
		if e, err := worldfile.DecodeEditor(f.Editor); err != nil || e.LayerGrids["back2"] != e.LayerGrids["back"] {
			t.Errorf("snap grids %v, %v", e.LayerGrids, err)
		}
	})
	t.Run("effect values", func(t *testing.T) {
		doc := []byte(`{
  "format": "weakpixel.world", "version": 0, "defaultRoom": "a", "tileSize": {"x": 8, "y": 8},
  "layers": [{"id": "lights", "kind": "objects", "effect": {"clear": "#ffffff"}}],
  "tilesets": [],
  "rooms": [{"id": "a", "position": {"x": 0, "y": 0}, "size": {"x": 8, "y": 8}, "objects": [], "effects": {"lights": {"clear": "#000000"}}}]
}`)
		for _, content := range []bool{true, false} {
			got, err := DuplicateLayer(doc, "lights", "glow", content)
			if err != nil {
				t.Fatal(err)
			}
			r, err := mustWorld(t, got).Room("a")
			if err != nil {
				t.Fatal(err)
			}
			if _, has := r.Effects["glow"]; has != content {
				t.Errorf("content %v: the copy has effect values: %v", content, has)
			}
		}
	})

	bad := []struct{ name, id, newID, want string }{
		{"unknown", "x", "y", `no layer "x"`},
		{"empty", "sky", "", "a layer needs an id"},
		{"taken", "sky", "ground", `already has a layer "ground"`},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			_, err := DuplicateLayer(doc, c.id, c.newID, true)
			wantErr(t, err, c.want)
		})
	}
}
