package tilemap

// Flip is the transformation of a tile in a cell. A tile is transformed by
// applying FlipD (transpose: swap x and y), then FlipH (mirror x), then FlipV
// (mirror y), all about the tile's center.
type Flip uint8

// Flip flags. They are the top three bits of a [Cell], shifted down, so
// decoding a cell is one shift.
const (
	FlipD Flip = 1 << iota
	FlipV
	FlipH
)

// Cell is one cell of a tile layer: a map-wide tile id in the low 28 bits (0
// is an empty cell) and the [Flip] flags in the top three.
//
// The bit layout equals Tiled's global tile IDs, so the Tiled adapter turns a
// GID into a cell with a mask and a tileset remap, but this package defines
// it: nothing outside the adapter reads Tiled's bits.
type Cell uint32

const (
	cellFlipShift      = 29
	cellTileMask  Cell = 1<<28 - 1
)

// MakeCell returns the cell of tile id with flip flags f. Bits of id above 28
// are dropped.
func MakeCell(id uint32, f Flip) Cell {
	return Cell(id)&cellTileMask | Cell(f&(FlipD|FlipV|FlipH))<<cellFlipShift
}

// Tile returns the cell's tile id, 0 for an empty cell. It indexes
// [Map.Tile]'s table.
func (c Cell) Tile() uint32 { return uint32(c & cellTileMask) }

// Flip returns the cell's flip flags.
func (c Cell) Flip() Flip { return Flip(c >> cellFlipShift) }
