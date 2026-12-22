package render

import (
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/atlasfile"
	"github.com/weakpixel/engine/gfx"
)

// TestAtlasMatchesAtlasfile: a tool that lists the frames of an atlas with
// package atlasfile sees the frames the loader makes: the same names, in the
// same order, with the same rectangles, sizes, offsets and origins.
func TestAtlasMatchesAtlasfile(t *testing.T) {
	const (
		packer = `{"frames": {
		  "b": {"frame": {"x":16,"y":0,"w":16,"h":16}},
		  "a": {"frame": {"x":0,"y":0,"w":12,"h":14}, "spriteSourceSize": {"x":2,"y":1,"w":12,"h":14},
		        "sourceSize": {"w":16,"h":16}, "pivot": {"x":0.25,"y":1}}},
		  "meta": {"image": "t.png"}}`
		xml = `<TextureAtlas imagePath="stale.png">
		  <SubTexture name="coin.png" x="0" y="0" width="16" height="16"/>
		  <SubTexture name="hero.png" x="16" y="0" width="12" height="14" frameX="-2" frameY="-1" frameWidth="16" frameHeight="16" pivotX="4" pivotY="16"/>
		</TextureAtlas>`
	)
	files := fstest.MapFS{
		"a/packer.json":     textFile(packer),
		"a/plain.json":      textFile(packer), // a generic name is TexturePacker
		"a/sheet.xml":       textFile(xml),
		"a/sheet.png":       pngFile(t, 32, 16, opaque),
		"a/grid.sheet.json": textFile(`{"image":"t.png","frameW":8,"frameH":8,"margin":1,"spacing":2,"pivot":{"x":0.25,"y":1}}`),
		"a/tiles.tsj":       textFile(`{"image":"t.png","tilewidth":8,"tileheight":8,"columns":3,"tilecount":5,"margin":1,"spacing":2}`),
		"a/t.png":           pngFile(t, 32, 20, opaque),
	}
	e := newAssetEnv(t, files, 0)
	sc := e.srv.NewScope("s")
	for _, key := range []string{"a/packer.json", "a/plain.json", "a/sheet.xml", "a/grid.sheet.json", "a/tiles.tsj"} {
		t.Run(key, func(t *testing.T) {
			ah := LoadAtlas(sc, key)
			e.settle(sc)
			atlases, sprites := AtlasStoreOf(e.srv), SpriteStoreOf(e.srv)
			if !atlases.Ready(ah) {
				t.Fatalf("not ready: %v", atlases.Err(ah))
			}
			order := atlases.Get(ah).Order

			f, err := atlasfile.Read(files, key)
			if err != nil {
				t.Fatal(err)
			}
			if len(f.Frames) != len(order) {
				t.Fatalf("atlasfile lists %d frames, the loader made %d", len(f.Frames), len(order))
			}
			for i, fr := range f.Frames {
				sp := sprites.Get(order[i])
				if got := sprites.Key(order[i]).Sub; got != fr.Name {
					t.Errorf("frame %d: loader name %q, atlasfile %q", i, got, fr.Name)
				}
				if sp.Rect != fr.Rect || sp.Size != gfx.Vec2(fr.Size) || sp.Offset != gfx.Vec2(fr.Offset) || sp.Origin != gfx.Vec2(fr.Origin) {
					t.Errorf("frame %q: loader rect %v size %v offset %v origin %v, atlasfile %+v", fr.Name, sp.Rect, sp.Size, sp.Offset, sp.Origin, fr)
				}
			}
		})
	}
}
