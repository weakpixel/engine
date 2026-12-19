package worldedit

import (
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

func TestCreateLayer(t *testing.T) {
	for _, tc := range []struct {
		index int
		want  []string
	}{
		{0, []string{"new", "back", "actors", "front"}},
		{2, []string{"back", "actors", "new", "front"}},
		{3, []string{"back", "actors", "front", "new"}},
	} {
		got, err := CreateLayer([]byte(testWorld), worldfile.Layer{ID: "new", Name: "New", YSort: true}, tc.index)
		if err != nil {
			t.Fatal(err)
		}
		f := mustWorld(t, got)
		if ids := layerIDs(f); !slices.Equal(ids, tc.want) {
			t.Errorf("index %d: layers %v, want %v", tc.index, ids, tc.want)
		}
		if l := f.Layers[tc.index]; l.Name != "New" || !l.YSort {
			t.Errorf("index %d: layer %+v", tc.index, l)
		}
		if i := strings.Index(testWorld, `"tilesets"`); !strings.HasSuffix(string(got), testWorld[i:]) {
			t.Errorf("index %d: the text after the layers changed", tc.index)
		}
	}

	t.Run("errors", func(t *testing.T) {
		doc := []byte(testWorld)
		_, err := CreateLayer(doc, worldfile.Layer{ID: ""}, 0)
		wantErr(t, err, "needs an id")
		_, err = CreateLayer(doc, worldfile.Layer{ID: "back"}, 0)
		wantErr(t, err, "already has a layer")
		_, err = CreateLayer(doc, worldfile.Layer{ID: "x"}, 4)
		wantErr(t, err, "out of range")
		_, err = CreateLayer(doc, worldfile.Layer{ID: "x"}, -1)
		wantErr(t, err, "out of range")
		_, err = CreateLayer(doc, worldfile.Layer{ID: "x", Effect: &worldfile.Effect{Blend: "bogus"}}, 0)
		wantErr(t, err, "unknown blend")
		_, err = CreateLayer([]byte(`{"format":"nope"}`), worldfile.Layer{ID: "x"}, 0)
		wantErr(t, err, "not valid")
	})

	t.Run("max", func(t *testing.T) {
		doc := []byte(testWorld)
		var err error
		for i := 3; i < worldfile.MaxLayers; i++ {
			if doc, err = CreateLayer(doc, worldfile.Layer{ID: "l" + string(rune('A'+i/26)) + string(rune('a'+i%26))}, 0); err != nil {
				t.Fatal(err)
			}
		}
		_, err = CreateLayer(doc, worldfile.Layer{ID: "one-too-many"}, 0)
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
		{"back", 2, []string{"actors", "front", "back"}},
		{"front", 0, []string{"front", "back", "actors"}},
		{"actors", 0, []string{"actors", "back", "front"}},
		{"actors", 1, []string{"back", "actors", "front"}},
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
	_, err = MoveLayer(doc, "back", 3)
	wantErr(t, err, "out of range")
}

func TestSetLayer(t *testing.T) {
	doc := []byte(testWorld)
	fx := &worldfile.Effect{Blend: "additive", Clear: "#000000"}
	got, err := SetLayer(doc, worldfile.Layer{ID: "front", Name: "Front", YSort: true, Effect: fx})
	if err != nil {
		t.Fatal(err)
	}
	l := mustWorld(t, got).Layers[2]
	if l.Name != "Front" || !l.YSort || l.Effect == nil || l.Effect.Blend != "additive" {
		t.Fatalf("layer %+v", l)
	}

	// Empty, false and nil remove the fields.
	got, err = SetLayer(got, worldfile.Layer{ID: "front"})
	if err != nil {
		t.Fatal(err)
	}
	if l := mustWorld(t, got).Layers[2]; l.Name != "" || l.YSort || l.Effect != nil {
		t.Fatalf("layer %+v", l)
	}
	if string(got) != testWorld {
		t.Errorf("setting the fields and clearing them again changed the text:\n%s", got)
	}

	// Only the layer's own text changes.
	got, err = SetLayer(doc, worldfile.Layer{ID: "back", Name: "Back", YSort: true})
	if err != nil {
		t.Fatal(err)
	}
	if roomText(t, got, "b") != roomText(t, doc, "b") {
		t.Error("the rooms changed")
	}

	_, err = SetLayer(doc, worldfile.Layer{ID: "nope"})
	wantErr(t, err, "no layer")
	_, err = SetLayer(doc, worldfile.Layer{ID: "back", Effect: &worldfile.Effect{Clear: "red"}})
	wantErr(t, err, "invalid")
}
