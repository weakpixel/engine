package editor

import (
	"testing"

	"github.com/weakpixel/engine/gfx"
)

// TestRoomCreateStopsAtRooms: a new room ends at the borders of the rooms
// the drag runs into (start at (-64, 32), size (64, 32); loft at (0, 0),
// size (32, 32)).
func TestRoomCreateStopsAtRooms(t *testing.T) {
	for _, tc := range []struct {
		name      string
		from, to  gfx.Vec2
		pos, size gfx.Vec2
	}{
		{"from the left", gfx.Vec2{X: -104, Y: 32}, gfx.Vec2{X: -40, Y: 64}, gfx.Vec2{X: -104, Y: 32}, gfx.Vec2{X: 40, Y: 32}},
		{"from the right", gfx.Vec2{X: 72, Y: 8}, gfx.Vec2{X: 8, Y: 24}, gfx.Vec2{X: 32, Y: 8}, gfx.Vec2{X: 40, Y: 16}},
		{"from below", gfx.Vec2{X: -56, Y: 104}, gfx.Vec2{X: -24, Y: 40}, gfx.Vec2{X: -56, Y: 64}, gfx.Vec2{X: 32, Y: 40}},
		{"around a corner, the larger part", gfx.Vec2{X: 8, Y: 104}, gfx.Vec2{X: -24, Y: 40}, gfx.Vec2{X: -24, Y: 64}, gfx.Vec2{X: 32, Y: 40}},
		{"over a whole room", gfx.Vec2{X: -56, Y: 104}, gfx.Vec2{X: -24, Y: -40}, gfx.Vec2{X: -56, Y: 64}, gfx.Vec2{X: 32, Y: 40}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := createFixture(t)
			f.dragWorld(tc.from, tc.to)
			want := RoomCreate{Room: "room-1", Position: tc.pos, Size: tc.size}
			if got := eventsOf[RoomCreate](f); len(got) != 1 || got[0] != want {
				t.Errorf("creates %v, want %v", got, want)
			}
		})
	}
}

// TestRoomResizeStopsAtRooms: a dragged edge ends at the border of another
// room, a left edge at the last whole step before it.
func TestRoomResizeStopsAtRooms(t *testing.T) {
	for _, tc := range []struct {
		name      string
		room      Room // added to the world
		from, to  gfx.Vec2
		pos, size gfx.Vec2
	}{
		{"right edge", Room{Position: gfx.Vec2{X: 16, Y: 40}, Size: gfx.Vec2{X: 40, Y: 40}},
			gfx.Vec2{Y: 48}, gfx.Vec2{X: 40, Y: 48}, gfx.Vec2{X: -64, Y: 32}, gfx.Vec2{X: 80, Y: 32}},
		{"right edge, off the grid", Room{Position: gfx.Vec2{X: 13, Y: 40}, Size: gfx.Vec2{X: 40, Y: 40}},
			gfx.Vec2{Y: 48}, gfx.Vec2{X: 40, Y: 48}, gfx.Vec2{X: -64, Y: 32}, gfx.Vec2{X: 77, Y: 32}},
		{"left edge, off the grid", Room{Position: gfx.Vec2{X: -123, Y: 40}, Size: gfx.Vec2{X: 40, Y: 40}},
			gfx.Vec2{X: -64, Y: 48}, gfx.Vec2{X: -104, Y: 48}, gfx.Vec2{X: -80, Y: 32}, gfx.Vec2{X: 80, Y: 32}},
		{"an overlap that was there stays", Room{Position: gfx.Vec2{X: -56, Y: 40}, Size: gfx.Vec2{X: 8, Y: 8}},
			gfx.Vec2{X: -32, Y: 64}, gfx.Vec2{X: -32, Y: 80}, gfx.Vec2{X: -64, Y: 32}, gfx.Vec2{X: 64, Y: 48}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := tc.room
			f := worldFixture(t, "w.world.json", withRoom(worldText(startAt, "[0]"), "other", o.Position.X, o.Position.Y, o.Size.X, o.Size.Y))
			f.update()
			f.unzoom()
			f.clickWorld(gfx.Vec2{X: -32, Y: 48})
			f.dragWorld(tc.from, tc.to)
			if got := resizes(f); len(got) != 1 || got[0].Position != tc.pos || got[0].Size != tc.size {
				t.Errorf("resizes %+v, want %v at %v", got, tc.size, tc.pos)
			}
		})
	}
}
