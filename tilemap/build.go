package tilemap

import (
	"errors"
	"fmt"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/xmath"
)

// mapSpec is the neutral input of [buildMap]: everything a Map is made of,
// whatever file format it came from. The Tiled adapter fills one from a
// tiled.Map; a second format fills it the same way.
type mapSpec struct {
	tileW, tileH   int
	renderOrder    RenderOrder
	parallaxOrigin gfx.Vec2
	tilesets       []specTileset
	// layers are the drawable layers, bottom to top, with effective values.
	// Their cells hold map-wide tile ids.
	layers []Layer
	// bounds is the map's rectangle in map pixels.
	bounds gfx.Rect
	// placeholderSize is the size of the sprite placeholder, which
	// Placeholder tiles are scaled from to fill one cell. Zero (a spec that
	// has no stores) draws it at its own size.
	placeholderSize gfx.Vec2
}

// specTileset is one tileset of a [mapSpec].
type specTileset struct {
	// first is the map-wide tile id of tiles[0]. Tilesets must not overlap.
	first uint32
	name  string
	// handle is the external tileset, zero for an embedded one.
	handle TilesetHandle
	// tiles is indexed by local tile id; entries that are no tile (a zero
	// Sprite and not a Placeholder) are missing tiles.
	tiles []Tile
	// gridScale scales the tiles to the map's cell size (tilerendersize
	// "grid").
	gridScale bool
}

// buildMap makes the Map of spec: the tile table, the overhang, and a check
// that every cell is a tile of some tileset. All problems are reported at
// once. Layers are used, not copied.
func buildMap(spec mapSpec) (Map, error) {
	m := Map{
		TileW: spec.tileW, TileH: spec.tileH,
		RenderOrder:    spec.renderOrder,
		ParallaxOrigin: spec.parallaxOrigin,
		Layers:         spec.layers,
		bounds:         spec.bounds,
	}
	if err := m.buildTiles(spec.tilesets, spec.placeholderSize); err != nil {
		return Map{}, err
	}
	if err := m.checkCells(); err != nil {
		return Map{}, err
	}
	return m, nil
}

// buildTiles fills m.Tilesets, the tile table and the overhang.
func (m *Map) buildTiles(sets []specTileset, placeholderSize gfx.Vec2) error {
	m.Tilesets = make([]MapTileset, len(sets))
	n := uint32(1)
	for i, ts := range sets {
		m.Tilesets[i] = MapTileset{First: ts.first, Tileset: ts.handle, Name: ts.name}
		n = max(n, ts.first+uint32(len(ts.tiles)))
	}
	var errs []error
	for i := 1; i < len(sets); i++ {
		if end := sets[i-1].first + uint32(len(sets[i-1].tiles)); end > sets[i].first {
			errs = append(errs, fmt.Errorf("tileset %q (first tile %d) overlaps tileset %q (first tile %d)",
				sets[i-1].name, sets[i-1].first, sets[i].name, sets[i].first))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}

	cell := gfx.Vec2{X: float32(m.TileW), Y: float32(m.TileH)}
	m.tiles = make([]Tile, n)
	for _, ts := range sets {
		// Copying a Tile shares its slices with the tileset; both are
		// read-only.
		copy(m.tiles[ts.first:], ts.tiles)
		for id := ts.first; id < ts.first+uint32(len(ts.tiles)); id++ {
			t := &m.tiles[id]
			if t.Placeholder {
				fitCell(t, cell, placeholderSize)
				continue
			}
			if t.Sprite.IsZero() {
				continue
			}
			if ts.gridScale && t.Size.X > 0 && t.Size.Y > 0 {
				t.Scale = gfx.Vec2{X: cell.X / t.Size.X, Y: cell.Y / t.Size.Y}
			}
			m.overhang = max(m.overhang, tileOverhang(t, cell))
		}
	}
	return nil
}

// fitCell sizes the placeholder tile t to one map cell: the placeholder sprite
// of size ph scaled to the cell, or at its own size (scale 1) when ph is
// unknown. It stays inside its cell, so it adds no overhang.
func fitCell(t *Tile, cell, ph gfx.Vec2) {
	t.Size, t.Scale, t.Offset = cell, gfx.Vec2{X: 1, Y: 1}, gfx.Vec2{}
	if ph.X > 0 && ph.Y > 0 {
		t.Size = ph
		t.Scale = gfx.Vec2{X: cell.X / ph.X, Y: cell.Y / ph.Y}
	}
}

// tileOverhang is how far tile t can reach outside its cell, in any
// direction and with any flip: the drawn extent beyond the smaller cell side
// plus the tile offset. It is conservative, for culling.
func tileOverhang(t *Tile, cell gfx.Vec2) float32 {
	w, h := t.Size.X*t.Scale.X, t.Size.Y*t.Scale.Y
	reach := max(w, h) - min(cell.X, cell.Y)
	return max(reach, 0) + max(xmath.Abs(t.Offset.X), xmath.Abs(t.Offset.Y))
}

// maxBadCells is how many bad cells of one layer are reported one by one;
// the rest are summarized in one line, so that a broken file does not
// produce thousands of lines.
const maxBadCells = 10

// checkCells reports every cell whose tile id is not a tile of the map.
func (m *Map) checkCells() error {
	var errs []error
	for i := range m.Layers {
		l := &m.Layers[i]
		if l.Kind != Tiles {
			continue
		}
		bad := 0
		for j, c := range l.Cells {
			id := c.Tile()
			if id == 0 {
				continue
			}
			if _, ok := m.Tile(id); ok {
				continue
			}
			bad++
			if bad <= maxBadCells {
				errs = append(errs, fmt.Errorf("layer %q: cell (%d,%d): tile %d is not a tile of any tileset",
					l.Name, l.Origin.X+j%l.W, l.Origin.Y+j/l.W, id))
			}
		}
		if bad > maxBadCells {
			errs = append(errs, fmt.Errorf("layer %q: %d more cells with bad tiles", l.Name, bad-maxBadCells))
		}
	}
	return errors.Join(errs...)
}
