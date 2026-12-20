package worldedit

import (
	"bytes"
	"strings"
	"testing"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// testWorld has three rooms; "b" and "c" have content, "a" none. Layers:
// sky (image), ground (tiles of t and u), data (data-only tiles), and the
// objects layers back, actors and front. Objects "rock" (back) and "kid"
// (actors, a child of rock) and "pup" (front, a child of kid), plus an
// unrelated "sign" (actors); room c has "tree" (front) and its own sky.
const testWorld = `{
  "format": "weakpixel.world",
  "version": 0,
  "defaultRoom": "a",
  "tileSize": {"x": 8, "y": 8},
  "layers": [
    {"id": "sky", "kind": "image", "image": "sky.png"},
    {"id": "ground", "kind": "tiles", "tilesets": ["t", "u"]},
    {"id": "data", "kind": "tiles", "tilesets": ["t"], "dataOnly": true},
    {"id": "back", "kind": "objects", "name": "Back"},
    {"id": "actors", "kind": "objects", "ySort": true},
    {"id": "front", "kind": "objects"}
  ],
  "tilesets": [{"id": "t", "source": "t.tsj"}, {"id": "u", "source": "u.tsj"}],
  "editor": {"defaultLayer": "actors", "layerGrids": {"actors": {"cellSize": {"x": 4, "y": 4}}, "back": {"cellSize": {"x": 2, "y": 2}}}},
  "rooms": [
    {"id": "a", "position": {"x": 0, "y": 0}, "size": {"x": 64, "y": 32}, "objects": []},
    {"id": "b", "position": {"x": 64, "y": 0}, "size": {"x": 64, "y": 32},
      "layers": {
        "ground": {"width": 2, "height": 1, "tiles": [0, {"set": "u", "id": 1}]},
        "data": {"width": 1, "height": 1, "tiles": [0]}
      },
      "objects": [
        {"id": "rock", "layer": "back", "components": {"Transform": {"Pos": {"X": 4, "Y": 4}}}},
        {"id": "kid", "layer": "actors", "components": {"Transform": {}, "Parent": {"Entity": "rock"}}},
        {"id": "pup", "layer": "front", "components": {"Transform": {}, "Parent": {"Entity": "kid"}}},
        {"id": "sign", "layer": "actors", "components": {"Transform": {}}}
      ]},
    {"id": "c", "position": {"x": 128, "y": 0}, "size": {"x": 64, "y": 32},
      "layers": {"ground": {"width": 1, "height": 1, "tiles": [0]}, "sky": {"image": "c.png"}},
      "objects": [{"id": "tree", "layer": "front", "components": {"Transform": {}}}]}
  ]
}`

// mustWorld fails the test unless doc is a valid world, and returns it
// decoded.
func mustWorld(t *testing.T, doc []byte) *worldfile.File {
	t.Helper()
	if err := worldfile.Validate(doc); err != nil {
		t.Fatalf("the result is not a valid world: %v\n%s", err, doc)
	}
	f, err := worldfile.Decode(doc)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func layerIDs(f *worldfile.File) []string {
	var ids []string
	for _, l := range f.Layers {
		ids = append(ids, l.ID)
	}
	return ids
}

func wantErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error %v, want one containing %q", err, want)
	}
}

// roomText is the text of room i, to check that an edit left it alone.
func roomText(t *testing.T, doc []byte, id string) string {
	t.Helper()
	i := bytes.Index(doc, []byte(`{"id": "`+id+`"`))
	if i < 0 {
		t.Fatalf("no room %s", id)
	}
	return string(doc[i:])
}
