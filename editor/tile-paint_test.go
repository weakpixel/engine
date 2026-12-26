package editor

import (
	"image"
	"strings"
	"testing"

	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// paintFixture is the start room (at -64, 32) open with its ground layer
// (2 by 1 cells, tiles [0, 1]) and the camera at zoom 1.
func paintFixture(t *testing.T) *fixture {
	t.Helper()
	f := worldFixture(t, "w.world.json#start", worldText(startAt, "[0]"))
	f.update()
	f.unzoom()
	return f
}

// stroke presses the left button at the world points in turn and releases
// it at the last one.
func (f *fixture) stroke(points ...gfx.Vec2) {
	f.t.Helper()
	for _, p := range points {
		sp := f.e.Camera().WorldToScreen(p, image.Pt(screenW, screenH))
		f.mouse(sp.X, sp.Y, input.MouseLeft)
		f.update()
	}
	f.mouse(0, 0)
	f.update()
}

// cell0 and cell1 are the centers of the ground layer's two cells; past is
// a cell two to the right of the layer.
var (
	cell0 = gfx.Vec2{X: -60, Y: 36}
	cell1 = gfx.Vec2{X: -52, Y: 36}
	past  = gfx.Vec2{X: -36, Y: 36}
)

func TestPaintStroke(t *testing.T) {
	f := paintFixture(t)
	if err := f.s.SetBrush(Brush{Tool: PaintTiles, Layer: "ground", Stamp: TileStamp(worldfile.Tile{ID: 3})}); err != nil {
		t.Fatal(err)
	}
	f.stroke(cell0, cell1, cell0)
	ev := eventsOf[Tiles](f)
	want := Tiles{Room: "start", Layer: "ground", Cells: []TileCell{{Index: 0, Tile: worldfile.Tile{ID: 3}}, {Index: 1, Tile: worldfile.Tile{ID: 3}}}}
	if len(ev) != 1 || ev[0].Room != want.Room || ev[0].Layer != want.Layer || len(ev[0].Cells) != 2 || ev[0].Cells[0] != want.Cells[0] || ev[0].Cells[1] != want.Cells[1] {
		t.Fatalf("Tiles %+v, want %+v", ev, want)
	}
	if len(eventsOf[Edit](f)) != 0 || len(f.s.Selected()) != 0 {
		t.Error("painting selected or moved objects")
	}
	if len(f.s.paintedCells()) != 2 {
		t.Fatalf("preview %v after the stroke", f.s.paintedCells())
	}
	// The host writes the cells and sends the text back; the map reloads
	// from it and the preview goes.
	f.apply(strings.Replace(worldText(startAt, "[0]"), `"tiles":[0,1]`, `"tiles":[3,3]`, 1))
	h, _ := f.s.openRoomMap()
	gametest.StepUntil(t, f.e, 60, "the map reloads", func() bool {
		return f.e.Stores().Maps().Get(h).Layers[0].Cells[1].Tile() == f.e.Stores().Maps().Get(h).Layers[0].Cells[0].Tile() && len(f.s.paintedCells()) == 0
	})

	// The same stroke again changes nothing and reports nothing.
	f.events = nil
	f.stroke(cell0)
	if ev := eventsOf[Tiles](f); len(ev) != 0 {
		t.Errorf("a stroke that changes nothing reported %v", ev)
	}
}

func TestPaintFlipsAndErase(t *testing.T) {
	f := paintFixture(t)
	if err := f.s.SetBrush(Brush{Tool: PaintTiles, Layer: "ground", Stamp: TileStamp(worldfile.Tile{ID: 2, Flip: worldfile.FlipDiagonal | worldfile.FlipHorizontal})}); err != nil {
		t.Fatal(err)
	}
	f.stroke(cell0)
	if ev := eventsOf[Tiles](f); len(ev) != 1 || ev[0].Cells[0].Tile != (worldfile.Tile{ID: 2, Flip: worldfile.FlipDiagonal | worldfile.FlipHorizontal}) {
		t.Fatalf("Tiles %+v", ev)
	}
	f.events = nil
	if err := f.s.SetBrush(Brush{Tool: PaintErase, Layer: "ground"}); err != nil {
		t.Fatal(err)
	}
	f.stroke(cell1, past) // erasing outside the layer changes nothing
	ev := eventsOf[Tiles](f)
	if len(ev) != 1 || len(ev[0].Cells) != 1 || ev[0].Cells[0] != (TileCell{Index: 1, Tile: worldfile.Tile{Empty: true}}) {
		t.Fatalf("erase %+v", ev)
	}
	if len(eventsOf[TileLayerResize](f)) != 0 {
		t.Error("erasing outside the layer resized it")
	}
}

func TestPaintResizes(t *testing.T) {
	f := paintFixture(t)
	if err := f.s.SetBrush(Brush{Tool: PaintTiles, Layer: "ground", Stamp: TileStamp(worldfile.Tile{ID: 3})}); err != nil {
		t.Fatal(err)
	}
	f.stroke(past)
	ev := eventsOf[TileLayerResize](f)
	if len(ev) != 1 || len(eventsOf[Tiles](f)) != 0 {
		t.Fatalf("resize %+v, tiles %+v", ev, eventsOf[Tiles](f))
	}
	r := ev[0]
	e := worldfile.Tile{Empty: true}
	want := []worldfile.Tile{{ID: 0}, {ID: 1}, e, {ID: 3}}
	if r.Room != "start" || r.Layer != "ground" || r.CellOrigin != (image.Point{}) || r.Width != 4 || r.Height != 1 || len(r.Tiles) != 4 {
		t.Fatalf("resize %+v", r)
	}
	for i := range want {
		l, _, _ := f.s.world.tileLayer("ground")
		if !sameTile(l, r.Tiles[i], want[i]) {
			t.Errorf("tiles[%d] = %+v, want %+v", i, r.Tiles[i], want[i])
		}
	}
	// A cell above and left of the room is a neighbor's: nothing is painted.
	f.events = nil
	f.stroke(gfx.Vec2{X: -68, Y: 28})
	if len(f.events) != 0 || len(f.s.paintedCells()) != 0 {
		t.Fatalf("a stroke outside the room painted: events %+v, cells %v", f.events, f.s.paintedCells())
	}
}

// TestPaintSecondTileset: a brush with a set paints cells that name it, and
// a stroke in a layer the room has no cells in starts them.
func TestPaintSecondTileset(t *testing.T) {
	f := paintFixture(t)
	if err := f.s.SetBrush(Brush{Tool: PaintTiles, Layer: "ground", Stamp: TileStamp(worldfile.Tile{Set: "u", ID: 2})}); err != nil {
		t.Fatal(err)
	}
	f.stroke(cell1)
	if ev := eventsOf[Tiles](f); len(ev) != 1 || ev[0].Cells[0].Tile != (worldfile.Tile{Set: "u", ID: 2}) {
		t.Fatalf("Tiles %+v", ev)
	}
	// Tile 1 of u is not tile 1 of t (the cell's value).
	l, _, _ := f.s.world.tileLayer("ground")
	if sameTile(l, worldfile.Tile{ID: 1}, worldfile.Tile{Set: "u", ID: 1}) || !sameTile(l, worldfile.Tile{ID: 1}, worldfile.Tile{Set: "t", ID: 1}) {
		t.Error("sameTile does not compare the tilesets")
	}

	f.events = nil
	if err := f.s.SetBrush(Brush{Tool: PaintTiles, Layer: "floor", Stamp: TileStamp(worldfile.Tile{ID: 1})}); err != nil {
		t.Fatal(err)
	}
	f.stroke(cell1)
	ev := eventsOf[TileLayerResize](f)
	if len(ev) != 1 || ev[0].Layer != "floor" || ev[0].CellOrigin != image.Pt(1, 0) || ev[0].Width != 1 || ev[0].Tiles[0] != (worldfile.Tile{ID: 1}) {
		t.Fatalf("first stroke in floor %+v", ev)
	}
}

func TestSetBrush(t *testing.T) {
	f := paintFixture(t)
	tests := []struct {
		b    Brush
		want string
	}{
		{Brush{Tool: PaintTiles, Layer: "nope"}, `the world has no tile layer "nope"`},
		{Brush{Tool: PaintTiles, Layer: "back"}, `the world has no tile layer "back"`},
		{Brush{Tool: PaintTiles, Layer: "floor", Stamp: TileStamp(worldfile.Tile{Set: "u"})}, `tileset "u" is not one of layer "floor"'s tilesets`},
		{Brush{Tool: PaintTiles, Layer: "ground", Stamp: TileStamp(worldfile.Tile{ID: -1})}, "tile -1 is negative"},
		{Brush{Tool: PaintFill, Layer: "ground"}, "a stamp of 0x0 cells with 0 tiles"},
		{Brush{Tool: PaintTiles, Layer: "ground", Stamp: Stamp{Width: 2, Height: 2, Cells: make([]worldfile.Tile, 3)}}, "a stamp of 2x2 cells with 3 tiles"},
		{Brush{Tool: 7}, "unknown paint tool 7"},
	}
	for _, tt := range tests {
		if err := f.s.SetBrush(tt.b); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("SetBrush(%+v) = %v, want %q", tt.b, err, tt.want)
		}
	}
	over := worldFixture(t, "w.world.json", worldText(startAt, "[0]"))
	if err := over.s.SetBrush(Brush{Tool: PaintTiles, Layer: "ground"}); err == nil || !strings.Contains(err.Error(), "no room is open") {
		t.Errorf("SetBrush in the overview = %v", err)
	}
	if err := over.s.SetBrush(Brush{}); err != nil {
		t.Errorf("PaintOff in the overview = %v", err)
	}
	if _, err := ParsePaintTool("brush"); err == nil {
		t.Error("ParsePaintTool accepted brush")
	}
}

