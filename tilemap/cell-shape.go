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

// sameInChunks reports whether the layer, drawn with tint, looks the same in
// chunks as tile by tile. Shaders are left out: what one makes of a chunk
// instead of a tile is the author's choice ([TileLayer.Chunked]).
func (c cellShape) sameInChunks(tint gfx.Color) bool {
	overlaps := c.sideways || c.upright
	switch {
	case c.scaled:
		return false
	case overlaps && c.animated:
		return false // an animated tile would cover the tiles drawn after it
	case c.sideways && c.upright:
		// Tiles draw row by row through the whole layer, chunks one after the
		// other: a tile that reaches into the chunk beside it, in another
		// row, would be covered instead of covering.
		return false
	case overlaps && translucent(tint):
		// Overlapping tiles would fade as one picture inside a chunk, but
		// not across the edge of two.
		return false
	}
	return true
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
