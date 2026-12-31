package worldedit

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/engine/formats/worldfile"
)

func TestCreateLayer(t *testing.T) {
	objects := worldfile.Layer{ID: "new", Kind: worldfile.KindObjects, Name: "New", YSort: true}
	for _, tc := range []struct {
		index int
		want  []string
	}{
		{0, []string{"new", "sky", "ground", "data", "back", "actors", "front"}},
		{2, []string{"sky", "ground", "new", "data", "back", "actors", "front"}},
		{6, []string{"sky", "ground", "data", "back", "actors", "front", "new"}},
	} {
		got, err := CreateLayer([]byte(testWorld), objects, tc.index)
		if err != nil {
			t.Fatal(err)
		}
		f := mustWorld(t, got)
		if ids := layerIDs(f); !slices.Equal(ids, tc.want) {
			t.Errorf("index %d: layers %v, want %v", tc.index, ids, tc.want)
		}
		if l := f.Layers[tc.index]; l.Name != "New" || !l.YSort || l.Kind != worldfile.KindObjects {
			t.Errorf("index %d: layer %+v", tc.index, l)
		}
		if i := strings.Index(testWorld, `"tilesets": [{`); !strings.HasSuffix(string(got), testWorld[i:]) {
			t.Errorf("index %d: the text after the layers changed", tc.index)
		}
	}

	// Each kind with only the fields that are set.
	op := 0.5
	for _, l := range []worldfile.Layer{
		{ID: "walls", Kind: worldfile.KindTiles, Tilesets: []string{"t", "u"}, CollisionCategory: "wall"},
		{ID: "hills", Kind: worldfile.KindImage, Image: "hills.png", RepeatX: true, Opacity: &op},
	} {
		got, err := CreateLayer([]byte(testWorld), l, 0)
		if err != nil {
			t.Fatal(err)
		}
		if back := mustWorld(t, got).Layers[0]; !reflect.DeepEqual(back, l) {
			t.Errorf("%s read back as %+v", l.ID, back)
		}
		for _, absent := range []string{"offset", "shaderParams", "ySort"} {
			if strings.Count(string(got), absent) != strings.Count(testWorld, absent) {
				t.Errorf("%s writes %s:\n%s", l.ID, absent, got)
			}
		}
	}

	t.Run("errors", func(t *testing.T) {
		doc := []byte(testWorld)
		obj := func(id string) worldfile.Layer { return worldfile.Layer{ID: id, Kind: worldfile.KindObjects} }
		_, err := CreateLayer(doc, obj(""), 0)
		wantErr(t, err, "needs an id")
		_, err = CreateLayer(doc, worldfile.Layer{ID: "x"}, 0)
		wantErr(t, err, `layer "x" needs a kind`)
		_, err = CreateLayer(doc, obj("back"), 0)
		wantErr(t, err, "already has a layer")
		_, err = CreateLayer(doc, obj("x"), 7)
		wantErr(t, err, "out of range")
		_, err = CreateLayer(doc, obj("x"), -1)
		wantErr(t, err, "out of range")
		l := obj("x")
		l.Effect = &worldfile.Effect{Blend: "bogus"}
		_, err = CreateLayer(doc, l, 0)
		wantErr(t, err, "unknown blend")
		_, err = CreateLayer(doc, worldfile.Layer{ID: "x", Kind: worldfile.KindTiles}, 0)
		wantErr(t, err, "a tile layer uses at least one tileset")
		_, err = CreateLayer(doc, worldfile.Layer{ID: "x", Kind: worldfile.KindImage, YSort: true}, 0)
		wantErr(t, err, "only objects layers have it")
		_, err = CreateLayer([]byte(`{"format":"nope"}`), obj("x"), 0)
		wantErr(t, err, "not valid")
	})

	t.Run("max", func(t *testing.T) {
		doc := []byte(testWorld)
		var err error
		for i := 6; i < worldfile.MaxLayers; i++ {
			l := worldfile.Layer{ID: "l" + string(rune('A'+i/26)) + string(rune('a'+i%26)), Kind: worldfile.KindObjects}
			if doc, err = CreateLayer(doc, l, 0); err != nil {
				t.Fatal(err)
			}
		}
		_, err = CreateLayer(doc, worldfile.Layer{ID: "one-too-many", Kind: worldfile.KindObjects}, 0)
		wantErr(t, err, "at most")
	})
}

func TestMoveLayer(t *testing.T) {
	doc := []byte(testWorld)
	for _, tc := range []struct {
		id    string
		index int
		want  []string
	}{
		{"back", 5, []string{"sky", "ground", "data", "actors", "front", "back"}},
		{"front", 0, []string{"front", "sky", "ground", "data", "back", "actors"}},
		{"actors", 3, []string{"sky", "ground", "data", "actors", "back", "front"}},
	} {
		got, err := MoveLayer(doc, tc.id, tc.index)
		if err != nil {
			t.Fatal(err)
		}
		f := mustWorld(t, got)
		if ids := layerIDs(f); !slices.Equal(ids, tc.want) {
			t.Errorf("move %s to %d: %v, want %v", tc.id, tc.index, ids, tc.want)
		}
		// The moved layer keeps its own text and the rooms are untouched.
		if l := f.Layers[tc.index]; l.ID == "actors" && !l.YSort {
			t.Errorf("actors lost its ySort")
		}
		if roomText(t, got, "b") != roomText(t, doc, "b") {
			t.Errorf("move %s to %d changed the rooms", tc.id, tc.index)
		}
	}
	_, err := MoveLayer(doc, "nope", 0)
	wantErr(t, err, "no layer")
	_, err = MoveLayer(doc, "back", 6)
	wantErr(t, err, "out of range")
}

