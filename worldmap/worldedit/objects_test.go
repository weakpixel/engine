package worldedit

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

func objectRecord(t *testing.T, doc []byte, room, id string) string {
	t.Helper()
	r, err := mustWorld(t, doc).Room(room)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range r.Objects {
		if o.ID == id {
			return string(o.Record)
		}
	}
	t.Fatalf("no object %s", id)
	return ""
}

func TestSetObjectComponent(t *testing.T) {
	doc := []byte(testWorld)
	got, err := SetObjectComponent(doc, "b", ObjectEdit{ID: "sign", Component: "Transform", JSON: []byte(`{"Pos":{"X":3}}`)})
	if err != nil {
		t.Fatal(err)
	}
	if rec := objectRecord(t, got, "b", "sign"); !strings.Contains(rec, `"Pos":{"X":3}`) {
		t.Errorf("sign %s", rec)
	}

	// An override {} removes the entry.
	got, err = SetObjectComponent(got, "b", ObjectEdit{ID: "sign", Component: "Transform", JSON: []byte(`{}`), Override: true})
	if err != nil {
		t.Fatal(err)
	}
	if rec := objectRecord(t, got, "b", "sign"); strings.Contains(rec, "Transform") {
		t.Errorf("sign %s", rec)
	}

	// A component added to a record without "components", and a part.
	bare := strings.Replace(testWorld, `{"id": "tree", "layer": "front", "components": {"Transform": {}}}`, `{"id": "tree", "layer": "front"}`, 1)
	got, err = SetObjectComponent([]byte(bare), "c", ObjectEdit{ID: "tree", Component: "Hidden", JSON: []byte(`true`)})
	if err != nil {
		t.Fatal(err)
	}
	if rec := objectRecord(t, got, "c", "tree"); !strings.Contains(rec, `"components":{"Hidden":true}`) {
		t.Errorf("tree %s", rec)
	}
	got, err = SetObjectComponent(got, "c", ObjectEdit{ID: "tree", Part: "leaf", Component: "Transform", JSON: []byte(`{"Pos":{"X":1}}`), Override: true})
	if err != nil {
		t.Fatal(err)
	}
	if rec := objectRecord(t, got, "c", "tree"); !strings.Contains(rec, `"children":{"leaf":{"Transform":{"Pos":{"X":1}}}}`) {
		t.Errorf("tree %s", rec)
	}

	_, err = SetObjectComponent(doc, "b", ObjectEdit{ID: "nope", Component: "Transform", JSON: []byte(`{}`)})
	wantErr(t, err, "no object")
	_, err = SetObjectComponent(doc, "nope", ObjectEdit{ID: "sign", Component: "Transform", JSON: []byte(`{}`)})
	wantErr(t, err, "no room")
	_, err = SetObjectComponent(doc, "b", ObjectEdit{ID: "sign", Component: "Transform", JSON: []byte(`{`)})
	wantErr(t, err, "not JSON")
}

func TestAddObject(t *testing.T) {
	doc := []byte(testWorld)
	got, err := AddObject(doc, "a", []byte(`{"id": "new", "layer": "back", "components": {"Transform": {}}}`))
	if err != nil {
		t.Fatal(err)
	}
	r, _ := mustWorld(t, got).Room("a")
	if len(r.Objects) != 1 || r.Objects[0].ID != "new" || r.Objects[0].Layer != "back" {
		t.Errorf("objects %+v", r.Objects)
	}
	_, err = AddObject(doc, "b", []byte(`{"id": "sign", "components": {}}`))
	wantErr(t, err, "duplicate")
	_, err = AddObject(doc, "a", []byte(`[1]`))
	wantErr(t, err, "JSON object")
	_, err = AddObject(doc, "a", []byte(`{"id": "x", "layer": "nope"}`))
	wantErr(t, err, "unknown layer")
	_, err = AddObject(doc, "nope", []byte(`{"id": "x"}`))
	wantErr(t, err, "no room")
}

func TestSetObjectLayer(t *testing.T) {
	doc := []byte(testWorld)
	got, err := SetObjectLayer(doc, "b", "sign", "front")
	if err != nil {
		t.Fatal(err)
	}
	r, _ := mustWorld(t, got).Room("b")
	if r.Objects[3].Layer != "front" {
		t.Errorf("sign on %q", r.Objects[3].Layer)
	}
	got, err = SetObjectLayer(got, "b", "sign", "")
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := mustWorld(t, got).Room("b"); r.Objects[3].Layer != "" {
		t.Errorf("sign on %q", r.Objects[3].Layer)
	}
	_, err = SetObjectLayer(doc, "b", "sign", "nope")
	wantErr(t, err, "no layer")
	_, err = SetObjectLayer(doc, "b", "sign", "ground")
	wantErr(t, err, `layer "ground" is a tiles layer, not a objects layer`)
	_, err = SetObjectLayer(doc, "b", "nope", "back")
	wantErr(t, err, "no object")
}

