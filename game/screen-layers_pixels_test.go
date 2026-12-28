//go:build ebitentest

package game

import (
	"image/color"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/runtime/prefab"
	"github.com/weakpixel/engine/runtime/worldmap"
	"github.com/weakpixel/engine/formats/worldfile"
)

// kageBelowGreen draws what is below, plus green.
const kageBelowGreen = `//kage:unit pixels

package main

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	return imageSrc1At(src) + vec4(0, 1, 0, 0)
}
`

// TestScreenLayerPixels: a prefab on a screen layer switches the layer's
// shader on, which reads the room below it.
func TestScreenLayerPixels(t *testing.T) {
	files := roomFiles(t, strings.Replace(roomWorld(`[]`), `"effect":{"clear":"#00000000"}`, `"effect":{"clear":"#ff0000"}`, 1))
	files["below.kage"] = &fstest.MapFile{Data: []byte(kageBelowGreen)}
	files["overlay.prefab.json"] = &fstest.MapFile{Data: []byte(`{"layer": "over", "objects": [{"components": {
		"Transform": {"Pos": {"X": 40, "Y": 40}}, "Label": {"Text": "x"}, "ScreenSpace": {}}}]}`)}
	e := New(Config{FS: files, NoAudio: true, InlineAssets: true, Width: 64, Height: 64,
		ScreenLayers: []worldmap.ScreenLayer{{ID: "over", Effect: &worldfile.Effect{Shader: "below.kage", SampleBelow: true}}}})
	t.Cleanup(e.Close)
	mustLoadRoom(t, e, "w.world.json", "start")
	shot := func() color.RGBA {
		e.Update()
		screen := ebiten.NewImage(64, 64)
		defer screen.Deallocate()
		e.Draw(screen)
		return rgba(screen, 0, 0)
	}
	if got := shot(); got != (color.RGBA{R: 255, A: 255}) {
		t.Fatalf("without the overlay the pixel is %v, want red", got)
	}
	h, err := prefab.LoadSync(e.Assets().Global(), "overlay.prefab.json")
	if err != nil {
		t.Fatal(err)
	}
	overlay := prefab.StoreOf(e.Assets()).Spawn(h)
	if got := shot(); got != (color.RGBA{R: 255, G: 255, A: 255}) {
		t.Errorf("with the overlay the pixel is %v, want yellow", got)
	}
	e.World().DeleteEntity(overlay)
	if got := shot(); got != (color.RGBA{R: 255, A: 255}) {
		t.Errorf("after the overlay the pixel is %v, want red", got)
	}
}
