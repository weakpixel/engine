package editor

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// This file draws what the tile brush does before the document has it: the
// stroke in progress or just ended, and what a click would paint.

// eraseColor fills erased cells in the preview.
var eraseColor = color.RGBA{R: 120, G: 20, B: 20, A: 120}

// paintColor stands in for the tiles of a preview with more than
// maxPreviewTiles cells.
var paintColor = color.RGBA{R: 40, G: 90, B: 160, A: 160}

// pickColor outlines the cells the right button takes.
var pickColor = color.RGBA{R: 255, G: 210, B: 60, A: 255}

// maxPreviewTiles is how many cells of a preview draw their tile. A larger
// preview, such as a fill of a big room, is tinted in runs, so it costs a few
// draws per row instead of one per cell.
const maxPreviewTiles = 4096

// drawPaint draws the stroke: each painted cell's tile (from the room's map
// tile table) over the map, a tint over erased cells, and the outline of a
// shape, of the tiles being picked and of the selected cells.
func (s *Session) drawPaint(screen ebiten.FinalScreen) {
	p := &s.paint
	if s.world == nil {
		return
	}
	l, _, ok := s.world.tileLayer(p.brush.Layer)
	if !ok {
		return
	}
	s.drawPatch(screen, l, &p.patch, 1)
	s.drawTileSelection(screen, l)
	switch p.stroke {
	case strokePick:
		s.strokeRect(screen, s.windowRect(s.world.cellsRect(l, p.strokeRect())), pickColor)
	case strokeRect, strokeEllipse, strokeSelect:
		s.strokeRect(screen, s.windowRect(s.world.cellsRect(l, p.strokeRect())), hoverColor)
	}
}

// drawPatch draws the cells of patch that are in view, at opacity alpha.
func (s *Session) drawPatch(screen ebiten.FinalScreen, l *worldfile.Layer, patch *tilePatch, alpha float32) {
	if len(patch.order) == 0 {
		return
	}
	view := s.cellsInView(l)
	if len(patch.order) > maxPreviewTiles {
		s.drawPatchRuns(screen, l, patch, view)
		return
	}
	for _, c := range patch.order {
		if !c.In(view) {
			continue
		}
		t, r := patch.cells[c], s.windowRect(s.world.cellRect(l, c))
		if t.Empty {
			s.fillRect(screen, r.Min.X, r.Min.Y, r.Max.X-r.Min.X, r.Max.Y-r.Min.Y, eraseColor)
		} else if img := s.tileImage(l, t); img != nil {
			s.drawTile(screen, img, r, t.Flip, alpha)
		}
	}
}

// drawPatchRuns tints the cells of patch in view, a run of neighbors in a
// row at once.
func (s *Session) drawPatchRuns(screen ebiten.FinalScreen, l *worldfile.Layer, patch *tilePatch, view image.Rectangle) {
	view = view.Intersect(s.world.roomCells(l))
	tint := paintColor
	if patch.cells[patch.order[0]].Empty {
		tint = eraseColor // only a move has both, and it erases first
	}
	for y := view.Min.Y; y < view.Max.Y; y++ {
		painted := func(x int) bool {
			_, ok := patch.cells[image.Pt(x, y)]
			return ok
		}
		for from, to := range runs(view.Min.X, view.Max.X, painted) {
			r := s.windowRect(s.world.cellsRect(l, image.Rect(from, y, to, y+1)))
			s.fillRect(screen, r.Min.X, r.Min.Y, r.Max.X-r.Min.X, r.Max.Y-r.Min.Y, tint)
		}
	}
}

// cellsInView is the cells of layer l that the view shows, also in part.
func (s *Session) cellsInView(l *worldfile.Layer) image.Rectangle {
	size := s.screenSize()
	cam := s.e.Camera()
	r := normRect(cam.ScreenToWorld(gfx.Vec2{}, size), cam.ScreenToWorld(gfx.Vec2{X: float32(size.X), Y: float32(size.Y)}, size))
	return image.Rectangle{Min: s.world.cellAt(l, r.Min), Max: s.world.cellAt(l, r.Max).Add(image.Pt(1, 1))}
}