func TestSetTiles(t *testing.T) {
	doc := []byte(testWorld)
	got, err := SetTiles(doc, "b", "ground", []TileCell{{Index: 0, Tile: worldfile.Tile{Set: "u", ID: 1}}, {Index: 1, Tile: worldfile.Tile{Empty: true}}})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := mustWorld(t, got).Room("b")
	l := r.Layers["ground"]
	if len(l.Tiles) != 2 || l.Tiles[0] != (worldfile.Tile{Set: "u", ID: 1}) || !l.Tiles[1].Empty {
		t.Errorf("tiles %+v", l.Tiles)
	}
	// The first tileset is written without a set.
	got, err = SetTiles(doc, "b", "ground", []TileCell{{Index: 1, Tile: worldfile.Tile{Set: "t", ID: 2}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `"tiles": [0, 2]`) {
		t.Errorf("cell written as\n%s", got)
	}
	_, err = SetTiles(doc, "b", "data", []TileCell{{Index: 0, Tile: worldfile.Tile{Set: "u", ID: 1}}})
	wantErr(t, err, `tileset "u" is not one of layer "data"'s tilesets`)
	_, err = SetTiles(doc, "b", "back", nil)
	wantErr(t, err, "not a tiles layer")
	if roomText(t, got, "c") != roomText(t, doc, "c") {
		t.Error("room c changed")
	}
	_, err = SetTiles(doc, "b", "ground", []TileCell{{Index: 2}})
	wantErr(t, err, "outside")
	_, err = SetTiles(doc, "b", "ground", []TileCell{{Index: -1}})
	wantErr(t, err, "outside")
	_, err = SetTiles(doc, "b", "nope", nil)
	wantErr(t, err, "no layer")
	_, err = SetTiles(doc, "nope", "ground", nil)
	wantErr(t, err, "no room")
}

func TestResizeTileLayer(t *testing.T) {
	doc := []byte(testWorld)
	tiles := []worldfile.Tile{{ID: 0}, {ID: 1}, {Empty: true}, {ID: 3}}
	got, err := ResizeTileLayer(doc, "b", "ground", worldfile.Point{X: -1, Y: -1}, 2, 2, tiles)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := mustWorld(t, got).Room("b")
	l := r.Layers["ground"]
	if l.CellOrigin != (worldfile.Point{X: -1, Y: -1}) || l.Width != 2 || l.Height != 2 || len(l.Tiles) != 4 || !l.Tiles[2].Empty || l.Tiles[3].ID != 3 {
		t.Errorf("layer %+v", l)
	}
	// A room without cells in the layer gets them.
	got, err = ResizeTileLayer(doc, "a", "ground", worldfile.Point{X: 1}, 1, 1, []worldfile.Tile{{Set: "u", ID: 2}})
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := mustWorld(t, got).Room("a"); r.Layers["ground"].Tiles[0] != (worldfile.Tile{Set: "u", ID: 2}) {
		t.Errorf("room a %+v", r.Layers)
	}
	_, err = ResizeTileLayer(doc, "b", "ground", worldfile.Point{}, 2, 2, tiles[:3])
	wantErr(t, err, "tiles for a")
	_, err = ResizeTileLayer(doc, "b", "nope", worldfile.Point{}, 1, 1, tiles[:1])
	wantErr(t, err, "no layer")
	_, err = ResizeTileLayer(doc, "b", "sky", worldfile.Point{}, 1, 1, tiles[:1])
	wantErr(t, err, "not a tiles layer")
}

func TestSetObjectField(t *testing.T) {
	doc := []byte(testWorld)
	got, err := SetObjectField(doc, "b", "sign", []string{"Sprite", "Image"}, "signs/new.png")
	if err != nil {
		t.Fatal(err)
	}
	if rec := objectRecord(t, got, "b", "sign"); !strings.Contains(rec, `"Sprite":{"Image":"signs/new.png"}`) {
		t.Errorf("sign %s", rec)
	}
	got, err = SetObjectField(got, "b", "sign", []string{"Sprite", "Image"}, "x.png")
	if err != nil {
		t.Fatal(err)
	}
	if rec := objectRecord(t, got, "b", "sign"); !strings.Contains(rec, `"Image":"x.png"`) || strings.Contains(rec, "signs/new") {
		t.Errorf("sign %s", rec)
	}
	_, err = SetObjectField(doc, "b", "sign", nil, "x")
	wantErr(t, err, "component first")
	_, err = SetObjectField(doc, "b", "nope", []string{"A"}, "x")
	wantErr(t, err, "no object")
}
