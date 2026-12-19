package worldedit

import (
	"bytes"
	"strings"
	"testing"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// testWorld has three rooms; "b" and "c" use layers, "a" none. Objects
// "rock" (back) and "kid" (actors, a child of rock) and "tree" (front),
// plus an unrelated "sign" (actors).
const testWorld = `{
  "format": "weakpixel.world",
  "version": 0,
  "defaultRoom": "a",
  "tileSize": {"x": 8, "y": 8},
  "layers": [
    {"id": "back", "name": "Back"},
    {"id": "actors", "ySort": true},
    {"id": "front"}
  ],
  "tilesets": [{"id": "t", "source": "t.tsj"}],
  "editor": {"defaultLayer": "actors", "layerGrids": {"actors": {"cellSize": {"x": 4, "y": 4}}, "back": {"cellSize": {"x": 2, "y": 2}}}},
  "rooms": [
    {"id": "a", "position": {"x": 0, "y": 0}, "size": {"x": 64, "y": 32}, "mapLayers": [], "objects": []},
    {"id": "b", "position": {"x": 64, "y": 0}, "size": {"x": 64, "y": 32},
      "mapLayers": [
        {"kind": "tiles", "id": "ground", "layer": "back", "tileset": "t", "width": 2, "height": 1, "tiles": [0, 1]},
        {"kind": "tiles", "id": "data", "tileset": "t", "width": 1, "height": 1, "tiles": [0]},
        {"kind": "tiles", "id": "trees", "layer": "front", "tileset": "t", "width": 1, "height": 1, "tiles": [1]}
      ],
      "objects": [
        {"id": "rock", "layer": "back", "components": {"Transform": {"Pos": {"X": 4, "Y": 4}}}},
        {"id": "kid", "layer": "actors", "components": {"Transform": {}, "Parent": {"Entity": "rock"}}},
        {"id": "pup", "layer": "front", "components": {"Transform": {}, "Parent": {"Entity": "kid"}}},
        {"id": "sign", "layer": "actors", "components": {"Transform": {}}}
      ]},
    {"id": "c", "position": {"x": 128, "y": 0}, "size": {"x": 64, "y": 32},
      "mapLayers": [{"kind": "tiles", "id": "ground", "layer": "back", "tileset": "t", "width": 1, "height": 1, "tiles": [0]}],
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
