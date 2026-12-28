package editor

import (
	"errors"
	"fmt"
	"image"
	"iter"
	"math"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/runtime/tilemap"
	"github.com/weakpixel/engine/support/worldedit"
	"github.com/weakpixel/engine/formats/worldfile"
)

// This file is tile painting in a world's room view: with a [Brush] set, the
// mouse paints, fills or erases cells of one tile layer of the open room.
// The viewport shows a stroke at once (a local preview over the map,
// tile-preview.go); the document changes only when the stroke ends, as one
// [Tiles] event, or one [TileLayerResize] when the stroke reached past the
// layer's rectangle. The text stays the result: the host writes it, sends it
// back, and the room's map reloads from it.

// PaintTool is what the mouse does to tiles.
type PaintTool uint8

const (
	// PaintOff leaves the mouse to selecting and dragging objects.
	PaintOff PaintTool = iota
	// PaintTiles paints the brush's stamp along the drag.
	PaintTiles
	// PaintErase empties cells.
	PaintErase
	// PaintFill fills the connected cells that are the same as the clicked
	// one.
	PaintFill
	// PaintRect fills the rectangle of the drag.
	PaintRect
	// PaintEllipse fills the ellipse of the drag.
	PaintEllipse
	// PaintSelect selects the cells of the dragged rectangle. This tool and
	// the next two move the selected tiles with a drag that begins inside the
	// selection.
	PaintSelect
	// PaintWand selects the connected cells that are the same as the clicked
	// one.
	PaintWand
	// PaintSame selects every cell of the room that is the same as the
	// clicked one.
	PaintSame
)

// paintToolNames are the tools' names in the protocol, by tool.
var paintToolNames = [...]string{"off", "paint", "erase", "fill", "rect", "ellipse", "select", "wand", "same"}

// String returns the tool's name in the protocol: "off", "paint", "erase",
// "fill", "rect", "ellipse", "select", "wand" or "same".
func (t PaintTool) String() string {
	if int(t) < len(paintToolNames) {
		return paintToolNames[t]
	}
	return fmt.Sprintf("PaintTool(%d)", uint8(t))
}

// ParsePaintTool returns the tool named s, as [PaintTool.String] writes it.
func ParsePaintTool(s string) (PaintTool, error) {
	return parseName[PaintTool]("paint tool", paintToolNames[:], s)
}

// parseName returns the value of the enum T whose name in names is s. what
// names the enum in the error.
func parseName[T ~uint8](what string, names []string, s string) (T, error) {
	if i := slices.Index(names, s); i >= 0 {
		return T(i), nil
	}
	return 0, fmt.Errorf("editor: unknown %s %q (want %s)", what, s, strings.Join(names, ", "))
}

// selects reports whether t is one of the select tools.
func (t PaintTool) selects() bool { return t == PaintSelect || t == PaintWand || t == PaintSame }

// stamps reports whether t paints the stamp, and so needs one.
func (t PaintTool) stamps() bool { return t != PaintOff && t != PaintErase && !t.selects() }

// Brush is the tile painting state of a room view.
type Brush struct {
	Tool PaintTool
	// Layer is the id of the painted tile layer of the world.
	Layer string
	// Stamp is the tiles to paint. The tileset of each is one of the
	// layer's, "" for its first. PaintOff, PaintErase and the select tools
	// keep it for the next tool and work without one.
	Stamp Stamp
	// Random paints a random tile of the stamp in each cell instead of the
	// stamp as it is. A tile that the stamp has twice comes twice as often.
	Random bool
}

// Equal reports whether both brushes are the same.
func (b Brush) Equal(o Brush) bool {
	return b.Tool == o.Tool && b.Layer == o.Layer && b.Random == o.Random && b.Stamp.Equal(o.Stamp)
}

// TileCell is one changed cell of a [Tiles] event: Index into the layer's
// "tiles" array and its new value (Tile.Empty for an erased cell).
//
// It is [worldedit.TileCell], which a host writes with [worldedit.SetTiles].
type TileCell = worldedit.TileCell

// Tiles reports a finished paint stroke inside the room's cells of the
// layer: the shell writes each cell's value at
// rooms[Room].layers[Layer].tiles[Index].
type Tiles struct {
	Room, Layer string
	Cells       []TileCell
}

