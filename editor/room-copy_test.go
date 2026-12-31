package editor

import (
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/support/worldedit"
)

// withCopies is worldText with the copies in it, as a host writes them.
func withCopies(t *testing.T, copies []RoomCopy) string {
	t.Helper()
	var list []worldedit.RoomCopy
	for _, c := range copies {
		list = append(list, worldedit.RoomCopy{Room: c.Room, ID: c.ID, Position: worldfile.Vec{X: float64(c.Position.X), Y: float64(c.Position.Y)}})
	}
	text, err := worldedit.DuplicateRooms([]byte(worldText(startAt, "[0]")), list)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// wantFree checks that no two rooms of the overview overlap.
func (f *fixture) wantFree() {
	f.t.Helper()
	rooms := f.s.Rooms()
	for i, a := range rooms {
		for _, b := range rooms[:i] {
			if overlaps(a.Rect().Grow(-overlapTolerance), b.Rect()) {
				f.t.Errorf("room %s %v is over %s %v", a.ID, a.Rect(), b.ID, b.Rect())
			}
		}
	}
}

// The rooms start (-64,32, 64 by 32) and loft (0,0, 32 by 32) have their
// middle at (-16,32).
func TestPasteRooms(t *testing.T) {
	for _, tc := range []struct {
		name        string
		at          gfx.Vec2
		start, loft gfx.Vec2
	}{
		{"free", gfx.Vec2{X: 200, Y: 200}, gfx.Vec2{X: 152, Y: 200}, gfx.Vec2{X: 216, Y: 168}},
		{"rounded to the grid", gfx.Vec2{X: 203, Y: 198}, gfx.Vec2{X: 152, Y: 200}, gfx.Vec2{X: 216, Y: 168}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := multiFixture(t)
			got, err := f.s.PasteRoomsAt(tc.at, "start", "loft")
			if err != nil {
				t.Fatal(err)
			}
			want := []RoomCopy{{"start", "start-1", tc.start}, {"loft", "loft-1", tc.loft}}
			if !slices.Equal(got, want) {
				t.Fatalf("copies %+v, want %+v", got, want)
			}
			f.apply(withCopies(t, got))
			f.wantRooms("start-1", "loft-1")
		})
	}
	t.Run("over other rooms", func(t *testing.T) {
		f := multiFixture(t)
		got, err := f.s.PasteRoomsAt(gfx.Vec2{X: -16, Y: 32}, "start", "loft")
		if err != nil {
			t.Fatal(err)
		}
		if d := got[1].Position.Sub(got[0].Position); d != (gfx.Vec2{X: 64, Y: -32}) {
			t.Errorf("the distance changed to %v", d)
		}
		f.apply(withCopies(t, got))
		f.wantFree()
	})
	t.Run("twice before the text", func(t *testing.T) {
		f := multiFixture(t)
		at := gfx.Vec2{X: 200, Y: 200}
		a, err := f.s.PasteRoomsAt(at, "loft")
		if err != nil {
			t.Fatal(err)
		}
		b, err := f.s.PasteRoomsAt(at, "loft")
		if err != nil {
			t.Fatal(err)
		}
		if a[0].ID != "loft-1" || b[0].ID != "loft-2" || a[0].Position == b[0].Position {
			t.Errorf("copies %+v and %+v", a, b)
		}
	})
	t.Run("another text selects nothing", func(t *testing.T) {
		f := multiFixture(t)
		f.clickWorld(inLoft)
		if _, err := f.s.PasteRoomsAt(gfx.Vec2{X: 200, Y: 200}, "loft"); err != nil {
			t.Fatal(err)
		}
		f.apply(worldText(startAt, "[1]"))
		f.wantRooms("loft")
	})
}

func TestDuplicateRooms(t *testing.T) {
	f := multiFixture(t)
	got, err := f.s.DuplicateRooms("loft")
	if want := []RoomCopy{{"loft", "loft-1", gfx.Vec2{X: 32}}}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("copies %+v (%v), want %+v", got, err, want)
	}
	f.apply(withCopies(t, got))
	f.wantRooms("loft-1")
	f.wantFree()
}

func TestCopyRoomsErrors(t *testing.T) {
	f := multiFixture(t)
	if got, err := f.s.PasteRooms(); got != nil || err != nil {
		t.Errorf("no ids: %v, %v", got, err)
	}
	for _, tc := range []struct {
		ids  []string
		want string
	}{{[]string{"attic"}, `no room "attic"`}, {[]string{"loft", "loft"}, "copied twice"}} {
		if _, err := f.s.PasteRooms(tc.ids...); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: error %v, want %q", tc.ids, err, tc.want)
		}
	}
	room := worldFixture(t, "w.world.json#start", worldText(startAt, "[0]"))
	if _, err := room.s.PasteRooms("loft"); err == nil || !strings.Contains(err.Error(), "world overview") {
		t.Errorf("in a room: %v", err)
	}
}

// rightClickWorld clicks the right button at the world position p.
func (f *fixture) rightClickWorld(p gfx.Vec2) {
	at := f.e.Camera().WorldToScreen(p, f.s.screenSize())
	f.mouse(at.X, at.Y)
	f.update()
	f.mouse(at.X, at.Y, input.MouseRight)
	f.update()
	f.mouse(at.X, at.Y)
	f.update()
}

func TestContextMenu(t *testing.T) {
	t.Run("rooms", func(t *testing.T) {
		f := multiFixture(t)
		f.rightClickWorld(inLoft)
		f.wantRooms("loft")
		f.dragWorld(noRoom, gfx.Vec2{X: -10, Y: 10})
		f.rightClickWorld(inStart) // one of several selected rooms
		f.wantRooms("start", "loft")
		f.rightClickWorld(noRoom)
		f.wantRooms()
		menus := eventsOf[ContextMenu](f)
		if len(menus) != 3 {
			t.Fatalf("%d menus, want 3", len(menus))
		}
		want := f.s.e.LogicalToWindow(f.e.Camera().WorldToScreen(noRoom, f.s.screenSize()))
		if got := menus[2]; got.X != want.X || got.Y != want.Y {
			t.Errorf("menu at %+v, want %v", got, want)
		}
	})
	t.Run("objects", func(t *testing.T) {
		f := worldFixture(t, "w.world.json#start", worldText(startAt, "[0]", worldObject("a", "actors", 10, 10, 0), worldObject("b", "actors", 40, 10, 0)))
		f.update()
		a, b := f.pos("a"), f.pos("b")
		f.rightClickWorld(a)
		f.wantSelected("a right click", "a")
		f.s.Select("a", "b")
		f.rightClickWorld(b)
		f.wantSelected("a right click on a selected object", "a", "b")
		f.rightClickWorld(gfx.Vec2{X: 60, Y: 90})
		f.wantSelected("a right click on empty space")
		if n := len(eventsOf[ContextMenu](f)); n != 3 {
			t.Errorf("%d menus, want 3", n)
		}
	})
	t.Run("a tile tool takes the button", func(t *testing.T) {
		f := worldFixture(t, "w.world.json#start", worldText(startAt, "[0]"))
		f.update()
		if err := f.s.SetBrush(Brush{Tool: PaintTiles, Layer: "ground", Stamp: Stamp{Width: 1, Height: 1, Cells: []worldfile.Tile{{ID: 0}}}}); err != nil {
			t.Fatal(err)
		}
		f.rightClickWorld(inStart)
		if n := len(eventsOf[ContextMenu](f)); n != 0 {
			t.Errorf("%d menus with a brush, want 0", n)
		}
	})
}
