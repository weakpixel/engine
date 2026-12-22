package render

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/fileformat"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/textureatlas"
)

// decodeTextureAtlasXML reads a Starling/ShoeBox TextureAtlas (package
// textureatlas): one frame per <SubTexture>, in file order, named by its
// name attribute as written ("coin.png"). The image is the PNG named like the
// XML file in its directory (sheet.xml reads sheet.png), not imagePath: the
// exports of asset packs often keep a stale imagePath ("sheet.png" in
// sheet_white2x.xml), and a decoder cannot test which file exists. Trimming (frameX, frameY,
// frameWidth, frameHeight) sets Sprite.Offset and Sprite.Size, and a pivot
// (pivotX, pivotY, in pixels of the untrimmed frame) sets Sprite.Origin.
// Rotated sub-textures are rejected, as in TexturePacker atlases: a sprite
// cannot be drawn turned, and wpix tileset from-atlas turns them upright.
func decodeTextureAtlasXML(ctx *asset.DecodeContext, data []byte) (atlasSpec, error) {
	a, err := textureatlas.Decode(data)
	if err != nil {
		return atlasSpec{}, fmt.Errorf("texture atlas xml: %w", err)
	}
	file := path.Base(ctx.Key.Path)
	spec := atlasSpec{texture: asset.Dep[Texture](ctx, strings.TrimSuffix(file, path.Ext(file))+".png")}
	var errs []error
	for _, s := range a.SubTextures {
		if s.Rotated {
			errs = append(errs, fmt.Errorf("SubTexture %q is rotated; export without rotation, or convert the atlas with wpix tileset from-atlas", s.Name))
			continue
		}
		f := frameSpec{
			name:   s.Name,
			rect:   s.Rect,
			origin: defaultOrigin,
			size:   gfx.Vec2{X: float32(s.Frame.X), Y: float32(s.Frame.Y)},
			offset: gfx.Vec2{X: float32(s.Trim.X), Y: float32(s.Trim.Y)},
		}
		if s.PivotX != nil && s.PivotY != nil {
			f.origin = gfx.Vec2{X: float32(*s.PivotX) / f.size.X, Y: float32(*s.PivotY) / f.size.Y}
		}
		spec.frames = append(spec.frames, f)
	}
	if err := errors.Join(errs...); err != nil {
		return atlasSpec{}, fmt.Errorf("texture atlas xml: %w", err)
	}
	return spec, nil
}

// notAtlasXML is the error for a .xml key that is neither a TextureAtlas
// nor a Tiled tileset.
func notAtlasXML(key string) error {
	return fmt.Errorf("%s: not a TextureAtlas or Tiled tileset XML", key)
}

// isXML reports whether key names a .xml file, in any case.
func isXML(key string) bool { return fileformat.HasSuffix(key, ".xml") }