// TileLayerResize reports a finished stroke that reached past the room's
// cells of the layer (or a first stroke in a room without cells there): the
// shell replaces cellOrigin, width, height and the whole tiles array of
// rooms[Room].layers[Layer].
type TileLayerResize struct {
	Room, Layer   string
	CellOrigin    image.Point
	Width, Height int
	Tiles         []worldfile.Tile
}

func (Tiles) event()           {}
func (TileLayerResize) event() {}

// strokeKind is what the pressed mouse button does until it is released.
type strokeKind uint8

const (
	strokeNone strokeKind = iota
	// strokeFree paints or erases along the drag.
	strokeFree
	// strokeRect and strokeEllipse cover the shape of the drag.
	strokeRect
	strokeEllipse
	// strokePick takes the tiles of the dragged rectangle as the stamp.
	strokePick
	// strokeSelect selects the dragged rectangle, and strokeMove moves the
	// selected tiles.
	strokeSelect
	strokeMove
	// strokeDropped does nothing until the button is released.
	strokeDropped
)

// tilePatch is a set of cells (in layer cell coordinates) with new values,
// in the order they were first set.
type tilePatch struct {
	cells map[image.Point]worldfile.Tile
	order []image.Point
}

func (p *tilePatch) set(c image.Point, t worldfile.Tile) {
	if p.cells == nil {
		p.cells = map[image.Point]worldfile.Tile{}
	}
	if _, seen := p.cells[c]; !seen {
		p.order = append(p.order, c)
	}
	p.cells[c] = t
}

func (p *tilePatch) clear() {
	clear(p.cells)
	p.order = p.order[:0]
}

// paintState is the brush, the stroke in progress and the preview of the
// last one.
type paintState struct {
	brush  Brush
	stroke strokeKind
	// button is the mouse button of the stroke, start the cell it was
	// pressed on, and last the cell the stroke reached. last stays after a
	// free stroke for the line of Shift; hasLast says that there is one.
	button      input.MouseButton
	start, last image.Point
	hasLast     bool
	// square and centered are the modifiers the shape of the stroke was made
	// with, and copied whether a move leaves the tiles where they were.
	square, centered, copied bool
	// selection is the selected cells (tile-select.go), and selectOp how the
	// stroke in progress changes them.
	selection cellSet
	selectOp  cellSetOp
	// seed picks the tiles of a random brush. It changes with every stroke,
	// so the preview shows the tiles that the next one paints.
	seed uint64
	// anchor is a cell where a copy of the stamp begins: a free stroke
	// repeats the stamp from there in steps of its size.
	anchor image.Point
	// patch is the cells of the stroke, and after it the preview.
	patch tilePatch
	// waitVersion is the room map's version when the stroke ended: the
	// preview shows until the map reloads with the new text.
	waitVersion uint32
	waiting     bool
	// hover is what a click would paint (tile-preview.go).
	hover hoverState
}

// SetBrush sets the brush of the room view. [PaintOff] always works; any
// other tool is an error outside a room view, while an objects layer is
// selected, and for a layer that is not a tile layer of the world. A tool
// that paints needs a stamp with cells, and every stamp with cells must have
// tiles of the layer's tilesets. A stroke in progress is dropped, and PaintOff
// drops the tile selection. The session
// keeps b.Stamp.Cells, which must not change afterwards.
func (s *Session) SetBrush(b Brush) error {
	if int(b.Tool) >= len(paintToolNames) {
		return fmt.Errorf("editor: unknown paint tool %d", uint8(b.Tool))
	}
	if b.Tool != PaintOff {
		if err := s.checkBrush(b); err != nil {
			return fmt.Errorf("editor: SetBrush: %w", err)
		}
	}
	s.endDrag()
	s.useBrush(b)
	return nil
}

// checkBrush reports why the open view cannot take the brush b, whose tool
// is not PaintOff.
func (s *Session) checkBrush(b Brush) error {
	if s.world == nil || s.world.room == "" {
		return errors.New("no room is open")
	}
	if band := s.Band(); band != "" {
		return fmt.Errorf("objects layer %q is selected", band)
	}
	l, _, ok := s.world.tileLayer(b.Layer)
	if !ok {
		return fmt.Errorf("the world has no tile layer %q", b.Layer)
	}
	if !b.Tool.stamps() && len(b.Stamp.Cells) == 0 {
		return nil
	}
	return b.Stamp.Validate(l)
}

