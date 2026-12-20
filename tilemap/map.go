package tilemap

import (
	"image"

	"github.com/weakpixel/engine/gfx"
)

// Map is a tile map: drawable layers of tile cells and images, the tilesets
// they use and a table from tile id to tile. Drawing it needs only this
// model; a map made by the Tiled adapter ([LoadMap]) also carries what only
// Tiled has in [Map.Tiled]. A room of a native world
// ("forest.world.json#start") is a Map too: Layers[i] is the room's content
// of the world's i-th tile or image layer (named by its id), Tilesets are
// the world's tilesets in document order, and Bounds is the room's size. Spawn its layers with
// [Spawn].
//
// A Map is a self-contained, read-only value. Pointers into it follow the
// rule of asset.Store.Get: valid until the next asset.Server.Update.
type Map struct {
	// TileW and TileH are the cell size in pixels.
	TileW, TileH int
	RenderOrder  RenderOrder
	// ParallaxOrigin is where parallax layers line up with the others, in
	// map pixels.
	ParallaxOrigin gfx.Vec2
	// Layers are the drawable layers (tile and image layers), bottom to top,
	// with effective values.
	Layers []Layer
	// Tilesets are the map's tilesets, by First.
	Tilesets []MapTileset
	// Tiled is what only Tiled has: object and group layers, classes and
	// custom properties. It is nil for a map that did not come from Tiled.
	Tiled *TiledData

	// tiles is the tile table: tiles[id] for a tile id, so a cell resolves
	// in O(1) without searching the tilesets. tiles[0] is "no tile".
	tiles []Tile
	// overhang is how far any tile of the map can reach outside its cell, in
	// pixels; the extract widens its culling range by it.
	overhang float32
	// bounds is the map's rectangle in map pixels, see [Map.Bounds].
	bounds gfx.Rect
}

// RenderOrder is the order in which a tile layer's cells are drawn.
type RenderOrder uint8

// Render orders.
const (
	RightDown RenderOrder = iota
	RightUp
	LeftDown
	LeftUp
)

// MapTileset is a tileset of a [Map].
type MapTileset struct {
	// First is the map-wide tile id of the tileset's local tile 0. Ids of
	// different tilesets do not overlap.
	First uint32
	// Tileset is the external tileset; zero for a tileset embedded in the
	// map (whose tiles are only in the map's tile table).
	Tileset TilesetHandle
	Name    string
}

// LayerKind is the type of a layer. A [Map] has only [Tiles] and [Image]
// layers; [Objects] and [Group] exist in [TiledData].
type LayerKind uint8

// Layer kinds.
const (
	Tiles LayerKind = iota
	Objects
	Image
	Group
)

var layerKindNames = [...]string{"tiles", "objects", "image", "group"}

// String returns the lower-case kind name.
func (k LayerKind) String() string {
	if int(k) < len(layerKindNames) {
		return layerKindNames[k]
	}
	return "invalid"
}

// Layer is one drawable layer of a [Map]. Offset, Opacity, Tint, Parallax
// and Visible are effective values: a layer that came out of a group already
// has the group's values composed in.
type Layer struct {
	// Kind is [Tiles] or [Image].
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

	// Shader and Params put the layer through a shader; Spawn copies them
	// into the [TileLayer]. The zero Shader draws normally.
	Shader gfx.ShaderHandle
	Params [4]float32

	// DataOnly marks a layer that is never spawned or drawn: a room map
	// layer without a draw layer, kept for queries and collision grids
	// (invisible collision terrain). [Spawn] skips it without counting it
	// in drawIndex. Tiled maps have none.
	DataOnly bool

	// tiled is 1 + the index in Map.Tiled.Layers of the Tiled layer this one
	// came from, 0 for none.
	tiled int32
}
