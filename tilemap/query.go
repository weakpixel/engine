package tilemap

import (
	"math"

	"github.com/weakpixel/engine/gfx"
)

// This file is the read-only data API of a Map, for game code: layers,
// tiles and cells. Nothing here allocates except the iterators'
// closures.

// LayerByName returns the first layer in draw order called name.
func (m *Map) LayerByName(name string) (*Layer, bool) {
	for i := range m.Layers {
		if m.Layers[i].Name == name {
			return &m.Layers[i], true
		}
	}
	return nil, false
}

// Tile returns the tile of a tile id (flip bits are ignored). ok is false
// for 0 and for ids that are not a tile of the map's tilesets.
func (m *Map) Tile(id uint32) (*Tile, bool) {
	id &= uint32(cellTileMask)
	if id == 0 || id >= uint32(len(m.tiles)) || m.tiles[id].Sprite.IsZero() {
		return nil, false
	}
	return &m.tiles[id], true
}

// Cell returns the tile of cell (cx, cy) of tile layer l, in map cells
// (negative cells exist in infinite maps). id is 0 for an empty cell. ok is
// false if l is not a tile layer or the cell is outside its grid.
func (m *Map) Cell(l *Layer, cx, cy int) (id uint32, flip Flip, ok bool) {
	if l.Kind != Tiles {
		return 0, 0, false
	}
	x, y := cx-l.Origin.X, cy-l.Origin.Y
	if x < 0 || y < 0 || x >= l.W || y >= l.H {
		return 0, 0, false
	}
	c := l.Cells[y*l.W+x]
	return c.Tile(), c.Flip(), true
}

// CellAt is [Map.Cell] for a position in map pixels, the space objects are
// in (subtract the map's world position first). The layer's Offset is taken
// into account; parallax is not.
func (m *Map) CellAt(l *Layer, pos gfx.Vec2) (id uint32, flip Flip, ok bool) {
	p := pos.Sub(l.Offset)
	cx := int(math.Floor(float64(p.X) / float64(m.TileW)))
	cy := int(math.Floor(float64(p.Y) / float64(m.TileH)))
	return m.Cell(l, cx, cy)
}

// Bounds returns the map's rectangle in map pixels (add the map's world
// position to place it in the world). The builder sets it: a finite Tiled map
// is (0,0) to (Width*TileW, Height*TileH); an infinite one is the union of its
// tile layers' cells, which may start at negative coordinates. Layer offsets
// and tiles taller than their cell are not included. Use it, for example, for
// camera.Rig.Bounds.
func (m *Map) Bounds() gfx.Rect { return m.bounds }

// LayerIndex returns the index in m.Layers of l, a pointer into m.Layers
// (as LayerFor receives it), and -1 for any other pointer. It scans the
// layers.
func (m *Map) LayerIndex(l *Layer) int {
	for i := range m.Layers {
		if &m.Layers[i] == l {
			return i
		}
	}
	return -1
}
