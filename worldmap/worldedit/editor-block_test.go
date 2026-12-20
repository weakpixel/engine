package worldedit

import (
	"bytes"
	"testing"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

func editorOf(t *testing.T, doc []byte) worldfile.Editor {
	t.Helper()
	e, err := worldfile.DecodeEditor(mustWorld(t, doc).Editor)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestSetWorldGrid(t *testing.T) {
	doc := []byte(testWorld)
	g := &worldfile.Grid{CellSize: worldfile.Vec{X: 32, Y: 16}, Origin: worldfile.Vec{X: 1}}
	got, err := SetWorldGrid(doc, g)
	if err != nil {
		t.Fatal(err)
	}
	if e := editorOf(t, got); e.WorldGrid == nil || *e.WorldGrid != *g || e.DefaultLayer != "actors" {
		t.Errorf("editor = %+v", e)
	}
	back, err := SetWorldGrid(got, nil)
	if err != nil || !bytes.Equal(back, doc) {
		t.Errorf("removing the grid did not give the old text back (err %v):\n%s", err, back)
	}
	_, err = SetWorldGrid(doc, &worldfile.Grid{})
	wantErr(t, err, "cell size must be positive, got 0x0")

	// A world without a block gets one; removing its last member drops it.
	plain, err := SetDefaultLayer(doc, "")
	if err == nil {
		plain, err = SetLayerGrid(plain, "actors", nil)
	}
	if err == nil {
		plain, err = SetLayerGrid(plain, "back", nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(plain, []byte(`"editor"`)) {
		t.Fatalf("an empty editor block is still written:\n%s", plain)
	}
	added, err := SetWorldGrid(plain, g)
	if err != nil {
		t.Fatal(err)
	}
	if e := editorOf(t, added); e.WorldGrid == nil || *e.WorldGrid != *g {
		t.Errorf("editor = %+v", e)
	}
}

func TestSetLayerGrid(t *testing.T) {
	doc := []byte(testWorld)
	g := &worldfile.Grid{CellSize: worldfile.Vec{X: 8, Y: 8}}
	got, err := SetLayerGrid(doc, "front", g)
	if err != nil {
		t.Fatal(err)
	}
	e := editorOf(t, got)
	if len(e.LayerGrids) != 3 || e.LayerGrids["front"] != *g || e.LayerGrids["actors"].CellSize.X != 4 {
		t.Errorf("layer grids = %+v", e.LayerGrids)
	}
	got, err = SetLayerGrid(doc, "back", nil)
	if err != nil {
		t.Fatal(err)
	}
	if e := editorOf(t, got); len(e.LayerGrids) != 1 {
		t.Errorf("layer grids = %+v", e.LayerGrids)
	}
	if same, err := SetLayerGrid(doc, "front", nil); err != nil || !bytes.Equal(same, doc) {
		t.Errorf("removing a missing grid changed the text (err %v)", err)
	}
	_, err = SetLayerGrid(doc, "nope", g)
	wantErr(t, err, `no layer "nope"`)
	_, err = SetLayerGrid(doc, "front", &worldfile.Grid{CellSize: worldfile.Vec{X: -1, Y: 1}})
	wantErr(t, err, `grid of layer "front" must have a positive cell size`)
}

func TestSetDefaultLayer(t *testing.T) {
	doc := []byte(testWorld)
	got, err := SetDefaultLayer(doc, "front")
	if err != nil || editorOf(t, got).DefaultLayer != "front" {
		t.Fatalf("default layer not set (err %v)", err)
	}
	got, err = SetDefaultLayer(doc, "")
	if err != nil || bytes.Contains(got, []byte("defaultLayer")) {
		t.Fatalf("default layer not removed (err %v)", err)
	}
	_, err = SetDefaultLayer(doc, "nope")
	wantErr(t, err, `no layer "nope"`)
}
