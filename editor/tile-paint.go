package editor

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/tilemap"
	"github.com/weakpixel/engine/worldmap/worldedit"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// This file is tile painting in a world's room view: with a [Brush] set,
// the left button paints (or erases) the cell under the cursor of one tile
// layer of the open room. The viewport shows the stroke at once (a local
// preview over the map); the document changes only when the stroke ends,
// as one [Tiles] event, or one [TileLayerResize] when the stroke reached
// past the layer's rectangle. The text stays the result: the host writes
// it, sends it back, and the room's map reloads from it.

// PaintTool is what the left button does to tiles.
type PaintTool uint8

const (
	// PaintOff leaves the left button to selecting and dragging objects.
	PaintOff PaintTool = iota
	// PaintTiles paints the brush's tile.
	PaintTiles
	// PaintErase empties cells.
	PaintErase
)

// String returns the tool's name in the protocol: "off", "paint" or
// "erase".
func (t PaintTool) String() string {
	switch t {
	case PaintOff:
		return "off"
	case PaintTiles:
		return "paint"
	case PaintErase:
		return "erase"
	}
	return fmt.Sprintf("PaintTool(%d)", uint8(t))
}

// ParsePaintTool returns the tool named s ("off", "paint" or "erase").
func ParsePaintTool(s string) (PaintTool, error) {
	for _, t := range []PaintTool{PaintOff, PaintTiles, PaintErase} {
		if t.String() == s {
			return t, nil
		}
	}
	return 0, fmt.Errorf("editor: unknown paint tool %q (want off, paint or erase)", s)
}

