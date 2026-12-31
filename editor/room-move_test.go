package editor

import (
	"image"
	"strings"
	"testing"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
)

// TestRoomDragBorders drags start (64 by 32) from the left border of loft
// (160 by 160, at the origin) into and across it.
func TestRoomDragBorders(t *testing.T) {
	start := gfx.Vec2{X: -64, Y: 64}
	for _, tc := range []struct {
		name       string
		by         gfx.Vec2
		held, land gfx.Vec2 // before and after the release
	}{
		{"along the border", gfx.Vec2{Y: 16}, gfx.Vec2{X: -64, Y: 80}, gfx.Vec2{X: -64, Y: 80}},
		{"the border holds", gfx.Vec2{X: 16}, start, start},
		{"the border holds and the room slides", gfx.Vec2{X: 16, Y: 16}, gfx.Vec2{X: -64, Y: 80}, gfx.Vec2{X: -64, Y: 80}},
		{"free inside, back to the closest border", gfx.Vec2{X: 48, Y: 8}, gfx.Vec2{X: -16, Y: 72}, gfx.Vec2{X: -64, Y: 72}},
		{"free inside, on to the far border", gfx.Vec2{X: 160}, gfx.Vec2{X: 96, Y: 64}, gfx.Vec2{X: 160, Y: 64}},
		{"the far border holds", gfx.Vec2{X: 208}, gfx.Vec2{X: 160, Y: 64}, gfx.Vec2{X: 160, Y: 64}},
		{"across", gfx.Vec2{X: 240}, gfx.Vec2{X: 176, Y: 64}, gfx.Vec2{X: 176, Y: 64}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := strings.Replace(worldText(`{"x":-64,"y":64}`, "[0]"), `"size":{"x":32,"y":32}`, `"size":{"x":160,"y":160}`, 1)
			f := worldFixture(t, "w.world.json", text)
			f.update()
			f.unzoom()
			grab := gfx.Vec2{X: -32, Y: 80}
			f.clickWorld(grab)
			at := f.e.Camera().WorldToScreen(grab, image.Pt(screenW, screenH))
			f.mouse(at.X, at.Y, input.MouseLeft)
			f.update()
			at = at.Add(tc.by)
			f.mouse(at.X, at.Y, input.MouseLeft)
			f.update()
			if got := f.s.Rooms()[0].Position; got != tc.held || f.mapPos("start") != tc.held {
				t.Errorf("held at %v with its map at %v, want %v", got, f.mapPos("start"), tc.held)
			}
			f.mouse(at.X, at.Y)
			f.update()
			if got := f.s.Rooms()[0].Position; got != tc.land || f.mapPos("start") != tc.land {
				t.Errorf("landed at %v with its map at %v, want %v", got, f.mapPos("start"), tc.land)
			}
			moves := eventsOf[RoomMove](f)
			if tc.land == start {
				if len(moves) != 0 {
					t.Errorf("a room that did not move reported %v", moves)
				}
				return
			}
			if want := (RoomMove{Room: "start", X: tc.land.X, Y: tc.land.Y}); len(moves) != 1 || moves[0] != want {
				t.Errorf("moves %v, want %v", moves, want)
			}
		})
	}
}

// TestRoomFreePlace: the closest place where a room overlaps no other one.
func TestRoomFreePlace(t *testing.T) {
	room := func(id string, x, y, w, h float32) Room {
		return Room{ID: id, Position: gfx.Vec2{X: x, Y: y}, Size: gfx.Vec2{X: w, Y: h}}
	}
	for _, tc := range []struct {
		name           string
		rooms, created []Room
		want, free     gfx.Vec2
	}{
		{"alone", nil, nil, gfx.Vec2{X: 3, Y: 4}, gfx.Vec2{X: 3, Y: 4}},
		{"itself is not in the way", []Room{room("r", 0, 0, 10, 10)}, nil, gfx.Vec2{X: 3}, gfx.Vec2{X: 3}},
		{"touching is free", []Room{room("a", 10, 0, 10, 10)}, nil, gfx.Vec2{}, gfx.Vec2{}},
		{"off the grid", []Room{room("a", 7, 0, 10, 10)}, nil, gfx.Vec2{}, gfx.Vec2{X: -3}},
		{"fractional", []Room{room("a", 7.1, 0, 10, 10)}, nil, gfx.Vec2{}, gfx.Vec2{X: float32(7.1) - 10}},
		{"a room waiting for the text", nil, []Room{room("a", 8, 0, 10, 10)}, gfx.Vec2{}, gfx.Vec2{X: -2}},
		{"past a gap that is too small", []Room{room("a", 0, 0, 10, 100), room("b", 15, 0, 10, 100)}, nil,
			gfx.Vec2{X: 7, Y: 50}, gfx.Vec2{X: -10, Y: 50}},
		{"into an inner corner", []Room{room("a", 0, 0, 100, 10), room("b", 0, 0, 10, 100)}, nil,
			gfx.Vec2{X: 7, Y: 6}, gfx.Vec2{X: 10, Y: 10}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &worldView{rooms: tc.rooms, created: tc.created}
			if got := w.freePlace([]Room{room("r", 0, 0, 10, 10)}, tc.want); got != tc.free {
				t.Errorf("free place %v, want %v", got, tc.free)
			}
		})
	}
}
