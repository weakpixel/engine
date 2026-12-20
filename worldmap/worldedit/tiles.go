package worldedit

import (
	"fmt"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// TileCell is one painted cell: the index into the room's tiles of the
// layer (row by row) and its new value.
type TileCell struct {
	Index int
	Tile  worldfile.Tile
}

// SetTiles writes each cell's value at tiles[Index] of the room's content of
// the tile layer. Every index must be inside the content's rectangle, and a
// cell's Set must be one of the layer's tilesets ("" or the first tileset
// is written without a set).
func SetTiles(doc []byte, room, layer string, cells []TileCell) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	r, ri, err := w.decoded(room)
	if err != nil {
		return nil, err
	}
	l, err := w.layerOf(layer, worldfile.KindTiles)
	if err != nil {
		return nil, err
	}
	c := r.Layers[layer]
	next := doc
	for _, cell := range cells {
		if cell.Index < 0 || cell.Index >= len(c.Tiles) {
			return nil, fmt.Errorf("worldedit: cell %d is outside layer %q of room %q (%d cells)", cell.Index, layer, room, len(c.Tiles))
		}
		if next, err = set(next, shortTile(l, cell.Tile), "rooms", ri, "layers", layer, "tiles", cell.Index); err != nil {
			return done(nil, err)
		}
	}
	return done(next, nil)
}

// ResizeTileLayer replaces the cellOrigin, width, height and tiles of the
// room's content of the tile layer, as a paint stroke that reaches past its
// rectangle does; a room without content of the layer gets it. tiles holds
// width*height cells, row by row.
func ResizeTileLayer(doc []byte, room, layer string, cellOrigin worldfile.Point, width, height int, tiles []worldfile.Tile) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	_, ri, err := w.decoded(room)
	if err != nil {
		return nil, err
	}
	l, err := w.layerOf(layer, worldfile.KindTiles)
	if err != nil {
		return nil, err
	}
	if len(tiles) != width*height {
		return nil, fmt.Errorf("worldedit: %d tiles for a %dx%d layer", len(tiles), width, height)
	}
	short := make([]worldfile.Tile, len(tiles))
	for i, t := range tiles {
		short[i] = shortTile(l, t)
	}
	content := worldfile.RoomLayer{CellOrigin: cellOrigin, Width: width, Height: height, Tiles: short}
	return done(set(doc, content, "rooms", ri, "layers", layer))
}

// shortTile returns t without its set when the set is the layer's first
// tileset, which a cell names by leaving the set out.
func shortTile(l *worldfile.Layer, t worldfile.Tile) worldfile.Tile {
	if len(l.Tilesets) > 0 && t.Set == l.Tilesets[0] {
		t.Set = ""
	}
	return t
}
