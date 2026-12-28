package textureatlas

import (
	"image"
	"strings"
	"testing"
)

func TestAtlasErrors(t *testing.T) {
	tests := []struct {
		name, xml string
		want      []string
	}{
		{"bad xml", `<TextureAtlas`, []string{"invalid atlas XML"}},
		{"empty", `<TextureAtlas/>`, []string{"no SubTexture"}},
		{"size", `<TextureAtlas><SubTexture name="a" x="0" y="0" width="0" height="4"/></TextureAtlas>`, []string{`SubTexture "a": size 0x4`}},
		{"frame too small", `<TextureAtlas><SubTexture name="a" x="0" y="0" width="4" height="4" frameX="-1" frameY="0" frameWidth="4" frameHeight="4"/></TextureAtlas>`, []string{`SubTexture "a": frame 4x4`}},
		{"collects all", `<TextureAtlas>
			<SubTexture name="a" x="0" y="0" width="4" height="4"/>
			<SubTexture name="a" x="0" y="0" width="4" height="4"/>
			<SubTexture name="b" x="0" y="0" width="-1" height="4"/></TextureAtlas>`,
			[]string{`SubTexture "a": duplicate`, `SubTexture "b": size`}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Decode([]byte(tc.xml))
			if err == nil {
				t.Fatal("no error")
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not contain %q", err, w)
				}
			}
		})
	}
}

func TestAtlasCheckBounds(t *testing.T) {
	a, err := Decode([]byte(`<TextureAtlas>
		<SubTexture name="in" x="0" y="0" width="4" height="4"/>
		<SubTexture name="out" x="6" y="0" width="4" height="4"/></TextureAtlas>`))
	if err != nil {
		t.Fatal(err)
	}
	err = a.CheckBounds(image.Rect(0, 0, 8, 8))
	if err == nil || !strings.Contains(err.Error(), `"out"`) || strings.Contains(err.Error(), `"in"`) {
		t.Errorf("err = %v, want only out", err)
	}
}

// ShoeBox leaves rotated off but swaps the frame size: the sub-texture is
// rotated, and its upright size is the frame.
func TestAtlasSwappedFrame(t *testing.T) {
	a, err := Decode([]byte(
		`<TextureAtlas><SubTexture name="v" x="0" y="0" width="64" height="10" frameX="-0" frameY="-0" frameWidth="10" frameHeight="64"/>
		<SubTexture name="r" x="0" y="0" width="6" height="4" rotated="true"/></TextureAtlas>`))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range a.SubTextures {
		if !s.Rotated {
			t.Errorf("%s: not rotated", s.Name)
		}
	}
	if got := a.SubTextures[0].Frame; got != image.Pt(10, 64) {
		t.Errorf("frame = %v", got)
	}
	if got := a.SubTextures[1].Frame; got != image.Pt(4, 6) {
		t.Errorf("frame of r = %v, want the swapped rect", got)
	}
}

func TestDecodeExample(t *testing.T) {
	a, err := Decode([]byte(`<?xml version="1.0"?>
<TextureAtlas imagePath="sheet.png">
	<SubTexture name="coin.png" x="0" y="0" width="32" height="32"/>
	<SubTexture name="hero.png" x="32" y="0" width="30" height="40" frameX="-1" frameY="0" frameWidth="32" frameHeight="40" pivotX="16" pivotY="40"/>
</TextureAtlas>`))
	if err != nil {
		t.Fatal(err)
	}
	if a.ImagePath != "sheet.png" || len(a.SubTextures) != 2 {
		t.Fatalf("atlas = %+v", a)
	}
	coin, hero := a.SubTextures[0], a.SubTextures[1]
	if coin.Name != "coin.png" || coin.Rect != image.Rect(0, 0, 32, 32) || coin.Frame != image.Pt(32, 32) || coin.PivotX != nil {
		t.Errorf("coin = %+v", coin)
	}
	if hero.Frame != image.Pt(32, 40) || hero.Trim != image.Pt(1, 0) || hero.PivotX == nil || *hero.PivotX != 16 || *hero.PivotY != 40 {
		t.Errorf("hero = %+v", hero)
	}
}

func TestDecodePivotNeedsBoth(t *testing.T) {
	_, err := Decode([]byte(`<TextureAtlas><SubTexture name="a" x="0" y="0" width="4" height="4" pivotX="2"/></TextureAtlas>`))
	if err == nil || !strings.Contains(err.Error(), `SubTexture "a": pivotX and pivotY must be set together`) {
		t.Errorf("err = %v", err)
	}
}
