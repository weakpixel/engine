package editor

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
)

// offTiles is worldText with the room start moved off the tile grid (8).
func offTiles() string {
	return strings.Replace(worldText(startAt, "[0]"), startAt, `{"x":-61,"y":32}`, 1)
}

// TestRoomOffTilesMoves: a room that is off the tile grid in the file opens
// with a warning, and a move takes both axes onto it.
func TestRoomOffTilesMoves(t *testing.T) {
	f := worldFixture(t, "w.world.json", offTiles())
	if w := f.s.Warnings(); len(w) != 1 || !strings.Contains(w[0].Error(), "world: rooms[start].position: -61, 32 is not whole tiles of 8x8") {
		t.Fatalf("warnings %v", w)
	}
	f.update()
	f.unzoom()
	f.clickWorld(gfx.Vec2{X: -40, Y: 48})
	f.dragWorld(gfx.Vec2{X: -40, Y: 48}, gfx.Vec2{X: -40, Y: 58})
	if m := eventsOf[RoomMove](f); len(m) != 1 || m[0] != (RoomMove{Room: "start", X: -64, Y: 40}) {
		t.Errorf("moves %v, want start at -64, 40", m)
	}
}

// TestRoomGridOffTiles: a world grid that does not fit the tiles moves rooms
// by the common multiple of both, and by tiles with Alt.
func TestRoomGridOffTiles(t *testing.T) {
	block := `{"worldGrid":{"cellSize":{"x":12,"y":12},"origin":{"x":0,"y":0}}}`
	for _, tc := range []struct {
		name string
		alt  bool
		want RoomMove
	}{
		{"grid", false, RoomMove{Room: "start", X: -96, Y: 24}},
		{"alt", true, RoomMove{Room: "start", X: -88, Y: 24}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := worldFixture(t, "w.world.json", withEditor(worldText(startAt, "[0]"), block))
			f.update()
			f.unzoom()
			f.clickWorld(gfx.Vec2{X: -40, Y: 48})
			if tc.alt {
				f.src.Frame.Keys.Set(input.KeyAltLeft)
			}
			f.dragWorld(gfx.Vec2{X: -40, Y: 48}, gfx.Vec2{X: -63, Y: 40})
			if m := eventsOf[RoomMove](f); len(m) != 1 || m[0] != tc.want {
				t.Errorf("moves %v, want %v", m, tc.want)
			}
		})
	}
}

// TestDragUsesOwnLayerGrid: with another layer current, a dragged object
// still snaps to the grid of its own layer.
func TestDragUsesOwnLayerGrid(t *testing.T) {
	block := `{"layerGrids":{"actors":{"cellSize":{"x":10,"y":10},"origin":{"x":1,"y":0}}}}`
	f := worldFixture(t, "w.world.json#start", withEditor(worldText(startAt, "[0]", worldObject("hero", "actors", 10, 0, 0)), block))
	f.s.SetSnap(SnapGrid)
	if err := f.s.SetBand("back"); err != nil {
		t.Fatal(err)
	}
	f.update()
	f.unzoom()
	f.dragWorld(gfx.Vec2{X: -54, Y: 32}, gfx.Vec2{X: -50, Y: 36})
	if p := f.pos("hero"); p != (gfx.Vec2{X: -53, Y: 32}) {
		t.Errorf("hero at %v, want the actors grid corner (-53, 32)", p)
	}
	if g := f.s.ActiveGrid(); g.CellSize != (gfx.Vec2{X: 8, Y: 8}) {
		t.Errorf("after the drag the grid is %v, want that of the current layer", g)
	}
}

// TestSnapNew: a new object goes to a corner of its layer's grid in grid mode
// only.
func TestSnapNew(t *testing.T) {
	block := `{"defaultLayer":"actors","layerGrids":{"actors":{"cellSize":{"x":10,"y":10},"origin":{"x":1,"y":0}}}}`
	world := worldFixture(t, "w.world.json#start", withEditor(worldText(startAt, "[0]"), block))
	p := gfx.Vec2{X: -51.5, Y: 38}
	for _, tc := range []struct {
		mode SnapMode
		band string
		want gfx.Vec2
	}{
		{SnapPixel, "", p},
		{SnapFree, "", p},
		{SnapGrid, "", gfx.Vec2{X: -53, Y: 42}},
		{SnapGrid, "back", gfx.Vec2{X: -48, Y: 40}},
	} {
		world.s.SetSnap(tc.mode)
		if err := world.s.SetBand(tc.band); err != nil {
			t.Fatal(err)
		}
		if got := world.s.SnapNew(p); got != tc.want {
			t.Errorf("%v in layer %q: %v, want %v", tc.mode, tc.band, got, tc.want)
		}
	}
}

// TestRoomGridWithoutTiles: rooms of a world without a tile layer are free:
// Alt rounds to whole pixels.
func TestRoomGridWithoutTiles(t *testing.T) {
	f := worldFixture(t, "w.world.json", `{"format":"weakpixel.world","version":0,"defaultRoom":"start","tileSize":{"x":8,"y":8},
		"layers":[{"id":"actors","kind":"objects"}],
		"rooms":[{"id":"start","position":{"x":-61,"y":32},"size":{"x":64,"y":32},"objects":[]}]}`)
	if w := f.s.Warnings(); len(w) != 0 {
		t.Errorf("warnings %v", w)
	}
	f.s.alt = true
	if g := f.s.roomGrid(); g != pixelGrid {
		t.Errorf("room grid with Alt %v, want whole pixels", g)
	}
}

// TestRoomFreePlaceOnTiles: beside a room that is off the tile grid, a moved
// room stops at the next whole tile.
func TestRoomFreePlaceOnTiles(t *testing.T) {
	file := &worldfile.File{TileSize: worldfile.Point{X: 8, Y: 8}, Layers: []worldfile.Layer{{ID: "g", Kind: worldfile.KindTiles}}}
	size := gfx.Vec2{X: 16, Y: 16}
	w := &worldView{file: file, tileSize: gfx.Vec2{X: 8, Y: 8}, rooms: []Room{{ID: "a", Position: gfx.Vec2{X: 13}, Size: size}}}
	r := Room{ID: "r", Size: size}
	for _, tc := range []struct{ want, free gfx.Vec2 }{
		{gfx.Vec2{}, gfx.Vec2{X: -8}},
		{gfx.Vec2{X: 24}, gfx.Vec2{X: 32}},
	} {
		if got := w.freePlace([]Room{r}, tc.want); got != tc.free {
			t.Errorf("free place for %v is %v, want %v", tc.want, got, tc.free)
		}
	}
}
