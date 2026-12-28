package atlasfile

import (
	"errors"
	"image"
	"strconv"

	"github.com/weakpixel/engine/formats/tiled"
)

// decodeTiledTileset reads a single-image Tiled tileset (*.tsj, *.tsx) as an
// atlas: the image is cut by tilewidth/tileheight, margin, spacing and
// columns into tilecount frames named by local tile ID ("0", "1", ...), row
// by row.
func decodeTiledTileset(data []byte) (*File, error) {
	ts, err := tiled.DecodeTileset(data)
	if err != nil {
		return nil, err
	}
	if ts.IsCollection() {
		return nil, errors.New("collection tileset has no single image; load it as tilemap.Tileset")
	}
	frames := make([]Frame, ts.TileCount)
	for id := range frames {
		x := ts.Margin + id%ts.Columns*(ts.TileWidth+ts.Spacing)
		y := ts.Margin + id/ts.Columns*(ts.TileHeight+ts.Spacing)
		frames[id] = Frame{
			Name:   strconv.Itoa(id),
			Rect:   image.Rect(x, y, x+ts.TileWidth, y+ts.TileHeight),
			Size:   Point{X: float32(ts.TileWidth), Y: float32(ts.TileHeight)},
			Origin: defaultOrigin,
		}
	}
	return &File{Image: ts.Image, Frames: frames}, nil
}