// useBrush makes b the brush. On the same layer the end of the last stroke
// stays for the line of Shift, and so does its preview while the map has not
// reloaded. The selection ends with the tool.
func (s *Session) useBrush(b Brush) {
	if b.Tool == PaintOff {
		s.setSelectedCells(cellSet{})
	}
	p := &s.paint
	next := paintState{brush: b, selection: p.selection, seed: p.seed}
	if b.Layer == p.brush.Layer && b.Tool != PaintOff {
		next.last, next.hasLast, next.anchor = p.last, p.hasLast, p.anchor
		if p.waiting {
			next.patch, next.waiting, next.waitVersion = p.patch, true, p.waitVersion
		}
	}
	*p = next
}

// BrushChange reports that the session changed the brush by itself, from a
// key or the right button in the viewport ([Session.SetBrush] emits
// nothing): the shell shows Brush and sends its next brush from it.
type BrushChange struct {
	Brush Brush
	// Copied says that the stamp is a copy of the selected tiles
	// ([TileCopy], [TileCut]): the shell keeps it to paste it again.
	Copied bool
}

func (BrushChange) event() {}

// changeBrush makes b the brush and reports it. A brush the view cannot
// take changes nothing.
func (s *Session) changeBrush(b Brush) {
	if b.Equal(s.paint.brush) || (b.Tool != PaintOff && s.checkBrush(b) != nil) {
		return
	}
	s.useBrush(b)
	s.emit(BrushChange{Brush: b})
}

// Brush returns the brush ([Session.SetBrush]).
func (s *Session) Brush() Brush { return s.paint.brush }

// keepBrush keeps the brush of the last world view in the one just opened:
// painting goes on in another room, and stops where the brush does not fit
// (the overview, a world without its layer).
func (s *Session) keepBrush() {
	if b := &s.paint.brush; b.Tool != PaintOff && s.checkBrush(*b) != nil {
		b.Tool = PaintOff
	}
}

// painting reports whether the left button paints now.
func (s *Session) painting() bool {
	return s.paint.brush.Tool != PaintOff && s.world != nil && s.world.room != ""
}

// tileLayer returns the world's tile layer id and the open room's cells of
// it (zero when the room has none).
func (w *worldView) tileLayer(id string) (*worldfile.Layer, worldfile.RoomLayer, bool) {
	if w.file == nil {
		return nil, worldfile.RoomLayer{}, false
	}
	l, ok := w.file.Layer(id)
	if !ok || l.Kind != worldfile.KindTiles {
		return nil, worldfile.RoomLayer{}, false
	}
	return l, w.content[id], true
}

// handlePaint applies one tick of the mouse with a brush, the cursor at the
// world position world. pressed tells the buttons that went down this tick.
func (s *Session) handlePaint(m *input.MouseFrame, world gfx.Vec2, pressed func(input.MouseButton) bool) {
	p := &s.paint
	l, _, ok := s.world.tileLayer(p.brush.Layer)
	if !ok {
		return
	}
	c := s.world.cellAt(l, world)
	switch {
	case p.stroke != strokeNone && !m.Down(p.button):
		s.endStroke()
	case p.stroke != strokeNone:
		s.moveStroke(l, c)
	case pressed(input.MouseLeft):
		s.beginStroke(l, c)
	case pressed(input.MouseRight):
		// The right button takes tiles, and with the eraser it erases a
		// rectangle.
		kind := strokePick
		if p.brush.Tool == PaintErase {
			kind = strokeRect
		}
		s.startStroke(kind, input.MouseRight, c)
		s.moveStroke(l, c)
	}
}

// beginStroke starts what the left button does with the brush's tool at
// cell c.
func (s *Session) beginStroke(l *worldfile.Layer, c image.Point) {
	p := &s.paint
	switch p.brush.Tool {
	case PaintTiles, PaintErase:
		from, line := p.last, s.shift && p.hasLast
		s.startStroke(strokeFree, input.MouseLeft, c)
		if !line {
			from, p.anchor = c, s.stampOrigin(c)
		}
		s.paintLine(&p.patch, l, p.anchor, from, c)
		p.last = c
	case PaintFill:
		s.startStroke(strokeFree, input.MouseLeft, c)
		s.fillArea(&p.patch, l, c)
		s.endStroke()
		p.stroke = strokeDropped // one click fills once
	case PaintRect, PaintEllipse:
		kind := strokeRect
		if p.brush.Tool == PaintEllipse {
			kind = strokeEllipse
		}
		s.startStroke(kind, input.MouseLeft, c)
		s.moveStroke(l, c)
	case PaintSelect, PaintWand, PaintSame:
		s.beginSelect(l, c)
	}
}

