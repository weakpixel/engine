package editor

import (
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// selected is the start room's selection, "#" for a selected cell.
func (f *fixture) selected() string {
	rows := make([]string, 4)
	for y := range rows {
		for x := range 8 {
			if f.s.paint.selection.has(image.Pt(x, y)) {
				rows[y] += "#"
			} else {
				rows[y] += "."
			}
		}
	}
	return strings.Join(rows, "/")
}

func (f *fixture) command(cmd TileCommand) {
	f.t.Helper()
	if err := f.s.TileSelection(cmd); err != nil {
		f.t.Fatal(err)
	}
}

// selectCells selects the rectangle from (x0, y0) to (x1, y1) and takes the
// events.
func (f *fixture) selectCells(x0, y0, x1, y1 int) {
	f.t.Helper()
	f.brush(PaintSelect, Stamp{})
	f.drag(input.MouseLeft, at(x0, y0), at(x1, y1))
	f.events = nil
}

// The room starts as "01....../......../......../........", and the cells
// (1, 1) to (3, 2) are selected before each step.
func TestSelectTools(t *testing.T) {
	const shift, ctrl = input.KeyShiftLeft, input.KeyControlLeft
	left := input.MouseLeft
	tests := []struct {
		name string
		tool PaintTool
		do   func(f *fixture)
		want string
	}{
		{"nothing", PaintSelect, func(f *fixture) {}, "......../.###..../.###..../........"},
		{"replace", PaintSelect, func(f *fixture) { f.drag(left, at(7, 3), at(5, 2)) }, "......../......../.....###/.....###"},
		{"add", PaintSelect, func(f *fixture) { f.hold(func() { f.drag(left, at(3, 2), at(5, 2)) }, shift) },
			"......../.###..../.#####../........"},
		{"remove", PaintSelect, func(f *fixture) { f.hold(func() { f.drag(left, at(1, 1), at(2, 1)) }, ctrl) },
			"......../...#..../.###..../........"},
		{"overlap", PaintSelect, func(f *fixture) { f.hold(func() { f.drag(left, at(2, 0), at(7, 1)) }, shift, ctrl) },
			"......../..##..../......../........"},
		{"a click selects one cell", PaintSelect, func(f *fixture) { f.drag(left, at(2, 2)) },
			"......../......../..#...../........"},
		{"past the border", PaintSelect, func(f *fixture) { f.drag(left, at(6, 3), at(12, 9)) },
			"......../......../......../......##"},
		{"outside the room", PaintSelect, func(f *fixture) { f.drag(left, at(10, 1)) }, "......../......../......../........"},
		{"wand", PaintWand, func(f *fixture) { f.drag(left, at(0, 0)) }, "#......./......../......../........"},
		{"wand on empty cells", PaintWand, func(f *fixture) { f.drag(left, at(5, 0)) }, "..######/########/########/########"},
		{"same", PaintSame, func(f *fixture) { f.hold(func() { f.drag(left, at(1, 0)) }, shift) },
			".#....../.###..../.###..../........"},
		{"all", PaintSelect, func(f *fixture) { f.command(TileSelectAll) }, "########/########/########/########"},
		{"none", PaintSelect, func(f *fixture) { f.command(TileSelectNone) }, "......../......../......../........"},
		{"Escape", PaintSelect, func(f *fixture) { f.tap(input.KeyEscape) }, "......../......../......../........"},
		{"another tool", PaintErase, func(f *fixture) {}, "......../.###..../.###..../........"},
		{"no tool", PaintOff, func(f *fixture) {}, "......../......../......../........"},
		{"Play", PaintSelect, func(f *fixture) { f.s.Play() }, "......../......../......../........"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := paintFixture(t)
			f.selectCells(1, 1, 3, 2)
			f.brush(tt.tool, Stamp{})
			tt.do(f)
			if got := f.selected(); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
			if ev := eventsOf[TileSelectionChange](f); len(ev) > 0 && ev[len(ev)-1].Cells != strings.Count(tt.want, "#") {
				t.Errorf("reported %+v", ev)
			}
			if n := len(eventsOf[Tiles](f)) + len(eventsOf[TileLayerResize](f)); n != 0 {
				t.Errorf("selecting changed tiles %d times", n)
			}
		})
	}
}

