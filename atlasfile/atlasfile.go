// Package atlasfile reads the frames of an atlas file without loading its
// image: the image's path and each frame's name and pixel rectangle, in file
// order, for every format the engine loads as an atlas (a grid sheet, a
// single-image Tiled tileset, TexturePacker or Aseprite JSON, a TextureAtlas
// XML; see doc/guide/engine/asset-kinds.md#file-formats).
//
// The atlas loader in package render and the tools share it, so a tool lists
// exactly the frames, names and rectangles the game makes. It imports the
// standard library and the engine's standard-library-only format packages.
package atlasfile

import (
	"errors"
	"fmt"
	"image"
	"io/fs"
	"path"

	// The images an atlas can name; DecodeConfig reads their size.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"github.com/weakpixel/engine/fileformat"
	"github.com/weakpixel/engine/sheetfile"
	"github.com/weakpixel/engine/tiled"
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
	// Frames are the frames in file order. A grid sheet has none until it is
	// cut to an image's size (see [File.Cut] and [Read]).
	Frames []Frame
	// Grid is the grid sheet the frames are cut by, nil for other formats.
	Grid *sheetfile.File
}

// Decode reads the atlas file named path (the name and, for a plain *.json
// or *.xml, the content decide the format, as for the atlas loader) from
// data. All problems of a well-formed file are reported together; a
// rotated frame, a collection tileset and a *.xml that is no atlas are errors.
// Frames lie in the image only as far as Cut or the loader check.
func Decode(path string, data []byte) (*File, error) {
	switch {
	case fileformat.HasSuffix(path, sheetfile.Suffix):
		return decodeGridSheet(data)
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

func decodeGridSheet(data []byte) (*File, error) {
	f, err := sheetfile.Decode(data)
	if err != nil {
		return nil, err
	}
	return &File{Image: f.Image, Grid: f}, nil
}

// Cut returns the frames of the file for an image of the given size: for a
// grid sheet, the cells that fit, named "0", "1", ... left to right, top to
// bottom; for other formats, f.Frames. It fails for a grid in which not even
// one cell fits.
func (f *File) Cut(size image.Point) ([]Frame, error) {
	g := f.Grid
	if g == nil {
		return f.Frames, nil
	}
	grid := g.Layout(size)
	if grid.Count() == 0 {
		return nil, fmt.Errorf("grid sheet: a %dx%d frame does not fit in the %v texture with margin %d", g.FrameW, g.FrameH, size, g.Margin)
	}
	origin := defaultOrigin
	if g.Pivot != nil {
		origin = Point{X: g.Pivot.X, Y: g.Pivot.Y}
	}
	frames := make([]Frame, 0, grid.Count())
	for i := range grid.Count() {
		frames = append(frames, Frame{
			Name:   fmt.Sprint(i),
			Rect:   grid.Rect(i),
			Size:   Point{X: float32(g.FrameW), Y: float32(g.FrameH)},
			Origin: origin,
		})
	}
	return frames, nil
}

// Read reads the atlas file path of fsys, with the frames of a grid sheet
// cut to the size of its image, which is read from fsys (only its header). It
// is the call for a tool; the game loads the image itself.
func Read(fsys fs.FS, name string) (*File, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, err
	}
	f, err := Decode(name, data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if f.Grid == nil {
		return f, nil
	}
	img, err := fsys.Open(path.Join(path.Dir(name), f.Image))
	if err != nil {
		return nil, err
	}
	defer img.Close()
	cfg, _, err := image.DecodeConfig(img)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("%s: image %s", name, f.Image), err)
	}
	if f.Frames, err = f.Cut(image.Pt(cfg.Width, cfg.Height)); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return f, nil
}
