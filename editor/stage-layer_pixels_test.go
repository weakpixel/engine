//go:build ebitentest

package editor

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// TestStageLayerPixels: the backdrop fills the view and the effect draws over
// it; both go away again.
func TestStageLayerPixels(t *testing.T) {
	e := game.New(game.Config{NoAudio: true, Width: 32, Height: 16})
	defer e.Close()
	l := NewStageLayer(e)
	shot := func() color.RGBA {
		e.Update()
		screen := ebiten.NewImage(32, 16)
		defer screen.Deallocate()
		e.Draw(screen)
		var pix [4 * 32 * 16]byte
		screen.ReadPixels(pix[:])
		return color.RGBA{R: pix[0], G: pix[1], B: pix[2], A: pix[3]}
	}
	black, red := color.RGBA{A: 255}, color.RGBA{R: 255, A: 255}
	if got := shot(); got != black {
		t.Fatalf("empty stage %v", got)
	}
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	draw.Draw(img, img.Bounds(), image.NewUniform(red), image.Point{}, draw.Src)
	l.SetBackdrop(img)
	if got := shot(); got != red {
		t.Errorf("backdrop %v, want red", got)
	}
	l.SetEffect(&worldfile.Effect{Clear: "#0000ff", Blend: "additive"})
	if got := shot(); got != (color.RGBA{R: 255, B: 255, A: 255}) {
		t.Errorf("effect over the backdrop %v, want magenta", got)
	}
	l.SetEffect(nil)
	l.SetBackdrop(nil)
	if got := shot(); got != black || e.Groups().Len() != 0 || e.Canvases().Len() != 0 {
		t.Errorf("after both are gone %v, %d groups, %d canvases", got, e.Groups().Len(), e.Canvases().Len())
	}
}
