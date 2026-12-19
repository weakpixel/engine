package worldedit

import (
	"strings"
	"testing"
)

func TestRenameLayer(t *testing.T) {
	doc := []byte(testWorld)
	got, err := RenameLayer(doc, "actors", "mobs")
	if err != nil {
		t.Fatal(err)
	}
	f := mustWorld(t, got)
	if ids := layerIDs(f); ids[1] != "mobs" {
		t.Fatalf("layers %v", ids)
	}
	if strings.Contains(string(got), `"actors"`) {
		t.Errorf("a reference to the old id is left:\n%s", got)
	}
	r, err := f.Room("b")
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range r.Objects {
		if (o.ID == "kid" || o.ID == "sign") && o.Layer != "mobs" {
			t.Errorf("%s is on %q", o.ID, o.Layer)
		}
	}
	if !strings.Contains(string(got), `"defaultLayer": "mobs"`) || !strings.Contains(string(got), `"mobs": {"cellSize": {"x": 4, "y": 4}}`) {
		t.Errorf("the editor block was not rewritten:\n%s", got)
	}

	// Map layers of two rooms.
	got, err = RenameLayer(doc, "back", "floor")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"b", "c"} {
		r, err := mustWorld(t, got).Room(id)
		if err != nil {
			t.Fatal(err)
		}
		if r.MapLayers[0].Layer != "floor" {
			t.Errorf("room %s map layer on %q", id, r.MapLayers[0].Layer)
		}
	}

	_, err = RenameLayer(doc, "nope", "x")
	wantErr(t, err, "no layer")
	_, err = RenameLayer(doc, "back", "front")
	wantErr(t, err, "already has")
	_, err = RenameLayer(doc, "back", "")
	wantErr(t, err, "needs an id")
	if same, err := RenameLayer(doc, "back", "back"); err != nil || string(same) != testWorld {
		t.Errorf("renaming to the same id: %v", err)
	}
}

// A room without references keeps every byte.
func TestRenameLayerUntouchedRoom(t *testing.T) {
	doc := []byte(testWorld)
	got, err := RenameLayer(doc, "actors", "mobs")
	if err != nil {
		t.Fatal(err)
	}
	// Room c has no actors reference: its text is the same.
	if a, b := roomText(t, got, "c"), roomText(t, doc, "c"); a != b {
		t.Errorf("room c changed:\n%s\n%s", a, b)
	}
}
