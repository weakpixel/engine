package tilemap

import (
	"image"

	"github.com/weakpixel/engine/gfx"
)

// Map is the tile map of one room of a native world
// ("forest.world.json#start"): Layers[i] is the room's content of the
// world's i-th tile or image layer (named by its id), Tilesets are the
// world's tilesets in document order, and Bounds is the room's size. Load it
// with [LoadMap] and spawn its layers with [Spawn].
//
// A Map is a self-contained, read-only value. Pointers into it follow the
// rule of asset.Store.Get: valid until the next asset.Server.Update.
type Map struct {
	// TileW and TileH are the cell size in pixels.
	TileW, TileH int
	// Layers are the tile and image layers, bottom to top.
	Layers []Layer
	// Tilesets are the map's tilesets, by First.
	Tilesets []MapTileset

	// tiles is the tile table: tiles[id] for a tile id, so a cell resolves
	// in O(1) without searching the tilesets. tiles[0] is "no tile".
	tiles []Tile
	// overhang is how far any tile of the map can reach outside its cell, in
	// pixels; the extract widens its culling range by it.
	overhang float32
	// bounds is the map's rectangle in map pixels, see [Map.Bounds].
	bounds gfx.Rect
	// digest is that of the world text the map was built from.
	digest uint64
}

// WorldDigest is the [worldfile.File.Digest] of the world text the map was
// built from: a map whose world changed has another one once it reloaded.
func (m *Map) WorldDigest() uint64 { return m.digest }

// MapTileset is a tileset of a [Map].
type MapTileset struct {
	// First is the map-wide tile id of the tileset's local tile 0. Ids of
	// different tilesets do not overlap.
	First   uint32
	Tileset TilesetHandle
	Name    string
}

// LayerKind is the type of a layer.
type LayerKind uint8

// Layer kinds.
const (
	Tiles LayerKind = iota
	Image
)

var layerKindNames = [...]string{"tiles", "image"}

// String returns the lower-case kind name.
func (k LayerKind) String() string {
	if int(k) < len(layerKindNames) {
		return layerKindNames[k]
	}
	return "invalid"
}

// Layer is one layer of a [Map].
type Layer struct {
	Kind LayerKind
	Name string

	// Offset shifts the layer, in pixels.
	Offset gfx.Vec2
	// Opacity is in [0, 1].
	Opacity float32
	// Tint multiplies the layer's colors; zero means none. Opacity is not
	// folded in.
	Tint gfx.Color
	// Parallax is the scroll factor; (1, 1) moves with the camera.
	Parallax gfx.Vec2
	Visible  bool

	// Origin is the cell of Cells[0] (it can be negative), W and H the size
	// of the dense grid Cells, row by row.
	Origin image.Point
	W, H   int
	Cells  []Cell

	// Image is the sprite of an image layer (zero if the layer has none),
	// ImageSize its size in pixels.
	Image            gfx.SpriteHandle
	ImageSize        gfx.Vec2
	RepeatX, RepeatY bool
	// Scroll moves the image by itself, in pixels per second. An axis with a
	// speed always repeats.
	Scroll gfx.Vec2

	// Shader and Params put the layer through a shader; Spawn copies them
	// into the [TileLayer]. The zero Shader draws normally.
	Shader gfx.ShaderHandle
	Params [4]float32

	// Chunked draws a tile layer in pre-rendered chunks; Spawn copies it
	// into the [TileLayer]. Set unless the world's layer turns it off.
	Chunked bool

	// DataOnly marks a layer that is never spawned or drawn: a room map
	// layer without a draw layer, kept for queries and collision grids
	// (invisible collision terrain). [Spawn] skips it without counting it
	// in drawIndex.
	DataOnly bool

	// shape is what the tiles of the layer's cells do to its chunks.
	shape cellShape
}

// Backdrop reports whether the layer draws outside its map: an image that
// repeats, or a layer that scrolls at another speed than the map. See
// [TileLayer.NoBackdrop].
func (l *Layer) Backdrop() bool {
	return l.RepeatX || l.RepeatY || l.Parallax != (gfx.Vec2{X: 1, Y: 1})
}