func TestSetLayer(t *testing.T) {
	doc := []byte(testWorld)
	fx := &worldfile.Effect{Blend: "additive", Clear: "#000000"}
	front := worldfile.Layer{ID: "front", Kind: worldfile.KindObjects}
	set := front
	set.Name, set.YSort, set.Screen, set.Effect = "Front", true, true, fx
	got, err := SetLayer(doc, set)
	if err != nil {
		t.Fatal(err)
	}
	l := mustWorld(t, got).Layers[5]
	if l.Name != "Front" || !l.YSort || !l.Screen || l.Effect == nil || l.Effect.Blend != "additive" {
		t.Fatalf("layer %+v", l)
	}

	// Empty, false and nil remove the fields.
	got, err = SetLayer(got, front)
	if err != nil {
		t.Fatal(err)
	}
	if l := mustWorld(t, got).Layers[5]; l.Name != "" || l.YSort || l.Screen || l.Effect != nil {
		t.Fatalf("layer %+v", l)
	}
	if string(got) != testWorld {
		t.Errorf("setting the fields and clearing them again changed the text:\n%s", got)
	}

	// Draw options of an image layer; only the layer's own text changes.
	op := 0.5
	got, err = SetLayer(doc, worldfile.Layer{ID: "sky", Kind: worldfile.KindImage, Image: "sky2.png", Opacity: &op, RepeatY: true, Scroll: worldfile.Vec{X: 12}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `{"id": "sky", "kind": "image", "image": "sky2.png", "opacity": 0.5, "repeatY": true, "scroll": {"x": 12, "y": 0}}`) {
		t.Errorf("sky written as\n%s", got[:300])
	}
	if roomText(t, got, "b") != roomText(t, doc, "b") {
		t.Error("the rooms changed")
	}

	// "chunked" is written when off, and taking it back restores the text.
	tiles := mustWorld(t, doc).Layers[slices.IndexFunc(mustWorld(t, doc).Layers, func(l worldfile.Layer) bool { return l.Kind == worldfile.KindTiles })]
	plain := tiles
	tiles.Chunked = new(false)
	got, err = SetLayer(doc, tiles)
	if err != nil {
		t.Fatal(err)
	}
	if i, _ := mustWorld(t, got).LayerIndex(tiles.ID); mustWorld(t, got).Layers[i].IsChunked() {
		t.Error("chunked false was not written")
	}
	if got, err = SetLayer(got, plain); err != nil || string(got) != testWorld {
		t.Errorf("taking chunked back changed the text (%v):\n%s", err, got)
	}

	_, err = SetLayer(doc, worldfile.Layer{ID: "nope", Kind: worldfile.KindObjects})
	wantErr(t, err, "no layer")
	_, err = SetLayer(doc, worldfile.Layer{ID: "back", Kind: worldfile.KindTiles, Tilesets: []string{"t"}})
	wantErr(t, err, `layer "back" is a objects layer; its kind does not change`)
	_, err = SetLayer(doc, worldfile.Layer{ID: "back", Kind: worldfile.KindObjects, Effect: &worldfile.Effect{Clear: "red"}})
	wantErr(t, err, "invalid")
}

// A tile layer's tilesets: add and reorder keep every cell's tile; removing
// one that cells use is refused.
func TestSetLayerTilesets(t *testing.T) {
	doc := []byte(testWorld)
	ground := func(ts ...string) worldfile.Layer {
		return worldfile.Layer{ID: "ground", Kind: worldfile.KindTiles, Tilesets: ts}
	}
	tileOf := func(t *testing.T, doc []byte, room string, i int) (string, int) {
		t.Helper()
		f := mustWorld(t, doc)
		r, err := f.Room(room)
		if err != nil {
			t.Fatal(err)
		}
		l, _ := f.Layer("ground")
		c := r.Layers["ground"].Tiles[i]
		return l.TilesetOf(c), c.ID
	}

	// Reorder: u first. b's cells keep their tiles.
	got, err := SetLayer(doc, ground("u", "t"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		room string
		i    int
		set  string
	}{{"b", 0, "t"}, {"b", 1, "u"}, {"c", 0, "t"}} {
		if set, _ := tileOf(t, got, c.room, c.i); set != c.set {
			t.Errorf("%s[%d] is a tile of %q, want %q", c.room, c.i, set, c.set)
		}
	}
	if !strings.Contains(string(got), `"tiles": [{"set": "t", "id": 0}, 1]`) {
		t.Errorf("b's cells not rewritten:\n%s", got)
	}

	// Removing u, which b's cells use, is refused; removing it from data is
	// not needed (it never had it), adding is fine.
	_, err = SetLayer(doc, ground("t"))
	wantErr(t, err, `layer "ground" still has cells of a removed tileset: [b uses u]`)
	_, err = SetLayer(doc, worldfile.Layer{ID: "data", Kind: worldfile.KindTiles, Tilesets: []string{"t", "u"}, DataOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	_, err = SetLayer(doc, ground("t", "nope"))
	wantErr(t, err, `unknown tileset "nope"`)
}