// startStroke starts a stroke of a button at cell c, without cells.
func (s *Session) startStroke(kind strokeKind, b input.MouseButton, c image.Point) {
	p := &s.paint
	p.stroke, p.button, p.start = kind, b, c
	p.waiting = false
	p.patch.clear()
}

// dropStroke ends the stroke in progress without its cells. The button does
// nothing more until it is released.
func (s *Session) dropStroke() {
	p := &s.paint
	if p.stroke == strokeNone || p.stroke == strokeDropped {
		return
	}
	p.stroke, p.hasLast = strokeDropped, false
	p.patch.clear()
}

// moveStroke brings the stroke to cell c.
func (s *Session) moveStroke(l *worldfile.Layer, c image.Point) {
	p := &s.paint
	switch p.stroke {
	case strokeFree:
		if c != p.last {
			// The mouse can pass many cells in one tick.
			s.paintLine(&p.patch, l, p.anchor, p.last, c)
			p.last = c
		}
	case strokePick, strokeSelect:
		p.last = c
	case strokeMove:
		if c != p.last || s.alt != p.copied {
			p.last, p.copied = c, s.alt
			s.moveSelection(l, p.copied)
		}
	case strokeRect, strokeEllipse:
		// Shift and Alt shape a left drag only: the right button's rectangle
		// is the one dragged.
		square, centered := s.shift && p.button == input.MouseLeft, s.alt && p.button == input.MouseLeft
		if len(p.patch.order) > 0 && c == p.last && square == p.square && centered == p.centered {
			return
		}
		p.last, p.square, p.centered = c, square, centered
		p.patch.clear()
		r, clip := p.strokeRect(), s.world.roomCells(l)
		cells := rectCells(r, clip)
		if p.stroke == strokeEllipse {
			cells = ellipseCells(r, clip)
		}
		s.stampCells(&p.patch, cells, r.Min)
	}
}

// strokeRect is the rectangle of cells a shape, pick or select stroke covers.
func (p *paintState) strokeRect() image.Rectangle {
	if p.stroke == strokePick || p.stroke == strokeSelect {
		return dragRect(p.start, p.last, false, false)
	}
	return dragRect(p.start, p.last, p.square, p.centered)
}

// stampOrigin is the top left cell of a stamp with cell c under the cursor
// at its middle. A random brush paints the cell c only.
func (s *Session) stampOrigin(c image.Point) image.Point {
	st := s.paint.brush.Stamp
	if s.paint.brush.Tool != PaintTiles || s.paint.brush.Random {
		return c
	}
	return c.Sub(image.Pt((st.Width-1)/2, (st.Height-1)/2))
}

// paintLine adds the brush along the line from a to b to patch: the stamps
// that repeat from anchor in steps of the stamp's size and lie under the
// line, or empty cells for the eraser. Cells outside the room are left out.
func (s *Session) paintLine(patch *tilePatch, l *worldfile.Layer, anchor, a, b image.Point) {
	clip := s.world.roomCells(l)
	if s.paint.brush.Tool == PaintErase {
		for c := range lineCells(a, b) {
			if c.In(clip) && s.paint.paints(c) {
				patch.set(c, worldfile.Tile{Empty: true})
			}
		}
		return
	}
	st := s.paint.brush.Stamp
	size := image.Pt(st.Width, st.Height)
	if s.paint.brush.Random {
		size = image.Pt(1, 1)
	}
	prev, first := image.Point{}, true
	for c := range lineCells(a, b) {
		d := c.Sub(anchor)
		slot := image.Pt(floorDiv(d.X, size.X), floorDiv(d.Y, size.Y))
		if !first && slot == prev {
			continue
		}
		prev, first = slot, false
		at := anchor.Add(image.Pt(slot.X*size.X, slot.Y*size.Y))
		s.stampCells(patch, rectCells(image.Rectangle{Min: at, Max: at.Add(size)}, clip), at)
	}
}

