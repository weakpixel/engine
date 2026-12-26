package editor

import (
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// The start room is 8 by 4 cells of 8 pixels, its corner at (-64, 32).

// ids is a stamp of w cells a row with these tile ids, -1 for empty.
func ids(w int, ids ...int) Stamp {
	st := Stamp{Width: w, Height: len(ids) / w}
	for _, id := range ids {
		if id < 0 {
			st.Cells = append(st.Cells, worldfile.Tile{Empty: true})
			continue
		}
		st.Cells = append(st.Cells, worldfile.Tile{ID: id})
	}
	return st
}

// at is the center of the start room's cell (x, y).
func at(x, y int) gfx.Vec2 { return gfx.Vec2{X: float32(-60 + 8*x), Y: float32(36 + 8*y)} }

// drag presses button at the cells' centers in turn and releases it.
func (f *fixture) drag(button input.MouseButton, points ...gfx.Vec2) {
	f.t.Helper()
	for _, p := range points {
		sp := f.e.Camera().WorldToScreen(p, image.Pt(screenW, screenH))
		f.mouse(sp.X, sp.Y, button)
		f.update()
	}
	f.src.Frame.Mouse.Buttons = 0
	f.update()
}

// hold runs do with the keys held.
func (f *fixture) hold(do func(), keys ...input.Key) {
	for _, k := range keys {
		f.src.Frame.Keys.Set(k)
	}
	f.update()
	do()
	for _, k := range keys {
		f.src.Frame.Keys.Clear(k)
	}
	f.update()
}

func (f *fixture) tap(k input.Key) { f.hold(func() {}, k) }

// painted is the start room's ground after the only paint event of f: a row
// of cells per line, "." for an empty one, and takes the events. It fails
// unless there is exactly one.
func (f *fixture) painted() string {
	f.t.Helper()
	tiles, resizes := eventsOf[Tiles](f), eventsOf[TileLayerResize](f)
	f.events = nil
	if len(tiles)+len(resizes) != 1 {
		f.t.Fatalf("%d tiles and %d resize events, want one", len(tiles), len(resizes))
	}
	c := f.s.world.content["ground"]
	if len(resizes) == 1 {
		r := resizes[0]
		c = worldfile.RoomLayer{CellOrigin: worldfile.Point(r.CellOrigin), Width: r.Width, Height: r.Height, Tiles: r.Tiles}
	} else {
		c.Tiles = slices.Clone(c.Tiles)
		for _, cell := range tiles[0].Cells {
			c.Tiles[cell.Index] = cell.Tile
		}
	}
	rows := make([]string, 4)
	for y := range rows {
		for x := range 8 {
			if t := tileAt(c, image.Pt(x, y)); t.Empty {
				rows[y] += "."
			} else {
				rows[y] += string(rune('0' + t.ID))
			}
		}
	}
	return strings.Join(rows, "/")
}

func (f *fixture) brush(tool PaintTool, st Stamp) {
	f.t.Helper()
	if err := f.s.SetBrush(Brush{Tool: tool, Layer: "ground", Stamp: st}); err != nil {
		f.t.Fatal(err)
	}
}

// The room starts as "01....../......../......../........".
func TestPaintTools(t *testing.T) {
	left, right := input.MouseLeft, input.MouseRight
	tests := []struct {
		name  string
		tool  PaintTool
		stamp Stamp
		do    func(f *fixture)
		want  string
	}{
		{"a fast drag has no gaps", PaintTiles, ids(1, 3), func(f *fixture) { f.drag(left, at(0, 1), at(7, 1)) },
			"01....../33333333/......../........"},
		{"a stamp, clipped at the room", PaintTiles, ids(2, 2, 3, 3, 2), func(f *fixture) { f.drag(left, at(7, 3)) },
			"01....../......../......../.......2"},
		{"a dragged stamp repeats in its own steps", PaintTiles, ids(2, 2, 3), func(f *fixture) { f.drag(left, at(1, 1), at(2, 1), at(3, 1), at(6, 1)) },
			"01....../.232323./......../........"},
		{"an empty stamp cell keeps the room's", PaintTiles, ids(3, 3, -1, 3), func(f *fixture) { f.drag(left, at(1, 0)) },
			"313...../......../......../........"},
		{"fill empty cells", PaintFill, ids(2, 2, 3), func(f *fixture) { f.drag(left, at(4, 2), at(5, 2)) },
			"01232323/23232323/23232323/23232323"},
		{"fill one tile", PaintFill, ids(1, 3), func(f *fixture) { f.drag(left, at(0, 0)) },
			"31....../......../......../........"},
		{"rectangle", PaintRect, ids(1, 3), func(f *fixture) { f.drag(left, at(4, 2), at(6, 1), at(2, 1)) },
			"01....../..333.../..333.../........"},
		{"square", PaintRect, ids(1, 3), func(f *fixture) {
			f.hold(func() { f.drag(left, at(2, 1), at(4, 1)) }, input.KeyShiftLeft)
		}, "01....../..333.../..333.../..333..."},
		{"from the center", PaintRect, ids(1, 3), func(f *fixture) {
			f.hold(func() { f.drag(left, at(4, 2), at(5, 3)) }, input.KeyAltLeft)
		}, "01....../...333../...333../...333.."},
		{"ellipse", PaintEllipse, ids(1, 3), func(f *fixture) { f.drag(left, at(2, 0), at(6, 3)) },
			"01.333../..33333./..33333./...333.."},
		{"erase with the right button", PaintErase, Stamp{}, func(f *fixture) { f.drag(right, at(1, 0), at(5, 3)) },
			"0......./......../......../........"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := paintFixture(t)
			f.brush(tt.tool, tt.stamp)
			tt.do(f)
			if got := f.painted(); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

// Shift paints a line from the end of the last stroke, and does not flip.
func TestPaintLine(t *testing.T) {
	f := paintFixture(t)
	f.brush(PaintTiles, ids(1, 3))
	f.drag(input.MouseLeft, at(1, 1))
	f.events = nil
	f.hold(func() { f.drag(input.MouseLeft, at(5, 1)) }, input.KeyShiftLeft)
	if got, want := f.painted(), "01....../.33333../......../........"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	// Another layer starts over.
	if err := f.s.SetBrush(Brush{Tool: PaintTiles, Layer: "floor", Stamp: ids(1, 3)}); err != nil {
		t.Fatal(err)
	}
	f.hold(func() { f.drag(input.MouseLeft, at(5, 3)) }, input.KeyShiftLeft)
	if ev := eventsOf[TileLayerResize](f); len(ev) != 1 || len(ev[0].Tiles) != 1 {
		t.Errorf("the first stroke on another layer: %+v", ev)
	}
}

// The right button takes the tiles under it as the stamp, naming their
// tileset, and keeps the tool.
func TestPickStamp(t *testing.T) {
	f := paintFixture(t)
	f.brush(PaintFill, ids(1, 3))
	f.drag(input.MouseRight, at(2, 1), at(0, 0))
	want := Brush{Tool: PaintFill, Layer: "ground", Stamp: Stamp{Width: 3, Height: 2, Cells: []worldfile.Tile{
		{Set: "t", ID: 0}, {Set: "t", ID: 1}, {Empty: true}, {Empty: true}, {Empty: true}, {Empty: true}}}}
	ev := eventsOf[BrushChange](f)
	if len(ev) != 1 || !ev[0].Brush.Equal(want) || !f.s.Brush().Equal(want) {
		t.Fatalf("picked %+v, want %+v", ev, want)
	}
	if len(eventsOf[Tiles](f))+len(eventsOf[TileLayerResize](f)) != 0 {
		t.Error("a pick changed tiles")
	}
	f.events = nil
	f.drag(input.MouseRight, at(4, 2), at(6, 3))
	if len(f.events) != 0 || !f.s.Brush().Equal(want) {
		t.Errorf("a pick of empty cells: %+v", f.events)
	}
}

func TestPaintKeys(t *testing.T) {
	f := paintFixture(t)
	f.brush(PaintTiles, ids(2, 1, 2))
	for _, tt := range []struct {
		key  input.Key
		want PaintTool
	}{{input.KeyF, PaintFill}, {input.KeyR, PaintRect}, {input.KeyO, PaintEllipse}, {input.KeyE, PaintErase}, {input.KeyS, PaintSelect}, {input.KeyW, PaintWand}, {input.KeyA, PaintSame}, {input.KeyEscape, PaintOff}, {input.KeyB, PaintTiles}} {
		f.events = nil
		f.tap(tt.key)
		if ev := eventsOf[BrushChange](f); len(ev) != 1 || ev[0].Brush.Tool != tt.want || f.s.Brush().Tool != tt.want {
			t.Fatalf("key %v: %+v, want %v", tt.key, ev, tt.want)
		}
	}
	f.tap(input.KeyC)
	if st := f.s.Brush().Stamp; !st.Equal(ids(2, 1, 2).Rotate()) {
		t.Errorf("turned stamp %+v", st)
	}
	f.tap(input.KeyX)
	f.tap(input.KeyV)
	if st := f.s.Brush().Stamp; !st.Equal(ids(2, 1, 2).Rotate().FlipHorizontal().FlipVertical()) {
		t.Errorf("flipped stamp %+v", st)
	}
	// Ctrl leaves the keys to the host.
	f.events = nil
	f.hold(func() {}, input.KeyControlLeft, input.KeyV)
	if len(f.events) != 0 {
		t.Errorf("Ctrl+V changed the brush: %+v", f.events)
	}
	// No tile layer to paint: the keys do nothing.
	if err := f.s.SetBand("actors"); err != nil {
		t.Fatal(err)
	}
	f.tap(input.KeyB)
	if f.s.Brush().Tool != PaintOff || len(f.events) != 0 {
		t.Errorf("a tool on an objects layer: %+v", f.events)
	}
}

// The brush stays in another room of the world and goes off in the overview.
func TestBrushAcrossRooms(t *testing.T) {
	f := paintFixture(t)
	text := worldText(startAt, "[0]")
	open := func(path string) {
		t.Helper()
		f.s.cfg.Path = path
		if err := f.s.Open([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	f.brush(PaintFill, ids(1, 3))
	open("w.world.json#loft")
	if b := f.s.Brush(); b.Tool != PaintFill || !b.Stamp.Equal(ids(1, 3)) {
		t.Errorf("in another room: %+v", b)
	}
	open("w.world.json")
	if b := f.s.Brush(); b.Tool != PaintOff || !b.Stamp.Equal(ids(1, 3)) {
		t.Errorf("in the overview: %+v", b)
	}
}

// Escape drops the drag, keeps the tool, and the rest of the drag does
// nothing.
func TestEscapeDropsStroke(t *testing.T) {
	f := paintFixture(t)
	f.brush(PaintRect, ids(1, 3))
	for i, p := range []gfx.Vec2{at(1, 1), at(3, 3), at(5, 3)} {
		sp := f.e.Camera().WorldToScreen(p, image.Pt(screenW, screenH))
		f.mouse(sp.X, sp.Y, input.MouseLeft)
		f.update()
		if i == 1 {
			f.tap(input.KeyEscape)
		}
	}
	f.mouse(0, 0)
	f.update()
	if len(f.events) != 0 || len(f.s.paintedCells()) != 0 || f.s.Brush().Tool != PaintRect {
		t.Errorf("events %+v, cells %v, tool %v", f.events, f.s.paintedCells(), f.s.Brush().Tool)
	}
}

// The preview under the cursor is what a click then paints.
func TestHoverPreview(t *testing.T) {
	f := paintFixture(t)
	l := f.s.world.mustTileLayer(t, "ground")
	for _, tool := range []PaintTool{PaintTiles, PaintErase, PaintFill, PaintRect} {
		f.brush(tool, ids(2, 2, 3))
		patch, _ := f.s.updateHover(l, image.Pt(1, 0))
		hover := slices.Clone(patch.order)
		f.drag(input.MouseLeft, at(1, 0))
		if got := f.s.paintedCells(); !slices.Equal(got, hover) || len(got) == 0 {
			t.Errorf("%v painted %v, the preview showed %v", tool, got, hover)
		}
	}
}