// Brush is the tile painting state of a room view.
type Brush struct {
	Tool PaintTool
	// Layer is the id of the painted tile layer of the world.
	Layer string
	// Set is the tileset the brush paints from, one of the layer's
	// tilesets; "" is the layer's first.
	Set string
	// Tile is the tile id in that tileset and Flip its flips. Holding
	// Shift adds a horizontal flip and Alt a vertical one, per cell.
	Tile int
	Flip worldfile.Flip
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

// paintState is the stroke in progress and the preview of the last one.
type paintState struct {
	brush Brush
	// active is set while the left button paints; cells are the painted
	// cells (layer cell coordinates) with their values, in paint order.
	active bool
	cells  map[image.Point]worldfile.Tile
	order  []image.Point
	// waitVersion is the room map's version when the stroke ended: the
	// preview shows until the map reloads with the new text.
	waitVersion uint32
	waiting     bool
}

// SetBrush sets the brush of the room view. [PaintOff] always works; a
// paint or erase brush is an error outside a room view, for a layer that is
// not a tile layer of the world, a set that is not one of its tilesets, or a
// negative tile. A paint or erase brush is also refused while an objects
// layer is selected. A stroke in progress is dropped.
func (s *Session) SetBrush(b Brush) error {
	if b.Tool > PaintErase {
		return fmt.Errorf("editor: unknown paint tool %d", uint8(b.Tool))
	}
	if b.Tool != PaintOff {
		v := s.world
		if v == nil || v.room == "" {
			return fmt.Errorf("editor: SetBrush: no room is open")
		}
		if band := s.Band(); band != "" {
			return fmt.Errorf("editor: SetBrush: objects layer %q is selected", band)
		}
		l, _, ok := v.tileLayer(b.Layer)
		if !ok {
			return fmt.Errorf("editor: SetBrush: the world has no tile layer %q", b.Layer)
		}
		if b.Set != "" && !slices.Contains(l.Tilesets, b.Set) {
			return fmt.Errorf("editor: SetBrush: tileset %q is not one of layer %q's tilesets", b.Set, b.Layer)
		}
		if b.Tile < 0 {
			return fmt.Errorf("editor: SetBrush: tile %d is negative", b.Tile)
		}
	}
	s.endDrag()
	s.paint = paintState{brush: b}
	return nil
}

// Brush returns the brush ([Session.SetBrush]).
func (s *Session) Brush() Brush { return s.paint.brush }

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

// handlePaint applies one tick of the left button with a brush: it paints
// the cell under the cursor (world position world) while the button is
// down and ends the stroke when it is released.
func (s *Session) handlePaint(m *input.MouseFrame, world gfx.Vec2) {
	p := &s.paint
	if !m.Down(input.MouseLeft) {
		if p.active {
			s.endStroke()
		}
		return
	}
	l, _, ok := s.world.tileLayer(p.brush.Layer)
	if !ok {
		return
	}
	if !p.active {
		p.active, p.cells, p.order, p.waiting = true, map[image.Point]worldfile.Tile{}, nil, false
	}
	c := s.world.cellAt(l, world)
	if !s.world.cellInRoom(l, c) {
		// The neighbors around the open room are shown, not edited.
		return
	}
	t := s.brushTile()
	if _, seen := p.cells[c]; !seen {
		p.order = append(p.order, c)
	}
	p.cells[c] = t
}

// brushTile is the value a cell painted now gets: the brush's tile with its
// flips plus the held Shift (horizontal) and Alt (vertical), or an empty
// cell for the eraser.
func (s *Session) brushTile() worldfile.Tile {
	b := s.paint.brush
	if b.Tool != PaintTiles {
		return worldfile.Tile{Empty: true}
	}
	t := worldfile.Tile{Set: b.Set, ID: b.Tile, Flip: b.Flip}
	if s.shift {
		t.Flip ^= worldfile.FlipHorizontal
	}
	if s.alt {
		t.Flip ^= worldfile.FlipVertical
	}
	return t
}

// BrushFlip reports that the session changed the paint brush's flips by
// itself, from a flip key in the viewport ([Session.SetBrush] emits
// nothing): the shell shows Flip as the brush's flips and sends them with
// its next brush.
type BrushFlip struct {
	Flip worldfile.Flip
}

func (BrushFlip) event() {}

// The flip keys of a paint brush in the room view. Ctrl or Meta held leaves
// them to the host (copy, cut and paste).
const (
	keyFlipH  = input.KeyX // flips the brush's tile horizontally
	keyFlipV  = input.KeyV // flips it vertically
	keyRotate = input.KeyC // turns it 90° clockwise
)

// handleFlipKeys flips or turns the paint brush's tile for a flip key
// pressed this tick (keys is this tick's keyboard, prev the last's) and
// reports the new flips as a [BrushFlip].
func (s *Session) handleFlipKeys(keys, prev *input.KeySet) {
	if !s.painting() || s.paint.brush.Tool != PaintTiles || s.ctrl {
		return
	}
	pressed := func(k input.Key) bool { return keys.Has(k) && !prev.Has(k) }
	f := s.paint.brush.Flip
	if pressed(keyFlipH) {
		f ^= worldfile.FlipHorizontal
	}
	if pressed(keyFlipV) {
		f ^= worldfile.FlipVertical
	}
	if pressed(keyRotate) {
		f = rotateFlip(f)
	}
	if f == s.paint.brush.Flip {
		return
	}
	s.paint.brush.Flip = f
	s.emit(BrushFlip{Flip: f})
}

// rotateFlip returns the flips that draw a tile drawn with f turned 90°
// clockwise. A tile's flips are the matrix V·H·D (diagonal first, as the
// map draws them), a signed permutation; turning it clockwise on screen (y
// down) is H·D, the map (x, y) → (-y, x). The product is read back as
// flips: with no swap of the axes it is diag(sx, sy) (no diagonal flip),
// with one it is diag(sx, sy)·D = [0 sx; sy 0].
func rotateFlip(f worldfile.Flip) worldfile.Flip {
	sx, sy := float32(1), float32(1)
	if f&worldfile.FlipHorizontal != 0 {
		sx = -1
	}
	if f&worldfile.FlipVertical != 0 {
		sy = -1
	}
	// m = diag(sx, sy) · (D when diagonal), rows [a b; c d].
	a, b, c, d := sx, float32(0), float32(0), sy
	if f&worldfile.FlipDiagonal != 0 {
		a, b, c, d = 0, sx, sy, 0
	}
	// r = [0 -1; 1 0] · m.
	a, b, c, d = -c, -d, a, b
	var out worldfile.Flip
	if b == 0 {
		// diag(a, d)
		if a < 0 {
			out |= worldfile.FlipHorizontal
		}
		if d < 0 {
			out |= worldfile.FlipVertical
		}
		return out
	}
	// [0 b; c 0] = diag(b, c)·D
	out |= worldfile.FlipDiagonal
	if b < 0 {
		out |= worldfile.FlipHorizontal
	}
	if c < 0 {
		out |= worldfile.FlipVertical
	}
	return out
}

// cellAt returns the cell of layer l under the world position p: cells are
// tileSize apart from the room's corner plus the layer's offset.
func (w *worldView) cellAt(l *worldfile.Layer, p gfx.Vec2) image.Point {
	local := p.Sub(w.pos).Sub(vec(l.Offset))
	return image.Pt(int(math.Floor(float64(local.X/w.tileSize.X))), int(math.Floor(float64(local.Y/w.tileSize.Y))))
}

// cellInRoom reports whether cell c of layer l belongs to the open room:
// its center lies inside the room's rectangle. A cell over a neighbor room
// (drawn dimmed around it) is not painted.
func (w *worldView) cellInRoom(l *worldfile.Layer, c image.Point) bool {
	i := slices.IndexFunc(w.rooms, func(r Room) bool { return r.ID == w.room })
	if i < 0 {
		return false
	}
	r, cr := w.rooms[i].Rect(), w.cellRect(l, c)
	p := cr.Min.Add(cr.Max).Mul(0.5)
	return p.X >= r.Min.X && p.X < r.Max.X && p.Y >= r.Min.Y && p.Y < r.Max.Y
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

// endStroke reports the stroke: [Tiles] when every painted cell lies in the
// layer's rectangle, else [TileLayerResize] with the rectangle grown to
// hold them (erased cells outside it are dropped, they are empty already).
// Cells that keep their value are left out; a stroke that changes nothing
// reports nothing.
func (s *Session) endStroke() {
	p := &s.paint
	p.active = false
	v := s.world
	l, c, ok := v.tileLayer(p.brush.Layer)
	if !ok {
		return
	}
	rect := image.Rect(c.CellOrigin.X, c.CellOrigin.Y, c.CellOrigin.X+c.Width, c.CellOrigin.Y+c.Height)
	grown := rect
	var cells []TileCell
	for _, at := range p.order {
		t := p.cells[at]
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
		s.emit(v.resized(l, c, rect, grown, p))
		s.waitPreview()
		return
	}
	if len(cells) == 0 {
		p.cells, p.order = nil, nil
		return
	}
	s.emit(Tiles{Room: v.room, Layer: l.ID, Cells: cells})
	s.waitPreview()
}

// resized is the room's cells c of layer l grown from rect to grown with
// the stroke's cells painted in.
func (w *worldView) resized(l *worldfile.Layer, c worldfile.RoomLayer, rect, grown image.Rectangle, p *paintState) TileLayerResize {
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
		p.waiting, p.cells, p.order = false, nil, nil
	}
}

// openRoomMap returns the open room's spawned map.
func (s *Session) openRoomMap() (tilemap.MapHandle, bool) {
	v := s.world
	if v == nil || v.room == "" {
		return tilemap.MapHandle{}, false
	}
	m := v.maps[v.room]
	if m == nil || len(m.level.Maps()) == 0 {
		return tilemap.MapHandle{}, false
	}
	return m.level.Maps()[0].Map, true
}

// eraseColor fills erased cells in the preview.
var eraseColor = color.RGBA{R: 120, G: 20, B: 20, A: 120}

// drawPaint draws the stroke's preview: each painted cell's tile (from the
// room's map tile table) over the map, and a tint over erased cells.
func (s *Session) drawPaint(screen ebiten.FinalScreen) {
	p := &s.paint
	if len(p.order) == 0 || s.world == nil {
		return
	}
	l, _, ok := s.world.tileLayer(p.brush.Layer)
	if !ok {
		return
	}
	for _, c := range p.order {
		t := p.cells[c]
		r := s.windowRect(s.world.cellRect(l, c))
		if t.Empty {
			s.fillRect(screen, r.Min.X, r.Min.Y, r.Max.X-r.Min.X, r.Max.Y-r.Min.Y, eraseColor)
			continue
		}
		if img := s.tileImage(l, t); img != nil {
			s.drawTile(screen, img, r, t.Flip, 1)
		}
	}
}

// tileImage returns the picture of tile t of layer l, from the open room's
// map tile table, or nil when the map, the tileset or the tile is not
// loaded.
func (s *Session) tileImage(l *worldfile.Layer, t worldfile.Tile) *ebiten.Image {
	h, ok := s.openRoomMap()
	if !ok {
		return nil
	}
	m := s.e.Stores().Maps().Get(h)
	if m == nil {
		return nil
	}
	i, ok := s.world.tilesetIndex(l.TilesetOf(t))
	if !ok || i >= len(m.Tilesets) || m.Tilesets[i].First == 0 {
		return nil
	}
	tile, ok := m.Tile(m.Tilesets[i].First + uint32(t.ID))
	if !ok {
		return nil
	}
	sp := s.e.Stores().Sprites().Get(tile.Sprite)
	if sp == nil {
		return nil
	}
	return sp.Image
}

// hoverAlpha is the opacity of the brush's tile under the cursor: solid
// enough to judge it against its neighbors, see-through enough to show what
// it replaces.
const hoverAlpha = 0.75

// hoverColor outlines the cell under the cursor of a brush.
var hoverColor = color.RGBA{R: 255, G: 255, B: 255, A: 200}

// drawBrushHover shows what a click would paint: the brush's tile, with
// its flips and the held Shift and Alt, over the cell under the cursor (a
// tint for the eraser), outlined. Nothing shows while Space pans, while the
// pointer is outside the view, or over a cell outside the open room.
func (s *Session) drawBrushHover(screen ebiten.FinalScreen) {
	if !s.painting() || s.space || s.pointerOut.Load() {
		return
	}
	l, _, ok := s.world.tileLayer(s.paint.brush.Layer)
	if !ok {
		return
	}
	world := s.e.Camera().ScreenToWorld(s.mouse.pos, s.screenSize())
	c := s.world.cellAt(l, world)
	if !s.world.cellInRoom(l, c) {
		return
	}
	r := s.windowRect(s.world.cellRect(l, c))
	t := s.brushTile()
	if t.Empty {
		s.fillRect(screen, r.Min.X, r.Min.Y, r.Max.X-r.Min.X, r.Max.Y-r.Min.Y, eraseColor)
	} else if img := s.tileImage(l, t); img != nil {
		s.drawTile(screen, img, r, t.Flip, hoverAlpha)
	}
	s.strokeRect(screen, r, hoverColor)
}

// drawTile draws img into the window rectangle r with the cell's flips
// (diagonal first, then horizontal and vertical, as the map draws them),
// at opacity alpha.
func (s *Session) drawTile(screen ebiten.FinalScreen, img *ebiten.Image, r gfx.Rect, f worldfile.Flip, alpha float32) {
	b := img.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	var op ebiten.DrawImageOptions
	// Flip around the image's center in its own pixels.
	op.GeoM.Translate(-w/2, -h/2)
	if f&worldfile.FlipDiagonal != 0 {
		op.GeoM.SetElement(0, 0, 0)
		op.GeoM.SetElement(0, 1, 1)
		op.GeoM.SetElement(1, 0, 1)
		op.GeoM.SetElement(1, 1, 0)
		op.GeoM.SetElement(0, 2, -h/2)
		op.GeoM.SetElement(1, 2, -w/2)
		w, h = h, w
	}
	sx, sy := 1.0, 1.0
	if f&worldfile.FlipHorizontal != 0 {
		sx = -1
	}
	if f&worldfile.FlipVertical != 0 {
		sy = -1
	}
	op.GeoM.Scale(sx, sy)
	op.GeoM.Scale(float64(r.Max.X-r.Min.X)/w, float64(r.Max.Y-r.Min.Y)/h)
	op.GeoM.Translate(float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2)
	op.ColorScale.ScaleAlpha(alpha)
	screen.DrawImage(img, &op)
}

// paintedCells returns the stroke's cells in paint order, for tests.
func (s *Session) paintedCells() []image.Point { return slices.Clone(s.paint.order) }
