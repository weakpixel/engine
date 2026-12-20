package worldedit

import (
	"bytes"
	"testing"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

func f64(v float64) *float64 { return &v }

func TestSetWorldCamera(t *testing.T) {
	doc := []byte(testWorld)
	c := &worldfile.Camera{Mode: "smooth", Zoom: &worldfile.CameraZoom{Mode: "fit", Integer: true}, Blend: f64(0)}
	got, err := SetWorldCamera(doc, c)
	if err != nil {
		t.Fatal(err)
	}
	f := mustWorld(t, got)
	if f.Camera == nil || f.Camera.Mode != "smooth" || f.Camera.Zoom.Mode != "fit" || !f.Camera.Zoom.Integer || f.Camera.Blend == nil || *f.Camera.Blend != 0 {
		t.Errorf("camera = %+v", f.Camera)
	}
	// Replacing writes the whole block.
	got, err = SetWorldCamera(got, &worldfile.Camera{Axes: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if f := mustWorld(t, got); f.Camera.Mode != "" || f.Camera.Axes != "x" || f.Camera.Zoom != nil {
		t.Errorf("camera after replace = %+v", f.Camera)
	}
	// An empty block removes it and restores the old text.
	for _, empty := range []*worldfile.Camera{nil, {}} {
		back, err := SetWorldCamera(got, empty)
		if err != nil || !bytes.Equal(back, doc) {
			t.Errorf("removing gave different text (err %v):\n%s", err, back)
		}
	}
	// Removing what is not there changes nothing.
	if same, err := SetWorldCamera(doc, nil); err != nil || !bytes.Equal(same, doc) {
		t.Errorf("removing a missing block changed the text (err %v)", err)
	}
	_, err = SetWorldCamera(doc, &worldfile.Camera{Mode: "orbit"})
	wantErr(t, err, `camera.mode: unknown follow mode "orbit"`)
	_, err = SetWorldCamera(doc, &worldfile.Camera{Zoom: &worldfile.CameraZoom{Mode: "fixed"}})
	wantErr(t, err, "camera.zoom.value")
}

func TestSetRoomCamera(t *testing.T) {
	doc := []byte(testWorld)
	c := &worldfile.Camera{Mode: "static", Blend: f64(0.25)}
	got, err := SetRoomCamera(doc, "b", c)
	if err != nil {
		t.Fatal(err)
	}
	r, err := mustWorld(t, got).Room("b")
	if err != nil || r.Camera == nil || r.Camera.Mode != "static" || *r.Camera.Blend != 0.25 {
		t.Fatalf("room b = %+v, %v", r, err)
	}
	for _, id := range []string{"a", "c"} {
		was, _ := mustWorld(t, doc).RoomRef(id)
		now, _ := mustWorld(t, got).RoomRef(id)
		if !bytes.Equal(was.Raw, now.Raw) {
			t.Errorf("room %s changed", id)
		}
	}
	back, err := SetRoomCamera(got, "b", nil)
	if err != nil || !bytes.Equal(back, doc) {
		t.Errorf("removing gave different text (err %v):\n%s", err, back)
	}
	_, err = SetRoomCamera(doc, "nope", c)
	wantErr(t, err, "no room")
	_, err = SetRoomCamera(doc, "b", &worldfile.Camera{Axes: "z"})
	wantErr(t, err, "rooms[b].camera.axes")
	_, err = SetRoomCamera([]byte(`{}`), "b", c)
	wantErr(t, err, "not valid")
}