// fillArea adds the area around cell c to patch: the connected cells of the
// room with c's value that the selection leaves to paint, covered with the
// stamp from the area's top left. With Shift the area is the whole selection.
func (s *Session) fillArea(patch *tilePatch, l *worldfile.Layer, c image.Point) {
	content := s.world.content[l.ID]
	old := tileAt(content, c)
	room := s.world.roomCells(l)
	var area []image.Point
	if s.shift && s.paint.selection.len() > 0 {
		area = slices.Collect(s.paint.selection.where(func(c image.Point) bool { return c.In(room) }).all())
	} else {
		area = connectedCells(c, room, func(c image.Point) bool {
			return s.paint.paints(c) && sameTile(l, tileAt(content, c), old)
		})
	}
	if len(area) == 0 {
		return
	}
	origin := area[0]
	for _, c := range area {
		origin.X, origin.Y = min(origin.X, c.X), min(origin.Y, c.Y)
	}
	s.stampCells(patch, slices.Values(area), origin)
}

// stampCells adds cells to patch with the tiles of the stamp repeated from
// origin (or random ones of it), or empty for the eraser. A cell under an
// empty cell of the stamp is left out, and so is one outside the selection.
func (s *Session) stampCells(patch *tilePatch, cells iter.Seq[image.Point], origin image.Point) {
	p := &s.paint
	at := func(c image.Point) worldfile.Tile { return p.brush.Stamp.At(c.X-origin.X, c.Y-origin.Y) }
	switch {
	case p.brush.Tool == PaintErase:
		at = func(image.Point) worldfile.Tile { return worldfile.Tile{Empty: true} }
	case p.brush.Random:
		tiles := slices.DeleteFunc(slices.Clone(p.brush.Stamp.Cells), func(t worldfile.Tile) bool { return t.Empty })
		if len(tiles) == 0 {
			return
		}
		at = func(c image.Point) worldfile.Tile { return tiles[cellHash(p.seed, c)%uint64(len(tiles))] }
	}
	for c := range cells {
		if !p.paints(c) {
			continue
		}
		if t := at(c); !t.Empty || p.brush.Tool == PaintErase {
			patch.set(c, t)
		}
	}
}

// pickStamp takes the tiles of the layer's cells in r as the stamp. Only
// empty cells pick nothing. A tool that uses the stamp stays.
func (s *Session) pickStamp(l *worldfile.Layer, r image.Rectangle) {
	st, found := s.stampOf(l, r, func(image.Point) bool { return true })
	if !found {
		return
	}
	b := s.paint.brush
	b.Stamp = st
	s.changeBrush(b)
}

// stampOf returns the tiles of the room's cells of layer l in r as a stamp,
// each naming its tileset, so that it means the same on another layer. Cells
// for which take is false are empty. found is false when all of them are.
func (s *Session) stampOf(l *worldfile.Layer, r image.Rectangle, take func(image.Point) bool) (st Stamp, found bool) {
	r = r.Intersect(s.world.roomCells(l))
	content := s.world.content[l.ID]
	st = Stamp{Width: r.Dx(), Height: r.Dy()}
	for c := range rectCells(r, r) {
		t := worldfile.Tile{Empty: true}
		if take(c) {
			t = tileAt(content, c)
		}
		if !t.Empty {
			t.Set, found = l.TilesetOf(t), true
		}
		st.Cells = append(st.Cells, t)
	}
	return st, found
}

// tileAt is the value of cell at in the room's content c of a layer, empty
// outside its rectangle.
func tileAt(c worldfile.RoomLayer, at image.Point) worldfile.Tile {
	x, y := at.X-c.CellOrigin.X, at.Y-c.CellOrigin.Y
	if i := y*c.Width + x; x >= 0 && x < c.Width && y >= 0 && y < c.Height && i < len(c.Tiles) {
		return c.Tiles[i]
	}
	return worldfile.Tile{Empty: true}
}

// The keys of the room view's brush. Ctrl or Meta held leaves them to the
// host (copy, cut and paste). They are key positions, so the flips are not
// on Y and Z, which trade places on some layouts.
const (
	keyFlipH  = input.KeyX // flips the stamp horizontally
	keyFlipV  = input.KeyV // flips it vertically
	keyRotate = input.KeyC // turns it 90° clockwise
)

// toolKeys are the keys that pick a paint tool.
var toolKeys = [...]struct {
	key  input.Key
	tool PaintTool
}{
	{input.KeyB, PaintTiles},
	{input.KeyF, PaintFill},
	{input.KeyR, PaintRect},
	{input.KeyO, PaintEllipse},
	{input.KeyE, PaintErase},
	{input.KeyS, PaintSelect},
	{input.KeyW, PaintWand},
	{input.KeyA, PaintSame},
}

