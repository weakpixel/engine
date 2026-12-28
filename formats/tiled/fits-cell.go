package tiled

import "fmt"

// FitsCell returns nil when every tile of the tileset fills exactly one map
// cell of w by h pixels, which is what a tile layer of a world needs, else an
// error that says what does not fit: the tile size (of any image, in an image
// collection) or a tileoffset, which moves tiles off their cells. A tileset
// with [Tileset.TileRenderSize] "grid" fits at every size, because its tiles
// are scaled to the cell.
func (ts *Tileset) FitsCell(w, h int) error {
	if ts.TileOffset != (Point{}) {
		return fmt.Errorf("its tileoffset %g, %g moves tiles off their cells", ts.TileOffset.X, ts.TileOffset.Y)
	}
	if ts.TileRenderSize == "grid" {
		return nil
	}
	if !ts.IsCollection() {
		if ts.TileWidth != w || ts.TileHeight != h {
			return fmt.Errorf("its tiles are %dx%d, the world's %dx%d", ts.TileWidth, ts.TileHeight, w, h)
		}
		return nil
	}
	for _, t := range ts.Tiles {
		if t.ImageWidth != w || t.ImageHeight != h {
			return fmt.Errorf("its tile %d is %dx%d, the world's tiles are %dx%d", t.ID, t.ImageWidth, t.ImageHeight, w, h)
		}
	}
	return nil
}
