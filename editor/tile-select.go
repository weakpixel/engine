package editor

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// This file is the tile selection of a room view: cells of the open room that
// the select tools mark, and what is done with them. The selection belongs to
// the view, not to the document: it is no edit, and only moving, cutting and
// deleting its tiles change the text, each as one stroke (tile-paint.go).

// TileSelectionChange reports that the selected cells changed: Cells is how
// many there are now, 0 for none.
type TileSelectionChange struct {
	Cells int
}

func (TileSelectionChange) event() {}

// TileCommand is something to do with the tile selection
// ([Session.TileSelection]).
type TileCommand uint8

const (
	// TileCopy makes the selected tiles the stamp, turns [PaintTiles] on
	// and drops the selection, so that the next click paints the copy
	// anywhere. Cells of the stamp that were not selected are empty.
	TileCopy TileCommand = iota
	// TileCut is TileCopy, and empties the cells.
	TileCut
	// TileDelete empties the selected cells and keeps the selection.
	TileDelete
	// TileSelectAll selects every cell of the room.
	TileSelectAll
	// TileSelectNone drops the selection.
	TileSelectNone
)

// tileCommandNames are the commands' names in the protocol, by command.
var tileCommandNames = [...]string{"copy", "cut", "delete", "all", "none"}

// ParseTileCommand returns the command named s: "copy", "cut", "delete",
// "all" or "none".
func ParseTileCommand(s string) (TileCommand, error) {
	return parseName[TileCommand]("tile command", tileCommandNames[:], s)
}

// TileSelection runs a command on the tile selection of the open room. It is
// an error while no paint tool is on. A stroke in progress is dropped.
// Copying, cutting or deleting without selected tiles does nothing.
func (s *Session) TileSelection(cmd TileCommand) error {
	if int(cmd) >= len(tileCommandNames) {
		return fmt.Errorf("editor: unknown tile command %d", uint8(cmd))
	}
	if s.play || !s.painting() {
		return errors.New("editor: TileSelection: no paint tool is on")
	}
	l, _, ok := s.world.tileLayer(s.paint.brush.Layer)
	if !ok {
		return fmt.Errorf("editor: TileSelection: the world has no tile layer %q", s.paint.brush.Layer)
	}
	s.dropStroke()
	switch cmd {
	case TileSelectAll:
		room := s.world.roomCells(l)
		s.setSelectedCells(newCellSet(rectCells(room, room)))
	case TileSelectNone:
		s.setSelectedCells(cellSet{})
	case TileDelete:
		s.emptySelection(l)
	case TileCopy, TileCut:
		st, found := s.stampOf(l, s.paint.selection.bounds, s.paint.selection.has)
		if !found {
			return nil
		}
		if cmd == TileCut {
			s.emptySelection(l)
		}
		// Painting stays inside a selection, which would keep the copy from
		// being painted anywhere else.
		s.setSelectedCells(cellSet{})
		b := Brush{Tool: PaintTiles, Layer: l.ID, Stamp: st}
		s.useBrush(b)
		s.emit(BrushChange{Brush: b, Copied: true}) // also when the stamp was the same before
	}
	return nil
}

// SelectedCells returns how many cells are selected.
func (s *Session) SelectedCells() int { return s.paint.selection.len() }

// setSelectedCells makes set the selection and reports it.
func (s *Session) setSelectedCells(set cellSet) {
	if set.equal(s.paint.selection) {
		return
	}
	s.paint.selection = set
	s.paint.hover.valid = false // painting stays inside it
	s.emit(TileSelectionChange{Cells: set.len()})
}

// emptySelection empties the selected cells of layer l, as one stroke.
func (s *Session) emptySelection(l *worldfile.Layer) {
	p := &s.paint
	p.waiting = false
	p.patch.clear()
	room := s.world.roomCells(l)
	for c := range p.selection.all() {
		if c.In(room) {
			p.patch.set(c, worldfile.Tile{Empty: true})
		}
	}
	s.commitPatch(l)
}

// paints reports whether a tool may change cell c: any while nothing is
// selected, else only a selected one.
func (p *paintState) paints(c image.Point) bool {
	return p.selection.len() == 0 || p.selection.has(c)
}

// selectOp is how the modifiers held now combine a new selection with the
// old one.
func (s *Session) selectOp() cellSetOp {
	switch {
	case s.shift && s.ctrl:
		return cellsOverlap
	case s.shift:
		return cellsAdd
	case s.ctrl:
		return cellsRemove
	}
	return cellsReplace
}