// handlePaintKeys applies the paint keys pressed this tick (keys is this
// tick's keyboard, prev the last's) and reports a new brush as a
// [BrushChange]. Escape drops the stroke in progress, else the selection,
// else the tool.
func (s *Session) handlePaintKeys(keys, prev *input.KeySet) {
	p := &s.paint
	if s.ctrl || s.world == nil || s.world.room == "" {
		return
	}
	pressed := func(k input.Key) bool { return keys.Has(k) && !prev.Has(k) }
	if p.stroke != strokeNone {
		if pressed(input.KeyEscape) {
			s.dropStroke()
		}
		return
	}
	b := p.brush
	for _, k := range toolKeys {
		if pressed(k.key) {
			b.Tool = k.tool
		}
	}
	if pressed(input.KeyEscape) {
		if p.selection.len() > 0 {
			s.setSelectedCells(cellSet{})
		} else {
			b.Tool = PaintOff
		}
	}
	if b.Tool.stamps() && len(b.Stamp.Cells) > 0 {
		if pressed(keyFlipH) {
			b.Stamp = b.Stamp.FlipHorizontal()
		}
		if pressed(keyFlipV) {
			b.Stamp = b.Stamp.FlipVertical()
		}
		if pressed(keyRotate) {
			b.Stamp = b.Stamp.Rotate()
		}
	}
	s.changeBrush(b)
}

// cellAt returns the cell of layer l under the world position p: cells are
// tileSize apart from the room's corner plus the layer's offset.
func (w *worldView) cellAt(l *worldfile.Layer, p gfx.Vec2) image.Point {
	local := p.Sub(w.pos).Sub(vec(l.Offset))
	return image.Pt(int(math.Floor(float64(local.X/w.tileSize.X))), int(math.Floor(float64(local.Y/w.tileSize.Y))))
}

// roomCells is the cells of layer l that belong to the open room: those
// whose center lies inside the room's rectangle. A cell over a neighbor room
// (drawn dimmed around it) is not painted.
func (w *worldView) roomCells(l *worldfile.Layer) image.Rectangle {
	i := slices.IndexFunc(w.rooms, func(r Room) bool { return r.ID == w.room })
	if i < 0 {
		return image.Rectangle{}
	}
	r, origin := w.rooms[i].Rect(), w.pos.Add(vec(l.Offset))
	// The first cell whose center is at or past the world position p.
	cell := func(p gfx.Vec2) image.Point {
		d := p.Sub(origin)
		return image.Pt(int(math.Ceil(float64(d.X/w.tileSize.X)-0.5)), int(math.Ceil(float64(d.Y/w.tileSize.Y)-0.5)))
	}
	return image.Rectangle{Min: cell(r.Min), Max: cell(r.Max)}
}

// SetPointerInView tells the session whether the pointer is over the view:
// a host whose input device keeps reporting the last cursor position after
// the pointer left (a browser) calls it, so that the brush's preview under
// the cursor goes away. It is true at the start. It is safe to call from
// any goroutine.
func (s *Session) SetPointerInView(in bool) { s.pointerOut.Store(!in) }

// cellRect is the world rectangle of cell c of layer l.
func (w *worldView) cellRect(l *worldfile.Layer, c image.Point) gfx.Rect {
	min := w.pos.Add(vec(l.Offset)).Add(gfx.Vec2{X: float32(c.X) * w.tileSize.X, Y: float32(c.Y) * w.tileSize.Y})
	return gfx.Rect{Min: min, Max: min.Add(w.tileSize)}
}

// endStroke ends the stroke: a pick changes the stamp and a select the
// selection; the cells of any other stroke are reported (commitPatch).
func (s *Session) endStroke() {
	p := &s.paint
	kind := p.stroke
	p.stroke = strokeNone
	l, _, ok := s.world.tileLayer(p.brush.Layer)
	if !ok {
		return
	}
	switch kind {
	case strokePick:
		s.pickStamp(l, dragRect(p.start, p.last, false, false))
	case strokeSelect:
		s.selectAt(l, p.last)
	case strokeMove:
		s.endMove(l)
	case strokeFree, strokeRect, strokeEllipse:
		p.hasLast = kind == strokeFree && p.brush.Tool != PaintFill
		s.commitPatch(l)
		p.seed, p.hover.valid = rand.Uint64(), false
	}
}

