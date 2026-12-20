package worldedit

import (
	"bytes"
	"slices"
	"testing"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

func mapLayerIDs(t *testing.T, doc []byte, room string) []string {
	t.Helper()
	r, err := mustWorld(t, doc).Room(room)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, l := range r.MapLayers {
		ids = append(ids, l.ID)
	}
	return ids
}

func TestCreateMapLayer(t *testing.T) {
	doc := []byte(testWorld)
	tiles := worldfile.MapLayer{Kind: worldfile.KindTiles, ID: "floor", Layer: "back", Tileset: "t"}
	got, err := CreateMapLayer(doc, "a", tiles, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ids := mapLayerIDs(t, got, "a"); !slices.Equal(ids, []string{"floor"}) {
		t.Errorf("room a map layers = %v", ids)
	}
	if !bytes.Contains(got, []byte(`"mapLayers": [{"kind": "tiles", "id": "floor", "layer": "back", "tileset": "t"}]`)) {
		t.Errorf("the new layer is not written with its set fields only:\n%s", got)
	}
	for _, unset := range []string{"shaderParams", "cellOrigin", "offset"} {
		if bytes.Count(got, []byte(unset)) != bytes.Count(doc, []byte(unset)) {
			t.Errorf("CreateMapLayer wrote the unset field %s", unset)
		}
	}

	img := worldfile.MapLayer{Kind: worldfile.KindImage, ID: "sky", Layer: "back", Image: "sky.png", RepeatX: true}
	got, err = CreateMapLayer(doc, "b", img, 1)
	if err != nil {
		t.Fatal(err)
	}
	if ids := mapLayerIDs(t, got, "b"); !slices.Equal(ids, []string{"ground", "sky", "data", "trees"}) {
		t.Errorf("room b map layers = %v", ids)
	}

	bad := []struct {
		name  string
		room  string
		l     worldfile.MapLayer
		index int
		want  string
	}{
		{"no id", "a", worldfile.MapLayer{Kind: worldfile.KindTiles, Tileset: "t"}, 0, "a map layer needs an id"},
		{"taken id", "b", worldfile.MapLayer{Kind: worldfile.KindTiles, ID: "ground", Tileset: "t"}, 0, `room "b" already has a map layer "ground"`},
		{"index", "a", tiles, 2, "out of range [0, 0]"},
		{"unknown room", "x", tiles, 0, `no room "x"`},
		{"unknown tileset", "a", worldfile.MapLayer{Kind: worldfile.KindTiles, ID: "f", Tileset: "nope"}, 0, "makes the world invalid"},
		{"unknown band", "a", worldfile.MapLayer{Kind: worldfile.KindImage, ID: "f", Layer: "nope"}, 0, "makes the world invalid"},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			_, err := CreateMapLayer(doc, c.room, c.l, c.index)
			wantErr(t, err, c.want)
		})
	}
}