// Every edit of selected tiles is one paint event. The room starts as
// "01....../......../......../........".
func TestSelectionEdits(t *testing.T) {
	left := input.MouseLeft
	tests := []struct {
		name           string
		x0, y0, x1, y1 int
		do             func(f *fixture)
		// want is the room, and selection the selected cells after it.
		want, selection string
	}{
		{"delete", 1, 0, 2, 1, func(f *fixture) { f.command(TileDelete) },
			"0......./......../......../........", ".##...../.##...../......../........"},
		{"cut", 0, 0, 0, 0, func(f *fixture) { f.command(TileCut) },
			".1....../......../......../........", "......../......../......../........"},
		{"move", 0, 0, 1, 0, func(f *fixture) { f.drag(left, at(0, 0), at(3, 1), at(3, 2)) },
			"......../......../...01.../........", "......../......../...##.../........"},
		{"move over itself", 0, 0, 1, 0, func(f *fixture) { f.drag(left, at(0, 0), at(1, 0)) },
			".01...../......../......../........", ".##...../......../......../........"},
		{"move past the border", 0, 0, 1, 0, func(f *fixture) { f.drag(left, at(0, 0), at(7, 0)) },
			".......0/......../......../........", ".......#/......../......../........"},
		{"Alt copies", 0, 0, 1, 0, func(f *fixture) { f.hold(func() { f.drag(left, at(1, 0), at(4, 3)) }, input.KeyAltLeft) },
			"01....../......../......../...01...", "......../......../......../...##..."},
		{"an empty cell replaces nothing", 1, 0, 2, 0, func(f *fixture) { f.drag(left, at(2, 0), at(1, 0)) },
			"1......./......../......../........", "##....../......../......../........"},
		{"paint inside", 0, 0, 3, 0, func(f *fixture) { f.brush(PaintTiles, ids(1, 3)); f.drag(left, at(1, 0), at(6, 0)) },
			"0333..../......../......../........", "####..../......../......../........"},
		{"rectangle inside", 1, 1, 2, 2, func(f *fixture) { f.brush(PaintRect, ids(1, 3)); f.drag(left, at(0, 0), at(7, 3)) },
			"01....../.33...../.33...../........", "......../.##...../.##...../........"},
		{"erase inside", 1, 0, 2, 0, func(f *fixture) { f.brush(PaintErase, Stamp{}); f.drag(left, at(0, 0), at(3, 0)) },
			"0......./......../......../........", ".##...../......../......../........"},
		{"fill stops at the selection", 1, 0, 3, 1, func(f *fixture) { f.brush(PaintFill, ids(1, 3)); f.drag(left, at(2, 0)) },
			"0133..../.333..../......../........", ".###..../.###..../......../........"},
		{"Shift fills the selection", 1, 0, 3, 1, func(f *fixture) {
			f.brush(PaintFill, ids(1, 3))
			f.hold(func() { f.drag(left, at(2, 0)) }, input.KeyShiftLeft)
		}, "0333..../.333..../......../........", ".###..../.###..../......../........"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := paintFixture(t)
			f.selectCells(tt.x0, tt.y0, tt.x1, tt.y1)
			tt.do(f)
			if got := f.painted(); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
			if got := f.selected(); got != tt.selection {
				t.Errorf("selected %s\nwant     %s", got, tt.selection)
			}
		})
	}
}

// A drag in progress ends without selecting, and the selection there was
// stays.
func TestEscapeDropsSelect(t *testing.T) {
	f := paintFixture(t)
	f.selectCells(1, 1, 3, 2)
	for i, p := range []image.Point{{X: 5}, {X: 6}} {
		sp := f.e.Camera().WorldToScreen(at(p.X, p.Y), image.Pt(screenW, screenH))
		f.mouse(sp.X, sp.Y, input.MouseLeft)
		f.update()
		if i == 0 {
			f.tap(input.KeyEscape)
		}
	}
	f.mouse(0, 0)
	f.update()
	if got := f.s.SelectedCells(); got != 6 || len(f.events) != 0 {
		t.Errorf("%d cells, events %+v", got, f.events)
	}
}