// commitPatch reports the cells of the patch: [Tiles] when every painted cell
// lies in the layer's rectangle, else [TileLayerResize] with the rectangle
// grown to hold them (erased cells outside it are dropped, they are empty
// already). Cells that keep their value are left out; a patch that changes
// nothing reports nothing. The patch stays as the preview until the room's
// map has the new text.
func (s *Session) commitPatch(l *worldfile.Layer) {
	p, v := &s.paint, s.world
	c := v.content[l.ID]
	rect := image.Rect(c.CellOrigin.X, c.CellOrigin.Y, c.CellOrigin.X+c.Width, c.CellOrigin.Y+c.Height)
	grown := rect
	var cells []TileCell
	for _, at := range p.patch.order {
		t := p.patch.cells[at]
		if !at.In(rect) {
			if !t.Empty {
				grown = grown.Union(image.Rectangle{Min: at, Max: at.Add(image.Pt(1, 1))})
			}
			continue
		}
		i := (at.Y-rect.Min.Y)*c.Width + (at.X - rect.Min.X)
		if i < len(c.Tiles) && sameTile(l, c.Tiles[i], t) {
			continue
		}
		cells = append(cells, TileCell{Index: i, Tile: t})
	}
	if grown != rect {
		s.emit(v.resized(l, c, rect, grown, &p.patch))
		s.waitPreview()
		return
	}
	if len(cells) == 0 {
		p.patch.clear()
		return
	}
	s.emit(Tiles{Room: v.room, Layer: l.ID, Cells: cells})
	s.waitPreview()
}

// resized is the room's cells c of layer l grown from rect to grown with
// the stroke's cells painted in.
func (w *worldView) resized(l *worldfile.Layer, c worldfile.RoomLayer, rect, grown image.Rectangle, p *tilePatch) TileLayerResize {
	tiles := make([]worldfile.Tile, grown.Dx()*grown.Dy())
	for i := range tiles {
		tiles[i] = worldfile.Tile{Empty: true}
	}
	at := func(c image.Point) int { return (c.Y-grown.Min.Y)*grown.Dx() + (c.X - grown.Min.X) }
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			if i := (y-rect.Min.Y)*c.Width + (x - rect.Min.X); i < len(c.Tiles) {
				tiles[at(image.Pt(x, y))] = c.Tiles[i]
			}
		}
	}
	for _, pc := range p.order {
		if pc.In(grown) {
			tiles[at(pc)] = p.cells[pc]
		}
	}
	return TileLayerResize{Room: w.room, Layer: l.ID, CellOrigin: grown.Min, Width: grown.Dx(), Height: grown.Dy(), Tiles: tiles}
}

// sameTile reports whether two cells of layer l have the same value, a
// cell without a set naming the layer's first tileset.
func sameTile(l *worldfile.Layer, a, b worldfile.Tile) bool {
	if a.Empty || b.Empty {
		return a.Empty == b.Empty
	}
	return a.ID == b.ID && a.Flip == b.Flip && l.TilesetOf(a) == l.TilesetOf(b)
}

// waitPreview keeps the stroke's preview until the room's map reloads.
func (s *Session) waitPreview() {
	p := &s.paint
	p.waiting, p.waitVersion = true, 0
	if h, ok := s.openRoomMap(); ok {
		p.waitVersion = s.e.Stores().Maps().Generic().Version(mapAsset(h))
	}
}

// updatePreview drops the preview of a finished stroke once the room's map
// reloaded (its version changed).
func (s *Session) updatePreview() {
	p := &s.paint
	if !p.waiting {
		return
	}
	h, ok := s.openRoomMap()
	if !ok || s.e.Stores().Maps().Generic().Version(mapAsset(h)) != p.waitVersion {
		p.waiting = false
		p.patch.clear()
	}
}

// openRoomMap returns the open room's spawned map.
func (s *Session) openRoomMap() (tilemap.MapHandle, bool) {
	rm := s.spawnedOpenRoom()
	if rm == nil {
		return tilemap.MapHandle{}, false
	}
	return rm.Map().Handle, true
}

// paintedCells returns the stroke's cells in paint order, for tests.
func (s *Session) paintedCells() []image.Point { return slices.Clone(s.paint.patch.order) }
