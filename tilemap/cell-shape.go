package tilemap

import "github.com/weakpixel/engine/gfx"

// cellShape is what is special about the tiles a layer's cells use, as far
// as it decides whether the layer's chunks show what its tiles would. It is
// found once, when the map is built.
type cellShape struct {
	// scaled: a tile is drawn at another size than its image (tilerendersize
	// "grid"). A chunk is painted at map size, so a zoomed camera would show
	// fewer pixels of the tile than its image has.
	scaled bool
	// animated: a tile is animated. Animated tiles draw after their chunk.
	animated bool
	// sideways and upright: a tile reaches out of its cell to the left or
	// right, or up or down, so it can overlap the tiles there.
	sideways, upright bool
}

// PerTile is why a layer draws tile by tile although it asks for chunks
// ([Layer.PerTile]). The values are short stable codes, for tools.
type PerTile string

const (
	// PerTileNone: nothing speaks against chunks.
	PerTileNone PerTile = ""
	// PerTileScaled: a tile is scaled to the cell (tilerendersize "grid"),
	// and would lose detail in a zoomed view.
	PerTileScaled PerTile = "scaled"
	// PerTileAnimated: a tile reaches out of its cell, and an animated tile,
	// which draws after its chunk, would cover it.
	PerTileAnimated PerTile = "animated-overlap"
	// PerTileTwoWay: tiles reach out of their cells both sideways and up or
	// down, and would overlap the next chunk in another order.
	PerTileTwoWay PerTile = "two-way-overlap"
	// PerTileTranslucent: a tile reaches out of its cell and the tint is
	// translucent, so overlaps would show the edges of the chunks.
	PerTileTranslucent PerTile = "translucent-overlap"
)

// PerTile returns why the layer, drawn with tint ([TileLayer.Tint]), cannot
// draw in chunks without changing the picture, or [PerTileNone]. It does not
// look at [Layer.Chunked]. Shaders are left out: what one makes of a chunk
// instead of a tile is the author's choice. It is O(1) and allocates nothing.
func (l *Layer) PerTile(tint gfx.Color) PerTile {
	c := l.shape
	overlaps := c.sideways || c.upright
	switch {
	case c.scaled:
		return PerTileScaled
	case overlaps && c.animated:
		return PerTileAnimated
	case c.sideways && c.upright:
		// Tiles draw row by row through the whole layer, chunks one after the
		// other: a tile that reaches into the chunk beside it, in another
		// row, would be covered instead of covering.
		return PerTileTwoWay
	case overlaps && translucent(tint):
		// Overlapping tiles would fade as one picture inside a chunk, but
		// not across the edge of two.
		return PerTileTranslucent
	}
	return PerTileNone
}

// translucent reports whether tint lets through what is below; the zero
// Color is no tint.
func translucent(tint gfx.Color) bool {
	_, _, _, a := tint.Floats()
	return tint != 0 && a < 1
}

// shapeOf looks through the cells of l, which checkCells has checked.
func (m *Map) shapeOf(l *Layer) cellShape {
	var out cellShape
	for _, c := range l.Cells {
		t, ok := m.Tile(c.Tile())
		if !ok || t.Placeholder { // empty, or fits its cell
			continue
		}
		out.scaled = out.scaled || t.Scale != (gfx.Vec2{X: 1, Y: 1})
		out.animated = out.animated || t.AnimTotal > 0
		sideways, upright := m.reachesOut(t, c.Flip())
		out.sideways = out.sideways || sideways
		out.upright = out.upright || upright
	}
	return out
}

// reachesOut reports whether tile t, drawn with flip, covers anything
// outside its cell, on each axis.
func (m *Map) reachesOut(t *Tile, flip Flip) (sideways, upright bool) {
	center, bottom := tilePos(m, t, gfx.Vec2{}, 0, 0)
	w, h := t.Size.X*t.Scale.X, t.Size.Y*t.Scale.Y
	if flip&FlipD != 0 {
		w, h = h, w // turned about its center (orient)
	}
	const eps = 1.0 / 256 // rounding of a scaled tile
	sideways = center.X-w/2 < -eps || center.X+w/2 > float32(m.TileW)+eps
	upright = center.Y-h/2 < -eps || center.Y+h/2 > bottom+eps
	return sideways, upright
}
