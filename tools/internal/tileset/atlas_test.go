package tileset

import (
	"image"
	"os"
	"testing"

	"github.com/weakpixel/engine/formats/textureatlas"
)

func TestAtlasExample(t *testing.T) {
	data, err := os.ReadFile(writeSampleAtlas(t))
	if err != nil {
		t.Fatal(err)
	}
	a, err := textureatlas.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(a.SubTextures); got != len(sampleSubTextures) {
		t.Errorf("sub-textures = %d, want %d", got, len(sampleSubTextures))
	}
	if got := CellSize(a); got != image.Pt(64, 64) {
		t.Errorf("cell size = %v, want 64x64", got)
	}
	if a.SubTextures[1].Name != "coin.png" || a.SubTextures[1].Rect != image.Rect(64, 0, 96, 32) {
		t.Errorf("second sub-texture = %+v", a.SubTextures[1])
	}
}