// A copy has empty cells where nothing was selected, turns Paint on, and
// goes to another room.
func TestCopyTiles(t *testing.T) {
	f := paintFixture(t)
	f.selectCells(0, 0, 0, 0)
	f.hold(func() { f.drag(input.MouseLeft, at(1, 1)) }, input.KeyShiftLeft)
	f.events = nil
	f.command(TileCopy)
	want := Brush{Tool: PaintTiles, Layer: "ground", Stamp: Stamp{Width: 2, Height: 2, Cells: []worldfile.Tile{
		{Set: "t"}, {Empty: true}, {Empty: true}, {Empty: true}}}}
	if ev := eventsOf[BrushChange](f); len(ev) != 1 || !ev[0].Copied || !ev[0].Brush.Equal(want) {
		t.Fatalf("copied %+v, want %+v", ev, want)
	}
	if f.s.SelectedCells() != 0 {
		t.Error("the selection stayed, so the copy cannot be painted elsewhere")
	}
	f.s.cfg.Path = "w.world.json#loft"
	if err := f.s.Open([]byte(worldText(startAt, "[0]"))); err != nil {
		t.Fatal(err)
	}
	if !f.s.Brush().Equal(want) {
		t.Errorf("in another room: %+v", f.s.Brush())
	}
}

// Empty cells are no copy, and commands need a paint tool.
func TestTileCommandsWithoutTiles(t *testing.T) {
	f := paintFixture(t)
	f.selectCells(4, 1, 5, 2)
	for _, cmd := range []TileCommand{TileCopy, TileCut, TileDelete} {
		f.command(cmd)
	}
	if len(f.events) != 0 || f.s.SelectedCells() != 4 {
		t.Errorf("events %+v, %d cells", f.events, f.s.SelectedCells())
	}
	f.brush(PaintOff, Stamp{})
	if err := f.s.TileSelection(TileSelectAll); err == nil {
		t.Error("a command without a paint tool worked")
	}
	if err := f.s.TileSelection(99); err == nil {
		t.Error("an unknown command worked")
	}
	if _, err := ParseTileCommand("paste"); err == nil || !strings.Contains(err.Error(), "copy, cut, delete, all, none") {
		t.Errorf("paste: %v", err)
	}
}

// The selection stays on another layer, and ends in another room.
func TestSelectionScope(t *testing.T) {
	f := paintFixture(t)
	f.selectCells(1, 1, 3, 2)
	if err := f.s.SetBrush(Brush{Tool: PaintSelect, Layer: "floor"}); err != nil {
		t.Fatal(err)
	}
	if f.s.SelectedCells() != 6 {
		t.Errorf("%d cells on another layer", f.s.SelectedCells())
	}
	f.s.cfg.Path = "w.world.json#loft"
	if err := f.s.Open([]byte(worldText(startAt, "[0]"))); err != nil {
		t.Fatal(err)
	}
	if ev := eventsOf[TileSelectionChange](f); f.s.SelectedCells() != 0 || len(ev) != 1 || ev[0].Cells != 0 {
		t.Errorf("%d cells in another room, reported %+v", f.s.SelectedCells(), ev)
	}
}

// A random brush paints what its preview shows, tiles of the stamp only, and
// something else the next time.
func TestRandomBrush(t *testing.T) {
	f := paintFixture(t)
	l := f.s.world.mustTileLayer(t, "ground")
	f.s.paint.seed = 1
	b := Brush{Tool: PaintFill, Layer: "ground", Stamp: ids(3, 2, -1, 3), Random: true}
	if err := f.s.SetBrush(b); err != nil {
		t.Fatal(err)
	}
	patch, _ := f.s.updateHover(l, image.Pt(4, 2))
	var hover []int
	for _, c := range patch.order {
		hover = append(hover, patch.cells[c].ID)
	}
	f.drag(input.MouseLeft, at(4, 2))
	var got []int
	for _, c := range f.s.paint.patch.order {
		got = append(got, f.s.paint.patch.cells[c].ID)
	}
	if !slices.Equal(got, hover) || len(got) != 30 {
		t.Errorf("painted %v, the preview showed %v", got, hover)
	}
	twos := strings.Count(f.painted(), "2")
	if twos < 5 || twos > 25 {
		t.Errorf("%d of 30 cells have one of two tiles", twos)
	}
	if f.s.paint.seed == 1 {
		t.Error("the next stroke would paint the same tiles")
	}

	// Paint covers the cell under the cursor, not the size of the stamp.
	b.Tool = PaintTiles
	if err := f.s.SetBrush(b); err != nil {
		t.Fatal(err)
	}
	f.drag(input.MouseLeft, at(2, 1), at(4, 1))
	if cells := f.s.paintedCells(); !slices.Equal(cells, []image.Point{{X: 2, Y: 1}, {X: 3, Y: 1}, {X: 4, Y: 1}}) {
		t.Errorf("painted %v", cells)
	}
}
