package editor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/weakpixel/engine/gfx"
)

// labelFixture opens the overview of a world with 8 pixel tiles and these
// rooms, at zoom 1 with the world's origin at the window pixel (10, 60).
func labelFixture(t *testing.T, rooms ...string) *fixture {
	t.Helper()
	f := worldFixture(t, "w.world.json", `{"format":"weakpixel.world","version":0,"defaultRoom":"a","tileSize":{"x":8,"y":8},
		"layers":[{"id":"main","kind":"objects"}],"tilesets":[],"rooms":[`+strings.Join(rooms, ",")+`]}`)
	lookAt(f, 1, gfx.Vec2{X: 10, Y: 60})
	return f
}

// lookAt zooms the camera and puts the world's origin at the window pixel at.
func lookAt(f *fixture, zoom float32, at gfx.Vec2) {
	cam := f.e.Camera()
	cam.Zoom = zoom
	origin := f.s.windowRect(gfx.Rect{}).Min
	cam.Pos = cam.Pos.Add(origin.Sub(at).Mul(1 / zoom))
}

// labelRoom is one room as JSON.
func labelRoom(id, name string, x, y, w, h int) string {
	return fmt.Sprintf(`{"id":%q,"name":%q,"position":{"x":%d,"y":%d},"size":{"x":%d,"y":%d},"objects":[]}`, id, name, x, y, w, h)
}

func TestRoomLabels(t *testing.T) {
	tests := []struct {
		name     string
		rooms    []string
		zoom     float32
		selected string
		want     []string // "name|cells" in drawing order
	}{
		{"name and size", []string{labelRoom("a", "Forest", 0, 0, 160, 96)}, 1, "", []string{"Forest|20 × 12 cells"}},
		{"id without a name", []string{labelRoom("a", "", 0, 0, 160, 96)}, 1, "", []string{"a|20 × 12 cells"}},
		{"off the tile grid", []string{labelRoom("a", "", 0, 0, 164, 96)}, 1, "", []string{"a|20.5 × 12 cells"}},
		{"a narrow room uses free space", []string{labelRoom("a", "Forest", 0, 0, 16, 96)}, 1, "", []string{"Forest|2 × 12 cells"}},
		{"no space for the unit", []string{labelRoom("a", "A", 0, 0, 72, 96), labelRoom("b", "B", 72, 0, 160, 96)}, 1, "", []string{"A|9 × 12", "B|20 × 12 cells"}},
		{"the name is cut", []string{labelRoom("a", "A long name", 0, 0, 48, 96), labelRoom("b", "B", 48, 0, 160, 96)}, 1, "", []string{"A…|", "B|20 × 12 cells"}},
		{"the selected room is whole and last", []string{labelRoom("a", "A long name", 0, 0, 48, 96), labelRoom("b", "B", 48, 0, 160, 96)}, 1, "a", []string{"B|20 × 12 cells", "A long name|6 × 12 cells"}},
		{"low rooms", []string{labelRoom("a", "A", 0, 0, 160, 32), labelRoom("b", "B", 0, 32, 160, 16)}, 1, "", []string{"A|"}},
		{"zoomed out", []string{labelRoom("a", "A", 0, 0, 1600, 960)}, 0.1, "", []string{"A|200 × 120 cells"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := labelFixture(t, tc.rooms...)
			lookAt(f, tc.zoom, gfx.Vec2{X: 10, Y: 60})
			f.s.world.selectedRooms = []string{tc.selected}
			var got []string
			for _, l := range f.s.roomLabels() {
				got = append(got, l.name+"|"+l.cells)
			}
			if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Errorf("labels %q, want %q", got, tc.want)
			}
		})
	}
}

// TestRoomLabelPlace: a label stands above its room's left edge, holds at the
// top and left of the window while the room is in view, leaves with the room,
// and has the same size at another zoom.
func TestRoomLabelPlace(t *testing.T) {
	f := labelFixture(t, labelRoom("a", "Forest", 0, 0, 160, 96))
	at := func(zoom, y float32) gfx.Rect {
		t.Helper()
		lookAt(f, zoom, gfx.Vec2{X: 10, Y: y})
		labels := f.s.roomLabels()
		if len(labels) != 1 {
			t.Fatalf("labels %v", labels)
		}
		return labels[0].rect
	}
	above := at(1, 60)
	if above.Min.X != 10 || above.Max.Y != 60-roomLabelGap {
		t.Errorf("the label is at %v, want it above the room at (10, 60)", above)
	}
	if r := at(2, 60); r.W() != above.W() || r.H() != above.H() {
		t.Errorf("the label is %gx%g at zoom 2, want %gx%g", r.W(), r.H(), above.W(), above.H())
	}
	if r := at(1, -20); r.Min.Y != 0 {
		t.Errorf("with the room's top above the window the label is at %v, want the top edge", r)
	}
	if r := at(1, -90); r.Max.Y != 6 {
		t.Errorf("the label of a room that leaves the window ends at %g, want the room's bottom at 6", r.Max.Y)
	}
	lookAt(f, 1, gfx.Vec2{X: -100, Y: 60})
	if r := f.s.roomLabels()[0].rect; r.Min.X != 0 {
		t.Errorf("with the room's left side outside the window the label is at %v, want the left edge", r)
	}
	lookAt(f, 1, gfx.Vec2{X: -170, Y: 60})
	if r := f.s.roomLabels()[0].rect; r.Min.X != -170 {
		t.Errorf("the label of a room left of the window is at %v, want it with the room", r)
	}
	f.s.SetGizmoScale(2)
	if r := at(1, 60); r.H() < above.H()*1.8 {
		t.Errorf("the label is %g high at gizmo scale 2, want about twice %g", r.H(), above.H())
	}
}
