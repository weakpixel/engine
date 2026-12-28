package worldedit

import (
	"testing"
)

func TestSetRoomImage(t *testing.T) {
	doc := []byte(testWorld)
	got, err := SetRoomImage(doc, "b", "sky", "b.png")
	if err != nil {
		t.Fatal(err)
	}
	f := mustWorld(t, got)
	r, _ := f.Room("b")
	sky, _ := f.Layer("sky")
	if r.ImageOf(sky) != "b.png" {
		t.Errorf("b shows %q", r.ImageOf(sky))
	}
	if roomText(t, got, "c") != roomText(t, doc, "c") {
		t.Error("room c changed")
	}

	// "" goes back to the layer's picture.
	got, err = SetRoomImage(doc, "c", "sky", "")
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := mustWorld(t, got).Room("c"); r.ImageOf(sky) != "sky.png" {
		t.Errorf("c shows %q", r.ImageOf(sky))
	}

	_, err = SetRoomImage(doc, "b", "ground", "x.png")
	wantErr(t, err, "not a image layer")
	_, err = SetRoomImage(doc, "b", "nope", "x.png")
	wantErr(t, err, "no layer")
	_, err = SetRoomImage(doc, "nope", "sky", "x.png")
	wantErr(t, err, "no room")
}

func TestClearRoomLayer(t *testing.T) {
	doc := []byte(testWorld)
	got, err := ClearRoomLayer(doc, "b", "ground")
	if err != nil {
		t.Fatal(err)
	}
	r, _ := mustWorld(t, got).Room("b")
	if _, has := r.Layers["ground"]; has || len(r.Layers["data"].Tiles) != 1 {
		t.Errorf("layers %+v", r.Layers)
	}
	if same, err := ClearRoomLayer(doc, "a", "ground"); err != nil || string(same) != testWorld {
		t.Errorf("clearing an empty layer: %v", err)
	}
	_, err = ClearRoomLayer(doc, "b", "back")
	wantErr(t, err, "objects layer")
	_, err = ClearRoomLayer(doc, "b", "nope")
	wantErr(t, err, "no layer")
}
