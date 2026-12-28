// Package atlasfile reads the frames of an atlas file without loading its
// image: the image's path and each frame's name and pixel rectangle, in file
// order, for every format the engine loads as an atlas (a
// single-image Tiled tileset, TexturePacker or Aseprite JSON, a TextureAtlas
// XML; see doc/guide/engine/asset-kinds.md#file-formats).
//
// The atlas loader in package render and the tools share it, so a tool lists
// exactly the frames, names and rectangles the game makes. It imports the
// standard library and the engine's standard-library-only format packages.
package atlasfile

import (
	"fmt"
	"image"
	"io/fs"

	"github.com/weakpixel/engine/formats/fileformat"
	"github.com/weakpixel/engine/formats/tiled"
)

// Point is a pair of numbers: pixels for a size or an offset, a fraction of
// the frame for an origin.
type Point struct{ X, Y float32 }

// defaultOrigin is the origin of a frame the file gives no pivot: its center.
var defaultOrigin = Point{X: 0.5, Y: 0.5}

// Frame is one frame of an atlas as its file describes it.
type Frame struct {
	// Name is the frame's key in the atlas ("idle_0", "3"): the part after
	// "#" in a sprite key.
	Name string
	// Rect is the frame's pixels in the image. Whether it lies inside the
	// image is not checked here, as the image is not read.
	Rect image.Rectangle
	// Size is the untrimmed size, Offset where the trimmed pixels start in
	// it, and Origin the pivot as a fraction of Size (0.5, 0.5 by default).
	Size, Offset, Origin Point
}

// File is an atlas file as read.
type File struct {
	// Image is the path of the image the frames are cut from, as the file
	// says it, relative to the atlas file's folder.
	Image string
	// Frames are the frames in file order.
	Frames []Frame
}

// Decode reads the atlas file named path (the name and, for a plain *.json
// or *.xml, the content decide the format, as for the atlas loader) from
// data. All problems of a well-formed file are reported together; a
// rotated frame, a collection tileset and a *.xml that is no atlas are errors.
// Whether the frames lie in the image only the loader checks.
func Decode(path string, data []byte) (*File, error) {
	switch {
	case fileformat.HasSuffix(path, fileformat.SheetSuffix):
		return nil, fmt.Errorf("%s: %w", path, fileformat.ErrGridSheet)
	case tiled.IsTilesetFile(path):
		return decodeTiledTileset(data)
	case fileformat.Sniffs(path) && fileformat.Detect(data) == fileformat.TiledTileset:
		// An imported Tiled tileset saved as a plain *.json or *.xml. A
		// TexturePacker atlas keeps the generic name; only a Tiled tileset
		// needs another decoder.
		return decodeTiledTileset(data)
	case fileformat.Sniffs(path) && fileformat.Detect(data) == fileformat.TextureAtlasXML:
		return decodeTextureAtlasXML(path, data)
	case fileformat.HasSuffix(path, ".xml"):
		// Not a TexturePacker file, which is JSON: say what is wrong.
		return nil, fmt.Errorf("%s: not a TextureAtlas or Tiled tileset XML", path)
	}
	return decodeTexturePacker(data)
}

// Read reads the atlas file name of fsys. It is the call for a tool; the
// game loads the image itself.
func Read(fsys fs.FS, name string) (*File, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, err
	}
	f, err := Decode(name, data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return f, nil
}
