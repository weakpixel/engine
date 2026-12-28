package tilemap

import "github.com/weakpixel/engine/gfx"

// TileLayer draws one tile or image layer of a map: [TilemapExtract] queues
// its visible tiles each tick. The entity's gfx.Transform.Pos is the world
// position of the map's top-left corner, so moving the Transform moves the
// layer; the Transform's rotation and scale are ignored.
//
// Create layers with [Spawn]. TileLayer is pointer-free and
// a plain component, not a Game Object component: maps are not GOD data.
type TileLayer struct {
	// Map is the map the layer belongs to. A map that is not Ready draws
	// nothing.
	Map MapHandle
	// Index is the layer's index in Map.Layers.
	Index int32
	// Layer is the render layer of the queued items.
	Layer int16
	// Hidden skips the layer. Spawn sets it for layers that are not
	// visible in the world; toggling it at run time is a field write, as
	// for gfx.Sprite.
	Hidden bool
	// Chunked pre-renders the layer's static tiles into chunk images, so
	// that it queues one item per visible chunk (16x16 cells) instead of one
	// per visible tile; animated tiles are still queued one by one. Spawn
	// sets it from [Layer.Chunked], which is on unless the world's layer
	// says no; clear it to draw tile by tile.
	//
	// The layer draws tile by tile in spite of it where chunks would show
	// another picture (see "Tile by tile" in the tilemaps guide), in a
	// render layer configured with YSort and without a *render.Canvases
	// resource. Image layers ignore it.
	Chunked bool
	// NoBackdrop skips the layer if it is a backdrop ([Layer.Backdrop]). A
	// backdrop is not confined to its map, so of several maps side by side
	// only one should draw its own. It is apart from Hidden, which is the
	// game's.
	NoBackdrop bool
	// WorldAnchor counts the copies of a repeating image layer from the
	// world's origin instead of the map's corner, on the axes it repeats
	// along. The pattern then runs on unbroken from one map to the next. The
	// other axis, and layers that do not repeat, stay at the map's corner.
	WorldAnchor bool
	// Tint multiplies the colors of the layer's tiles. Spawn sets it to the
	// layer's tint with its opacity folded into the alpha. Zero
	// means no tint.
	Tint gfx.Color
	// Shader draws the layer's tiles (or image) through a Kage shader, with
	// the same inputs as gfx.Sprite.Shader: the tile image as imageSrc0, Tint
	// as the color argument and Params as the "Params" vec4. Spawn sets it
	// from the world layer's "shader"; assigning it at run time
	// works like any field write. The zero handle, and a shader that
	// is loading or failed, draw normally.
	//
	// A Chunked layer shades each chunk image, one draw per visible chunk
	// and animated tile: the shader runs every frame (Time animates it) and
	// imageSrc0 is the chunk, so a shader that samples neighbouring texels
	// meets chunk borders. For a shader that works on each tile by itself,
	// clear Chunked: one draw per visible tile, with the tile as imageSrc0.
	Shader gfx.ShaderHandle
	// Params are the shader's Params uniform. Spawn sets them from the layer
	// property "shaderParams".
	Params [4]float32

	// follow, mapVersion and the src fields let a layer made by Spawn take
	// the shader and the chunking of a reloaded map (see syncLayer). The src
	// fields are the map values last copied in; a field game code has changed
	// since no longer equals its value and is left alone.
	follow     bool
	mapVersion uint32
	srcShader  gfx.ShaderHandle
	srcParams  [4]float32
	srcChunked bool
}
