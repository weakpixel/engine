package render

import (
	"errors"
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/atlasfile"
	"github.com/weakpixel/engine/gfx"
)

// Atlas is a texture cut into named sprites. Load it with [LoadAtlas];
// its frames are also loadable on their own with [LoadSprite] and a
// "#name" key ("chars/hero.atlas.json#idle_0"), which loads the atlas too.
//
// Frames are children of the atlas: they are unloaded with it, and a held
// frame keeps the atlas (and so its texture) alive.
//
// Formats, chosen by file name:
//
//	*.sheet.json  grid sheet: {"image", "frameW", "frameH", "margin", "spacing"};
//	              optional "pivot": {"x", "y"}; frames are named "0", "1", ...
//	              left to right, top to bottom
//	*.tsj         single-image Tiled tileset: cut by tilewidth/tileheight,
//	              margin, spacing and columns into tilecount frames named by
//	              local tile ID ("0", "1", ...), see atlas-tiled.go
//	*.json        TexturePacker JSON (hash or array), see atlas-texturepacker.go
//
// "image" is a path relative to the JSON file's directory.
type Atlas struct {
	// Texture is the page the frames are cut from.
	Texture TextureID
	// Sprites maps frame name to sprite. Read it at load or spawn time, not
	// per frame.
	Sprites map[string]gfx.SpriteHandle
	// Order lists the sprites in file order, for index-based frame access.
	Order []gfx.SpriteHandle
}

// atlasSpec is Decode's result: the texture dependency plus the file, whose
// frames are cut once the texture size is known (a grid sheet needs it).
type atlasSpec struct {
	texture asset.DepRef[Texture]
	file    *atlasfile.File
}

// atlasLoader decodes JSON on a worker. Finish checks every frame against the
// texture, then publishes the sprites with their sub-images cached.
type atlasLoader struct {
	textures *asset.Store[Texture]
}

// Decode reads the file with package atlasfile, which the editor and the
// tools use too, so every tool lists the frames this loader makes.
func (atlasLoader) Decode(ctx *asset.DecodeContext, data []byte) (atlasSpec, error) {
	f, err := atlasfile.Decode(ctx.Key.Path, data)
	if err != nil {
		return atlasSpec{}, err
	}
	return atlasSpec{texture: asset.Dep[Texture](ctx, f.Image), file: f}, nil
}

func (l atlasLoader) Finish(ctx *asset.FinishContext, spec atlasSpec) (Atlas, error) {
	texH := asset.Resolve(ctx, spec.texture)
	tex := l.textures.Get(texH)

	frames, err := spec.file.Cut(tex.Size)
	if err != nil {
		return Atlas{}, err
	}
	// Validate everything before publishing anything, so a bad frame does not
	// leave half an atlas behind.
	var errs []error
	for _, f := range frames {
		if f.Rect.Empty() || !f.Rect.In(tex.Image.Bounds()) {
			errs = append(errs, fmt.Errorf("frame %q: rectangle %v is empty or outside the %v texture", f.Name, f.Rect, tex.Size))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return Atlas{}, err
	}

	atlas := Atlas{Texture: texH, Sprites: make(map[string]gfx.SpriteHandle, len(frames)), Order: make([]gfx.SpriteHandle, 0, len(frames))}
	for _, f := range frames {
		h := asset.AddChild(ctx, f.Name, Sprite{
			// SubImage allocates: this is the one place it is called.
			Image:   tex.Image.SubImage(f.Rect).(*ebiten.Image),
			sheet:   tex.Image,
			Texture: texH,
			Rect:    f.Rect,
			Origin:  gfx.Vec2(f.Origin),
			Size:    gfx.Vec2(f.Size),
			Offset:  gfx.Vec2(f.Offset),
		})
		sh := gfx.SpriteHandle{Ref: h.Ref()}
		atlas.Sprites[f.Name] = sh
		atlas.Order = append(atlas.Order, sh)
	}
	return atlas, nil
}

func (atlasLoader) Unload(*Atlas) {}