// cellsRect is the world rectangle of the cells r of layer l.
func (w *worldView) cellsRect(l *worldfile.Layer, r image.Rectangle) gfx.Rect {
	return gfx.Rect{Min: w.cellRect(l, r.Min).Min, Max: w.cellRect(l, r.Max).Min}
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

// hoverState is what a click at a cell would paint. It is kept while its key
// is the same, because a fill looks at the whole room.
type hoverState struct {
	key   hoverKey
	valid bool
	patch tilePatch
}

// hoverKey is what the preview under the cursor depends on, besides the
// brush (a new brush starts with an empty hoverState).
type hoverKey struct {
	cell    image.Point
	line    bool
	area    bool // Shift, which fills the whole selection
	drag    bool
	content uint32
}

// updateHover brings the preview for the cursor at cell c up to date and
// returns it with the cells to outline.
func (s *Session) updateHover(l *worldfile.Layer, c image.Point) (*tilePatch, image.Rectangle) {
	p, h := &s.paint, &s.paint.hover
	free := p.brush.Tool == PaintTiles || p.brush.Tool == PaintErase
	drag := p.stroke == strokeFree
	key := hoverKey{cell: c, line: free && !drag && s.shift && p.hasLast, area: s.shift && p.brush.Tool == PaintFill, drag: drag, content: s.world.contentVersion}
	outline := image.Rectangle{Min: c, Max: c.Add(image.Pt(1, 1))}
	if p.brush.Tool == PaintTiles && !p.brush.Random && !drag && !key.line {
		at := s.stampOrigin(c)
		outline = image.Rectangle{Min: at, Max: at.Add(image.Pt(p.brush.Stamp.Width, p.brush.Stamp.Height))}
	}
	if h.valid && h.key == key {
		return &h.patch, outline
	}
	if _, inside := h.patch.cells[c]; inside && h.valid && p.brush.Tool == PaintFill && h.key.area == key.area && h.key.content == key.content {
		return &h.patch, outline // still the same area
	}
	h.key, h.valid = key, true
	h.patch.clear()
	switch {
	case p.brush.Tool.selects():
		// A click changes no tile.
	case p.brush.Tool == PaintFill:
		s.fillArea(&h.patch, l, c)
	case !free:
		s.stampCells(&h.patch, rectCells(outline, s.world.roomCells(l)), c)
	case key.line:
		s.paintLine(&h.patch, l, p.anchor, p.last, c)
	case drag:
		s.paintLine(&h.patch, l, p.anchor, c, c)
	default:
		s.paintLine(&h.patch, l, s.stampOrigin(c), c, c)
	}
	return &h.patch, outline
}

// drawBrushHover shows what a click would paint, and outlines the stamp or
// the cell under the cursor. Nothing shows while Space pans, while a shape
// or a pick is dragged, while the pointer is outside the view, or over a cell
// outside the open room.
func (s *Session) drawBrushHover(screen ebiten.FinalScreen) {
	if !s.painting() || s.space || s.pointerOut.Load() || (s.paint.stroke != strokeNone && s.paint.stroke != strokeFree) {
		return
	}
	l, _, ok := s.world.tileLayer(s.paint.brush.Layer)
	if !ok {
		return
	}
	c := s.world.cellAt(l, s.e.Camera().ScreenToWorld(s.mouse.pos, s.screenSize()))
	if !c.In(s.world.roomCells(l)) {
		return
	}
	patch, outline := s.updateHover(l, c)
	s.drawPatch(screen, l, patch, hoverAlpha)
	s.strokeRect(screen, s.windowRect(s.world.cellsRect(l, outline)), hoverColor)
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
