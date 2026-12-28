package worldfile

import (
	"fmt"
	"math"
	"slices"
)

// HasTiles reports whether the world has a tile layer. Then every room sits
// on the tile grid: cells of [File.TileSize] counted from the world's origin.
// A world without one has no tiles to keep on it, and its rooms are free.
func (f *File) HasTiles() bool {
	return slices.ContainsFunc(f.Layers, func(l Layer) bool { return l.Kind == KindTiles })
}

// WholeTiles reports whether both axes of v are whole multiples of the tile
// size.
func (f *File) WholeTiles(v Vec) bool {
	return f.TileSize.X > 0 && f.TileSize.Y > 0 &&
		math.Mod(v.X, float64(f.TileSize.X)) == 0 && math.Mod(v.Y, float64(f.TileSize.Y)) == 0
}

// OffTiles returns an error for every room of a world with a tile layer whose
// position or size is not whole tiles, so that its tiles lie between the cells
// of the other rooms or are cut at its border, and one for an
// "editor.worldGrid" that rooms cannot follow on whole tiles. Each starts with
// the JSON path. Such a world still loads; editors and checks report it.
func (f *File) OffTiles() []error {
	if !f.HasTiles() {
		return nil
	}
	var e errs
	check := func(path string, v Vec) {
		if !f.WholeTiles(v) {
			e.add(path, "%g, %g is not whole tiles of %dx%d", v.X, v.Y, f.TileSize.X, f.TileSize.Y)
		}
	}
	for i, r := range f.Rooms {
		check(roomPath(r.ID, i)+".position", r.Position)
		check(roomPath(r.ID, i)+".size", r.Size)
	}
	// A block that does not decode is reported by who reads it.
	if ed, err := DecodeEditor(f.Editor); err == nil && ed.WorldGrid != nil && ed.WorldGrid.Valid() {
		check("editor.worldGrid.cellSize", ed.WorldGrid.CellSize)
		check("editor.worldGrid.origin", ed.WorldGrid.Origin)
	}
	return e
}

// String returns the axes as "x, y".
func (v Vec) String() string { return fmt.Sprintf("%g, %g", v.X, v.Y) }
