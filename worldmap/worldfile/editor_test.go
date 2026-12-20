package worldfile

import (
	"strings"
	"testing"
)

func TestDecodeEditor(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want func(Editor) bool
		err  string
	}{
		{"absent", "", func(e Editor) bool { return e.WorldGrid == nil && e.DefaultLayer == "" && e.LayerGrids == nil }, ""},
		{"full", `{"worldGrid": {"cellSize": {"x": 16, "y": 8}, "origin": {"x": 1, "y": 2}}, "defaultLayer": "actors",
			"layerGrids": {"actors": {"cellSize": {"x": 4, "y": 4}}}}`, func(e Editor) bool {
			return e.WorldGrid != nil && *e.WorldGrid == (Grid{CellSize: Vec{16, 8}, Origin: Vec{1, 2}}) &&
				e.DefaultLayer == "actors" && e.LayerGrids["actors"].CellSize == (Vec{4, 4}) && e.LayerGrids["actors"].Valid()
		}, ""},
		{"unknown members are kept out", `{"snap": true}`, func(e Editor) bool { return e.WorldGrid == nil }, ""},
		{"not an object", `[]`, nil, "editor: "},
		{"bad grid", `{"worldGrid": 3}`, nil, "editor: "},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, err := DecodeEditor([]byte(c.raw))
			if c.err != "" {
				if err == nil || !strings.HasPrefix(err.Error(), c.err) {
					t.Fatalf("err %v, want one starting %q", err, c.err)
				}
				return
			}
			if err != nil || !c.want(e) {
				t.Fatalf("DecodeEditor = %+v, %v", e, err)
			}
		})
	}
	if (Grid{CellSize: Vec{0, 4}}).Valid() || !(Grid{CellSize: Vec{1, 1}}).Valid() {
		t.Error("Valid")
	}
}

func TestNew(t *testing.T) {
	doc := New("Forest", Point{X: 16, Y: 8})
	if err := Validate(doc); err != nil {
		t.Fatalf("New is not valid: %v\n%s", err, doc)
	}
	f, err := Decode(doc)
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "Forest" || f.DefaultRoom != "start" || len(f.Layers) != 1 || f.Layers[0].ID != "main" ||
		len(f.Rooms) != 1 || f.Rooms[0].Size != (Vec{X: 320, Y: 96}) {
		t.Errorf("New = %+v", f)
	}
	if !strings.Contains(string(doc), "\n  \"format\": \"weakpixel.world\",\n") {
		t.Errorf("New is not indented with two spaces:\n%s", doc)
	}
	if strings.Contains(string(New("", Point{X: 16, Y: 16})), `"name"`) {
		t.Error("an empty name is written")
	}
}
