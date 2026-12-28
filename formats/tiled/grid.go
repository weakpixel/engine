package tiled

import "fmt"

// Grid is how a single-image tileset cuts its image into tiles, in pixels.
type Grid struct {
	TileWidth, TileHeight int
	// Margin is the border around the grid, Spacing the gap between tiles.
	Margin, Spacing int
}

// Grid returns the tileset's grid. It means nothing for a collection.
func (ts *Tileset) Grid() Grid {
	return Grid{TileWidth: ts.TileWidth, TileHeight: ts.TileHeight, Margin: ts.Margin, Spacing: ts.Spacing}
}

// Count returns how many whole tiles an image of w by h pixels holds, as
// Tiled counts them. The margin counts at the left and top only, so an image
// may leave it out at the right and bottom. A tile size that is not positive,
// a negative margin or spacing, and an image without room for one tile are
// errors.
func (g Grid) Count(w, h int) (columns, rows int, err error) {
	if g.TileWidth <= 0 || g.TileHeight <= 0 {
		return 0, 0, fmt.Errorf("the tile size must be positive, got %dx%d", g.TileWidth, g.TileHeight)
	}
	if g.Margin < 0 || g.Spacing < 0 {
		return 0, 0, fmt.Errorf("margin and spacing must not be negative, got %d and %d", g.Margin, g.Spacing)
	}
	columns = max(0, (w-g.Margin+g.Spacing)/(g.TileWidth+g.Spacing))
	rows = max(0, (h-g.Margin+g.Spacing)/(g.TileHeight+g.Spacing))
	if columns == 0 || rows == 0 {
		return 0, 0, fmt.Errorf("no tile of %dx%d fits in the image of %dx%d with margin %d", g.TileWidth, g.TileHeight, w, h, g.Margin)
	}
	return columns, rows, nil
}
