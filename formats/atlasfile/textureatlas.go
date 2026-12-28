package atlasfile

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/weakpixel/engine/formats/textureatlas"
)

// decodeTextureAtlasXML reads a Starling/ShoeBox TextureAtlas (package
// textureatlas): one frame per <SubTexture>, in file order, named by its
// name attribute as written ("coin.png"). The image is the PNG named like the
// XML file in its directory (sheet.xml reads sheet.png), not imagePath: the
// exports of asset packs often keep a stale imagePath ("sheet.png" in
// sheet_white2x.xml), and a decoder cannot test which file exists. Trimming
// (frameX, frameY, frameWidth, frameHeight) sets Size and Offset, and a pivot
// (pivotX, pivotY, in pixels of the untrimmed frame) sets Origin. Rotated
// sub-textures are rejected, as in TexturePacker atlases: a sprite cannot be
// drawn turned, and wpix tileset from-atlas turns them upright.
func decodeTextureAtlasXML(name string, data []byte) (*File, error) {
	a, err := textureatlas.Decode(data)
	if err != nil {
		return nil, fmt.Errorf("texture atlas xml: %w", err)
	}
	file := path.Base(name)
	f := &File{Image: strings.TrimSuffix(file, path.Ext(file)) + ".png"}
	var errs []error
	for _, s := range a.SubTextures {
		if s.Rotated {
			errs = append(errs, fmt.Errorf("SubTexture %q is rotated; export without rotation, or convert the atlas with wpix tileset from-atlas", s.Name))
			continue
		}
		fr := Frame{
			Name:   s.Name,
			Rect:   s.Rect,
			Size:   Point{X: float32(s.Frame.X), Y: float32(s.Frame.Y)},
			Offset: Point{X: float32(s.Trim.X), Y: float32(s.Trim.Y)},
			Origin: defaultOrigin,
		}
		if s.PivotX != nil && s.PivotY != nil {
			fr.Origin = Point{X: float32(*s.PivotX) / fr.Size.X, Y: float32(*s.PivotY) / fr.Size.Y}
		}
		f.Frames = append(f.Frames, fr)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("texture atlas xml: %w", err)
	}
	return f, nil
}
