package worldedit

import (
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

func TestDeleteLayer(t *testing.T) {
	doc := []byte(testWorld)

	// back: rock and its two-level descendants kid (actors) and pup
	// (front), the "ground" map layers of rooms b and c; sign stays.
	got, removed, err := DeleteLayer(doc, "back")
	if err != nil {
		t.Fatal(err)
	}
	f := mustWorld(t, got)
	if ids := layerIDs(f); !slices.Equal(ids, []string{"actors", "front"}) {
		t.Errorf("layers %v", ids)
	}
	r, _ := f.Room("b")
	var objs, maps []string
	for _, o := range r.Objects {
		objs = append(objs, o.ID)
	}
	for _, l := range r.MapLayers {
		maps = append(maps, l.ID)
	}
	if !slices.Equal(objs, []string{"sign"}) {
		t.Errorf("objects %v, want only sign", objs)
	}
	if !slices.Equal(maps, []string{"data", "trees"}) {
		t.Errorf("map layers %v: the data-only layer stays", maps)
	}
	wantRemoved := Removed{Rooms: []RoomRemoved{
		{Room: "b", Objects: []string{"rock", "kid", "pup"}, MapLayers: []string{"ground"}},
		{Room: "c", MapLayers: []string{"ground"}},
	}}
	if len(removed.Rooms) != 2 || removed.Rooms[0].Room != "b" || removed.Rooms[1].Room != "c" ||
		!slices.Equal(removed.Rooms[0].Objects, wantRemoved.Rooms[0].Objects) ||
		!slices.Equal(removed.Rooms[0].MapLayers, []string{"ground"}) ||
		!slices.Equal(removed.Rooms[1].MapLayers, []string{"ground"}) || len(removed.Rooms[1].Objects) != 0 {
		t.Errorf("removed %+v, want %+v", removed, wantRemoved)
	}
	if strings.Contains(string(got), `"back": {"cellSize"`) {
		t.Errorf("the layer's grid is left:\n%s", got)
	}
	if !strings.Contains(string(got), `"defaultLayer": "actors"`) {
		t.Error("the default layer of another layer was removed")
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
	plain, err := CreateLayer(doc, worldfile.Layer{ID: "spare"}, 1)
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
