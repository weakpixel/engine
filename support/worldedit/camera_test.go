package worldedit

import (
	"bytes"
	"testing"

	"github.com/weakpixel/engine/formats/worldfile"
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

func TestSetCameraStages(t *testing.T) {
	doc := []byte(testWorld)
	c := &worldfile.Camera{
		Mode:      "spring",
		Smooth:    &worldfile.CameraSmooth{Time: f64(0.2)},
		DeadZone:  &worldfile.CameraDeadZone{Size: &worldfile.CameraSize{X: 64, Y: 48}},
		Spring:    &worldfile.CameraSpring{Frequency: f64(3), Damping: f64(0)},
		LookAhead: &worldfile.CameraLookAhead{Distance: f64(40)},
		Teleport:  f64(0),
	}
	got, err := SetWorldCamera(doc, c)
	if err != nil {
		t.Fatal(err)
	}
	f := mustWorld(t, got)
	if f.Camera == nil || *f.Camera.Spring.Damping != 0 || f.Camera.DeadZone.Size.Y != 48 ||
		*f.Camera.LookAhead.Distance != 40 || f.Camera.Teleport == nil || *f.Camera.Smooth.Time != 0.2 {
		t.Errorf("camera = %+v", f.Camera)
	}
	// A block that sets only an empty stage removes the block.
	back, err := SetWorldCamera(got, &worldfile.Camera{Spring: &worldfile.CameraSpring{}})
	if err != nil || !bytes.Equal(back, doc) {
		t.Errorf("an empty stage did not remove the block (err %v):\n%s", err, back)
	}
	// A negative value is refused and the text stays.
	bad := &worldfile.Camera{Spring: &worldfile.CameraSpring{Damping: f64(-1)}}
	if _, err := SetWorldCamera(doc, bad); err == nil {
		t.Error("a negative damping was accepted")
	}
	if out, err := SetRoomCamera(doc, "start", bad); err == nil || out != nil {
		t.Errorf("room: negative damping gave %v, %v", out, err)
	}
}

func TestSetRoomCameraAnchor(t *testing.T) {
	doc, err := SetRoomCamera([]byte(testWorld), "b", &worldfile.Camera{Mode: "static", Blend: f64(0.25)})
	if err != nil {
		t.Fatal(err)
	}
	got, err := SetRoomCameraAnchor(doc, "b", &worldfile.Vec{X: 12, Y: 8})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := mustWorld(t, got).Room("b")
	if c := r.Camera; c.Anchor == nil || *c.Anchor != (worldfile.Vec{X: 12, Y: 8}) || c.Mode != "static" || *c.Blend != 0.25 {
		t.Errorf("camera = %+v", c)
	}
	// A resize from the left moves the corner, not the camera.
	moved, err := ResizeRoom(got, "b", worldfile.Vec{X: 48}, worldfile.Vec{X: 80, Y: 32}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	was := mustWorld(t, got).Rooms[1].Position
	if r, _ := mustWorld(t, moved).Room("b"); *r.Camera.Anchor != (worldfile.Vec{X: 12 + was.X - 48, Y: 8 + was.Y}) {
		t.Errorf("anchor after the resize = %+v, the room was at %+v", r.Camera.Anchor, was)
	}
	if back, err := SetRoomCameraAnchor(got, "b", nil); err != nil || !bytes.Equal(back, doc) {
		t.Errorf("removing gave different text (err %v):\n%s", err, back)
	}
	// A room without a block gets one, and loses it again.
	only, err := SetRoomCameraAnchor([]byte(testWorld), "a", &worldfile.Vec{})
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := mustWorld(t, only).Room("a"); r.Camera == nil || r.Camera.Anchor == nil {
		t.Errorf("room a = %+v", r.Camera)
	}
	if back, err := SetRoomCameraAnchor(only, "a", nil); err != nil || string(back) != testWorld {
		t.Errorf("removing the only field (err %v):\n%s", err, back)
	}
	_, err = SetRoomCameraAnchor(doc, "nope", nil)
	wantErr(t, err, "nope")
	_, err = SetWorldCamera(doc, &worldfile.Camera{Anchor: &worldfile.Vec{}})
	wantErr(t, err, "camera.anchor: only a room's camera block can set it")
}
