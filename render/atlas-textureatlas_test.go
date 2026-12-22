package render

import (
	"image"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/gfx"
)

const taXML = `<?xml version="1.0" encoding="UTF-8"?>
<TextureAtlas imagePath="hero.png">
	<SubTexture name="b_second.png" x="16" y="0" width="16" height="16"/>
	<SubTexture name="a_first.png" x="0" y="0" width="12" height="14" frameX="-2" frameY="-1" frameWidth="16" frameHeight="16" pivotX="4" pivotY="16"/>
</TextureAtlas>`

func TestTextureAtlasXML(t *testing.T) {
	e := newAssetEnv(t, fstest.MapFS{
		"chars/hero.xml": textFile(taXML),
		"chars/hero.png": pngFile(t, 32, 16, opaque), // the PNG named like the XML
	}, 0)
	sc := e.srv.NewScope("s")
	ah := LoadAtlas(sc, "chars/hero.xml")
	byKey := LoadSprite(sc, "chars/hero.xml#a_first.png")
	e.settle(sc)

	atlases, sprites := AtlasStoreOf(e.srv), SpriteStoreOf(e.srv)
	if !atlases.Ready(ah) {
		t.Fatalf("not ready: %v", atlases.Err(ah))
	}
	a := atlases.Get(ah)
	// File order is kept, and the names are the name attributes as written.
	if len(a.Order) != 2 || sprites.Key(a.Order[0]).Sub != "b_second.png" || sprites.Key(a.Order[1]).Sub != "a_first.png" {
		t.Fatalf("Order = %v", a.Order)
	}
	first := sprites.Get(a.Sprites["a_first.png"])
	if first.Rect != image.Rect(0, 0, 12, 14) {
		t.Errorf("a_first rect = %v", first.Rect)
	}
	if first.Size != (gfx.Vec2{X: 16, Y: 16}) || first.Offset != (gfx.Vec2{X: 2, Y: 1}) || first.Origin != (gfx.Vec2{X: 0.25, Y: 1}) {
		t.Errorf("a_first size/offset/origin = %v %v %v", first.Size, first.Offset, first.Origin)
	}
	second := sprites.Get(a.Sprites["b_second.png"])
	if second.Size != (gfx.Vec2{X: 16, Y: 16}) || second.Offset != (gfx.Vec2{}) || second.Origin != defaultOrigin {
		t.Errorf("b_second defaults = %v %v %v", second.Size, second.Offset, second.Origin)
	}
	if !sprites.Ready(byKey) {
		t.Errorf("sprite by key: %v", sprites.Err(byKey))
	}
}

func TestTextureAtlasXMLFailures(t *testing.T) {
	png32 := pngFile(t, 32, 16, opaque)
	sub := `<SubTexture name="a" x="0" y="0" width="8" height="8"%s/>`
	tests := map[string]struct {
		xml, want string
	}{
		"no sub-textures":   {`<TextureAtlas imagePath="t.png"/>`, "no SubTexture"},
		"rotated flag":      {`<TextureAtlas imagePath="t.png">` + strings.Replace(sub, "%s", ` rotated="true"`, 1) + `</TextureAtlas>`, `SubTexture "a" is rotated`},
		"rotated no flag":   {`<TextureAtlas imagePath="t.png"><SubTexture name="a" x="0" y="0" width="8" height="4" frameWidth="4" frameHeight="8"/></TextureAtlas>`, "wpix tileset from-atlas"},
		"duplicate name":    {`<TextureAtlas imagePath="t.png">` + strings.Replace(sub, "%s", "", 1) + strings.Replace(sub, "%s", "", 1) + `</TextureAtlas>`, "duplicate name"},
		"outside the image": {`<TextureAtlas imagePath="t.png"><SubTexture name="a" x="30" y="0" width="8" height="8"/></TextureAtlas>`, `frame "a"`},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			e := newAssetEnv(t, fstest.MapFS{"t.xml": textFile(tt.xml), "t.png": png32}, 0)
			sc := e.srv.NewScope("s")
			ah := LoadAtlas(sc, "t.xml")
			e.settle(sc)
			err := AtlasStoreOf(e.srv).Err(ah)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

// TestTextureAtlasXMLImage: the image is the PNG named like the XML, so the
// stale imagePath of an asset pack's export does not matter.
func TestTextureAtlasXMLImage(t *testing.T) {
	const xml = `<TextureAtlas imagePath="sheet.png"><SubTexture name="a.png" x="0" y="0" width="8" height="8"/></TextureAtlas>`
	e := newAssetEnv(t, fstest.MapFS{
		"icons/sheet_white2x.xml": textFile(xml),
		"icons/sheet_white2x.png": pngFile(t, 32, 16, opaque),
		"icons/orphan.xml":        textFile(xml),
	}, 0)
	sc := e.srv.NewScope("s")
	ok, orphan := LoadAtlas(sc, "icons/sheet_white2x.xml"), LoadAtlas(sc, "icons/orphan.xml")
	e.settle(sc)
	if !AtlasStoreOf(e.srv).Ready(ok) {
		t.Errorf("sheet_white2x.xml: %v", AtlasStoreOf(e.srv).Err(ok))
	}
	if err := AtlasStoreOf(e.srv).Err(orphan); err == nil || !strings.Contains(err.Error(), "icons/orphan.png") {
		t.Errorf("orphan.xml: err = %v, want the missing icons/orphan.png named", err)
	}
}

// TestAtlasXMLOfOtherContent: a .xml that is neither a TextureAtlas nor a
// Tiled tileset says so, instead of failing in the JSON decoder.
func TestAtlasXMLOfOtherContent(t *testing.T) {
	e := newAssetEnv(t, fstest.MapFS{"t.xml": textFile(`<svg/>`)}, 0)
	sc := e.srv.NewScope("s")
	ah := LoadAtlas(sc, "t.xml")
	e.settle(sc)
	if err := AtlasStoreOf(e.srv).Err(ah); err == nil || !strings.Contains(err.Error(), "not a TextureAtlas or Tiled tileset XML") {
		t.Fatalf("err = %v", err)
	}
}
