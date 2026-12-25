package worldedit

import (
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// TestDeleteLayerRoomEffect: the rooms' values of the layer's effect go with
// it.
func TestDeleteLayerRoomEffect(t *testing.T) {
	got, removed, err := DeleteLayer([]byte(effectsWorld(t)), "front")
	if err != nil {
		t.Fatal(err)
	}
	mustWorld(t, got)
	if strings.Contains(string(got), `"effects"`) {
		t.Errorf("values of the deleted layer are left:\n%s", got)
	}
	if len(removed.Rooms) != 3 || !removed.Rooms[0].Effect || removed.Rooms[0].Room != "a" || removed.Rooms[1].Effect {
		t.Errorf("removed %+v, want a's effect values", removed)
	}
}

func TestDeleteLayer(t *testing.T) {
	doc := []byte(testWorld)

	// back: rock and its two-level descendants kid (actors) and pup
	// (front); sign stays.
	got, removed, err := DeleteLayer(doc, "back")
	if err != nil {
		t.Fatal(err)
	}
	f := mustWorld(t, got)
	if ids := layerIDs(f); !slices.Equal(ids, []string{"sky", "ground", "data", "actors", "front"}) {
		t.Errorf("layers %v", ids)
	}
	r, _ := f.Room("b")
	var objs []string
	for _, o := range r.Objects {
		objs = append(objs, o.ID)
	}
	if !slices.Equal(objs, []string{"sign"}) {
		t.Errorf("objects %v, want only sign", objs)
	}
	if len(removed.Rooms) != 1 || removed.Rooms[0].Room != "b" || removed.Rooms[0].Content ||
		!slices.Equal(removed.Rooms[0].Objects, []string{"rock", "kid", "pup"}) {
		t.Errorf("removed %+v", removed)
	}
	if strings.Contains(string(got), `"back": {"cellSize"`) {
		t.Errorf("the layer's grid is left:\n%s", got)
	}
	if !strings.Contains(string(got), `"defaultLayer": "actors"`) {
		t.Error("the default layer of another layer was removed")
	}

	// A tile layer: the cells of rooms b and c go.
	got, removed, err = DeleteLayer(doc, "ground")
	if err != nil {
		t.Fatal(err)
	}
	f = mustWorld(t, got)
	for _, id := range []string{"b", "c"} {
		r, _ := f.Room(id)
		if _, has := r.Layers["ground"]; has {
			t.Errorf("room %s keeps its ground cells", id)
		}
	}
	if len(removed.Rooms) != 2 || !removed.Rooms[0].Content || !removed.Rooms[1].Content || removed.Rooms[1].Room != "c" {
		t.Errorf("removed %+v", removed)
	}
	if r, _ := f.Room("c"); r.Layers["sky"].Image != "c.png" {
		t.Error("room c lost its sky")
	}

	// The default layer goes with its layer.
	got, _, err = DeleteLayer(doc, "actors")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(got), "defaultLayer") {
		t.Errorf("defaultLayer is left:\n%s", got)
	}
	// Room a is not touched.
	if roomText(t, got, "a")[:80] != roomText(t, doc, "a")[:80] {
		t.Error("room a changed")
	}

	// A layer nothing uses: only its own entry goes.
	plain, err := CreateLayer(doc, worldfile.Layer{ID: "spare", Kind: worldfile.KindObjects}, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, removed, err = DeleteLayer(plain, "spare")
	if err != nil || len(removed.Rooms) != 0 {
		t.Fatalf("%v %+v", err, removed)
	}
	if string(got) != testWorld {
		t.Errorf("creating and deleting a layer changed the text:\n%s", got)
	}

	_, _, err = DeleteLayer(doc, "nope")
	wantErr(t, err, "no layer")
}
