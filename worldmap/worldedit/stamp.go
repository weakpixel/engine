package worldedit

import (
	"fmt"
	"slices"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// Stamp is the tiles a tile brush paints: a rectangle of Width by Height
// cells, row by row. An empty cell leaves the room's cell as it is. The
// zero Stamp has no cells. The methods that change a stamp return a new one.
type Stamp struct {
	Width  int              `json:"width"`
	Height int              `json:"height"`
	Cells  []worldfile.Tile `json:"tiles"`
}

// TileStamp returns the stamp of the single tile t.
func TileStamp(t worldfile.Tile) Stamp {
	return Stamp{Width: 1, Height: 1, Cells: []worldfile.Tile{t}}
}

// Equal reports whether both stamps have the same size and cells.
func (st Stamp) Equal(o Stamp) bool {
	return st.Width == o.Width && st.Height == o.Height && slices.Equal(st.Cells, o.Cells)
}

// Validate reports a size that does not match the cells, a negative tile,
// and a tile of a tileset that is not one of layer l's.
func (st Stamp) Validate(l *worldfile.Layer) error {
	if st.Width <= 0 || st.Height <= 0 || len(st.Cells)/st.Width != st.Height || len(st.Cells)%st.Width != 0 {
		return fmt.Errorf("a stamp of %dx%d cells with %d tiles", st.Width, st.Height, len(st.Cells))
	}
	for _, t := range st.Cells {
		if t.Empty {
			continue
		}
		if t.Set != "" && !slices.Contains(l.Tilesets, t.Set) {
			return fmt.Errorf("tileset %q is not one of layer %q's tilesets", t.Set, l.ID)
		}
		if t.ID < 0 {
			return fmt.Errorf("tile %d is negative", t.ID)
		}
	}
	return nil
}

// At returns the cell (x, y) of the plane the stamp covers when it repeats
// in all directions. The stamp must have cells.
func (st Stamp) At(x, y int) worldfile.Tile {
	return st.Cells[floorMod(y, st.Height)*st.Width+floorMod(x, st.Width)]
}

// FlipHorizontal returns the stamp mirrored left to right: the cells trade
// places and each tile is mirrored too.
func (st Stamp) FlipHorizontal() Stamp {
	return st.moved(st.Width, st.Height, func(x, y int) (int, int) { return st.Width - 1 - x, y },
		func(f worldfile.Flip) worldfile.Flip { return f ^ worldfile.FlipHorizontal })
}

// FlipVertical returns the stamp mirrored top to bottom.
func (st Stamp) FlipVertical() Stamp {
	return st.moved(st.Width, st.Height, func(x, y int) (int, int) { return x, st.Height - 1 - y },
		func(f worldfile.Flip) worldfile.Flip { return f ^ worldfile.FlipVertical })
}

// Rotate returns the stamp turned 90° clockwise.
func (st Stamp) Rotate() Stamp {
	return st.moved(st.Height, st.Width, func(x, y int) (int, int) { return st.Height - 1 - y, x }, rotateFlip)
}

// moved returns a stamp of w by h cells with each cell (x, y) at to(x, y)
// and its flips changed by flip.
func (st Stamp) moved(w, h int, to func(x, y int) (int, int), flip func(worldfile.Flip) worldfile.Flip) Stamp {
	out := Stamp{Width: w, Height: h, Cells: make([]worldfile.Tile, len(st.Cells))}
	for i, t := range st.Cells {
		if !t.Empty {
			t.Flip = flip(t.Flip)
		}
		x, y := to(i%st.Width, i/st.Width)
		out.Cells[y*w+x] = t
	}
	return out
}

// floorMod is the remainder of a/b rounded down, from 0 to b-1, for b > 0.
func floorMod(a, b int) int { return ((a % b) + b) % b }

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