// beginSelect starts what the left button does with a select tool at cell c:
// inside the selection it moves the tiles, else it selects.
func (s *Session) beginSelect(l *worldfile.Layer, c image.Point) {
	p := &s.paint
	p.selectOp = s.selectOp()
	if p.selectOp == cellsReplace && p.selection.has(c) {
		s.startStroke(strokeMove, input.MouseLeft, c)
		p.last = c
		return
	}
	s.startStroke(strokeSelect, input.MouseLeft, c)
	p.last = c
	if p.brush.Tool != PaintSelect {
		s.selectAt(l, c)
		p.stroke = strokeDropped // one click selects once
	}
}

// selectAt selects what the select tool picks for a drag from the stroke's
// start to cell c.
func (s *Session) selectAt(l *worldfile.Layer, c image.Point) {
	p := &s.paint
	room, content := s.world.roomCells(l), s.world.content[l.ID]
	var set cellSet
	if p.brush.Tool == PaintSelect {
		set = newCellSet(rectCells(dragRect(p.start, c, false, false), room))
	} else if c.In(room) {
		old := tileAt(content, c)
		same := func(c image.Point) bool { return sameTile(l, tileAt(content, c), old) }
		if p.brush.Tool == PaintWand {
			set = newCellSet(slices.Values(connectedCells(c, room, same)))
		} else {
			set = newCellSet(rectCells(room, room)).where(same)
		}
	}
	s.setSelectedCells(p.selection.combine(p.selectOp, set))
}

// moveSelection makes the stroke's cells those of the selected tiles moved
// to where the drag is: the old cells are emptied, unless copy is set, and
// the tiles written over what is there. Empty cells do not replace anything,
// and tiles moved past the room's border are dropped.
func (s *Session) moveSelection(l *worldfile.Layer, copy bool) {
	p := &s.paint
	p.patch.clear()
	d := p.last.Sub(p.start)
	if d == (image.Point{}) {
		return
	}
	room, content := s.world.roomCells(l), s.world.content[l.ID]
	if !copy {
		for c := range p.selection.all() {
			if c.In(room) {
				p.patch.set(c, worldfile.Tile{Empty: true})
			}
		}
	}
	for c := range p.selection.all() {
		if t := tileAt(content, c); c.In(room) && !t.Empty && c.Add(d).In(room) {
			p.patch.set(c.Add(d), t)
		}
	}
}

// endMove ends a move: the selection goes with its tiles. A click without a
// drag selects as anywhere else.
func (s *Session) endMove(l *worldfile.Layer) {
	p := &s.paint
	d := p.last.Sub(p.start)
	if d == (image.Point{}) {
		s.selectAt(l, p.start)
		return
	}
	room := s.world.roomCells(l)
	s.commitPatch(l)
	s.setSelectedCells(p.selection.moved(d).where(func(c image.Point) bool { return c.In(room) }))
}

// tileSelectionColor outlines the selected cells.
var tileSelectionColor = color.RGBA{R: 90, G: 200, B: 255, A: 255}

// drawTileSelection outlines the selected cells, where a move has them now.
func (s *Session) drawTileSelection(screen ebiten.FinalScreen, l *worldfile.Layer) {
	p := &s.paint
	if p.selection.len() == 0 {
		return
	}
	var d image.Point
	if p.stroke == strokeMove {
		d = p.last.Sub(p.start)
	}
	has := func(x, y int) bool { return p.selection.has(image.Pt(x, y).Sub(d)) }
	r := p.selection.bounds.Add(d).Intersect(s.cellsInView(l))
	// An edge lies where one of two neighbors is selected. Edges in a row are
	// drawn as one line.
	const width = 2 // window pixels
	for y := r.Min.Y; y <= r.Max.Y; y++ {
		for from, to := range runs(r.Min.X, r.Max.X, func(x int) bool { return has(x, y) != has(x, y-1) }) {
			line := s.windowRect(s.world.cellsRect(l, image.Rect(from, y, to, y+1)))
			s.fillRect(screen, line.Min.X-width/2, line.Min.Y-width/2, line.Max.X-line.Min.X+width, width, tileSelectionColor)
		}
	}
	for x := r.Min.X; x <= r.Max.X; x++ {
		for from, to := range runs(r.Min.Y, r.Max.Y, func(y int) bool { return has(x, y) != has(x-1, y) }) {
			line := s.windowRect(s.world.cellsRect(l, image.Rect(x, from, x+1, to)))
			s.fillRect(screen, line.Min.X-width/2, line.Min.Y-width/2, width, line.Max.Y-line.Min.Y+width, tileSelectionColor)
		}
	}
}