func TestDeleteRenameMoveMapLayer(t *testing.T) {
	doc := []byte(testWorld)
	cases := []struct {
		name string
		edit func() ([]byte, error)
		want []string
	}{
		{"delete", func() ([]byte, error) { return DeleteMapLayer(doc, "b", "data") }, []string{"ground", "trees"}},
		{"rename", func() ([]byte, error) { return RenameMapLayer(doc, "b", "data", "solid") }, []string{"ground", "solid", "trees"}},
		{"rename to itself", func() ([]byte, error) { return RenameMapLayer(doc, "b", "data", "data") }, []string{"ground", "data", "trees"}},
		{"move to front", func() ([]byte, error) { return MoveMapLayer(doc, "b", "ground", 2) }, []string{"data", "trees", "ground"}},
		{"move to back", func() ([]byte, error) { return MoveMapLayer(doc, "b", "trees", 0) }, []string{"trees", "ground", "data"}},
		{"move in place", func() ([]byte, error) { return MoveMapLayer(doc, "b", "data", 1) }, []string{"ground", "data", "trees"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := c.edit()
			if err != nil {
				t.Fatal(err)
			}
			if ids := mapLayerIDs(t, got, "b"); !slices.Equal(ids, c.want) {
				t.Errorf("map layers = %v, want %v", ids, c.want)
			}
			if roomText(t, got, "c") != roomText(t, doc, "c") {
				t.Error("room c changed")
			}
		})
	}

	bad := []struct {
		name string
		err  func() error
		want string
	}{
		{"delete unknown", func() error { _, err := DeleteMapLayer(doc, "b", "x"); return err }, `room "b" has no map layer "x"`},
		{"rename unknown", func() error { _, err := RenameMapLayer(doc, "b", "x", "y"); return err }, `has no map layer "x"`},
		{"rename to empty", func() error { _, err := RenameMapLayer(doc, "b", "data", ""); return err }, "needs an id"},
		{"rename to taken", func() error { _, err := RenameMapLayer(doc, "b", "data", "trees"); return err }, `already has a map layer "trees"`},
		{"move out of range", func() error { _, err := MoveMapLayer(doc, "b", "data", 3); return err }, "out of range [0, 2]"},
		{"unknown room", func() error { _, err := MoveMapLayer(doc, "x", "data", 0); return err }, `no room "x"`},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) { wantErr(t, c.err(), c.want) })
	}
}

func TestSetMapLayer(t *testing.T) {
	doc := []byte(testWorld)
	r, err := mustWorld(t, doc).Room("b")
	if err != nil {
		t.Fatal(err)
	}
	l := r.MapLayers[0] // ground
	half, hidden := 0.5, false
	l.Name, l.Opacity, l.Visible, l.Sublayer, l.CollisionLayer = "Ground", &half, &hidden, 3, "solid"
	l.Layer = "front"
	l.Width, l.Height, l.Tiles = 0, 0, nil // tile data is not SetMapLayer's
	got, err := SetMapLayer(doc, "b", l)
	if err != nil {
		t.Fatal(err)
	}
	gr, err := mustWorld(t, got).Room("b")
	if err != nil {
		t.Fatal(err)
	}
	g := gr.MapLayers[0]
	if g.Name != "Ground" || g.OpacityOr1() != 0.5 || g.IsVisible() || g.Sublayer != 3 || g.CollisionLayer != "solid" || g.Layer != "front" {
		t.Errorf("ground = %+v", g)
	}
	if g.Width != 2 || len(g.Tiles) != 2 {
		t.Errorf("SetMapLayer changed the tile data: %dx%d %v", g.Width, g.Height, g.Tiles)
	}

	// Setting the same values back changes nothing; clearing removes.
	same, err := SetMapLayer(doc, "b", r.MapLayers[0])
	if err != nil || !bytes.Equal(same, doc) {
		t.Errorf("an unchanged layer changed the text (err %v)", err)
	}
	cleared := g
	cleared.Name, cleared.Opacity, cleared.Visible, cleared.CollisionLayer = "", nil, nil, ""
	back, err := SetMapLayer(got, "b", cleared)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"name": "Ground"`, `"opacity"`, `"visible"`, `"collisionLayer"`} {
		if bytes.Contains(back, []byte(key)) {
			t.Errorf("%s is still written", key)
		}
	}

	bad := []struct {
		name string
		room string
		l    worldfile.MapLayer
		want string
	}{
		{"kind", "b", worldfile.MapLayer{Kind: worldfile.KindImage, ID: "ground"}, "its kind does not change"},
		{"unknown", "b", worldfile.MapLayer{Kind: worldfile.KindTiles, ID: "x"}, `has no map layer "x"`},
		{"invalid", "b", worldfile.MapLayer{Kind: worldfile.KindTiles, ID: "ground", Tileset: "nope"}, "makes the world invalid"},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			_, err := SetMapLayer(doc, c.room, c.l)
			wantErr(t, err, c.want)
		})
	}
}