// mustTileLayer returns the world's tile layer id.
func (w *worldView) mustTileLayer(t *testing.T, id string) *worldfile.Layer {
	t.Helper()
	l, _, ok := w.tileLayer(id)
	if !ok {
		t.Fatalf("no tile layer %q", id)
	}
	return l
}

func TestRotateFlip(t *testing.T) {
	const h, v, d = worldfile.FlipHorizontal, worldfile.FlipVertical, worldfile.FlipDiagonal
	tests := []struct {
		name     string
		from, cw worldfile.Flip
	}{
		{"none", 0, d | h},
		{"90", d | h, h | v},
		{"180", h | v, d | v},
		{"270", d | v, 0},
		{"mirrored", h, d | h | v},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := rotateFlip(tt.from); got != tt.cw {
				t.Errorf("rotateFlip(%v) = %v, want %v", tt.from, got, tt.cw)
			}
		})
	}
	for f := range worldfile.Flip(8) {
		if got := rotateFlip(rotateFlip(rotateFlip(rotateFlip(f)))); got != f {
			t.Errorf("four turns of %v = %v", f, got)
		}
	}
}

// A world whose tileset file is missing still opens: the rooms show, tile
// layers of the tilesets that exist paint, and the only error the rooms
// report is the missing file's.
func TestPaintWithMissingTileset(t *testing.T) {
	text := strings.Replace(worldText(startAt, "[0]"), `{"id":"u","source":"t.tsj"}`, `{"id":"u","source":"gone.tsj"}`, 1)
	files := worldFiles(t, text)
	f := newFixtureFS(t, Config{Path: "w.world.json#start"}, files)
	f.update()
	f.open(text)
	gametest.StepUntil(t, f.e, 60, "the room maps spawn", func() bool {
		for _, m := range f.s.world.maps {
			if !m.room.Spawned() {
				return false
			}
		}
		return len(f.s.world.maps) > 0
	})
	for id, m := range f.s.world.maps {
		if err := m.room.Err(); err == nil || !strings.Contains(err.Error(), "gone.tsj") || strings.Contains(err.Error(), "w.world.json") {
			t.Errorf("room %s reports %v, want the tileset's error alone", id, err)
		}
	}
	f.update()
	f.unzoom()
	if err := f.s.SetBrush(Brush{Tool: PaintTiles, Layer: "ground", Stamp: TileStamp(worldfile.Tile{ID: 3})}); err != nil {
		t.Fatal(err)
	}
	f.stroke(cell0)
	ev := eventsOf[Tiles](f)
	if len(ev) != 1 || len(ev[0].Cells) != 1 || ev[0].Cells[0].Tile.ID != 3 {
		t.Fatalf("Tiles %+v", ev)
	}
	// The layer's other tileset is the missing one: painting from it works
	// too (its tile is a placeholder, and the document keeps the id).
	if err := f.s.SetBrush(Brush{Tool: PaintTiles, Layer: "ground", Stamp: TileStamp(worldfile.Tile{Set: "u", ID: 2})}); err != nil {
		t.Fatal(err)
	}
	f.events = nil
	f.stroke(cell1)
	if ev := eventsOf[Tiles](f); len(ev) != 1 || ev[0].Cells[0].Tile.Set != "u" {
		t.Errorf("Tiles %+v", ev)
	}
}
