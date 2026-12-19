package worldedit

import (
	"fmt"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// TileCell is one painted cell: the index into the layer's tiles (row by
// row) and its new value.
type TileCell struct {
	Index int
	Tile  worldfile.Tile
}

// SetTiles writes each cell's value at tiles[Index] of the room's tile
// layer. Every index must be inside the layer's rectangle.
func SetTiles(doc []byte, room, layer string, cells []TileCell) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	r, ri, err := w.decoded(room)
	if err != nil {
		return nil, err
	}
	li, err := mapLayer(r, layer)
	if err != nil {
		return nil, err
	}
	l := r.MapLayers[li]
	if l.Kind != worldfile.KindTiles {
		return nil, fmt.Errorf("worldedit: map layer %q of room %q is not a tile layer", layer, room)
	}
	next := doc
	for _, c := range cells {
		if c.Index < 0 || c.Index >= len(l.Tiles) {
			return nil, fmt.Errorf("worldedit: cell %d is outside map layer %q (%d cells)", c.Index, layer, len(l.Tiles))
		}
		if next, err = set(next, c.Tile, "rooms", ri, "mapLayers", li, "tiles", c.Index); err != nil {
			return done(nil, err)
		}
	}
	return done(next, nil)
}

// ResizeTileLayer replaces the cellOrigin, width, height and tiles of the
// room's tile layer, as a paint stroke that reaches past the layer's
// rectangle does. tiles holds width*height cells, row by row.
func ResizeTileLayer(doc []byte, room, layer string, cellOrigin worldfile.Point, width, height int, tiles []worldfile.Tile) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	r, ri, err := w.decoded(room)
	if err != nil {
		return nil, err
	}
	li, err := mapLayer(r, layer)
	if err != nil {
		return nil, err
	}
	if r.MapLayers[li].Kind != worldfile.KindTiles {
		return nil, fmt.Errorf("worldedit: map layer %q of room %q is not a tile layer", layer, room)
	}
	if len(tiles) != width*height {
		return nil, fmt.Errorf("worldedit: %d tiles for a %dx%d layer", len(tiles), width, height)
	}
	next := doc
	for _, f := range []struct {
		key string
		v   any
	}{{"cellOrigin", cellOrigin}, {"width", width}, {"height", height}, {"tiles", tiles}} {
		if next, err = set(next, f.v, "rooms", ri, "mapLayers", li, f.key); err != nil {
			return done(nil, err)
		}
	}
	return done(next, nil)
}
