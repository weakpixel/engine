//go:build ebitentest

package game

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"testing/fstest"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
)

// TestLightOffScreenPixels: a light whose center left the screen still lights
// the edge its glow reaches, on a light map layer.
func TestLightOffScreenPixels(t *testing.T) {
	glow := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for i := range glow.Pix {
		glow.Pix[i] = 255
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, glow); err != nil {
		t.Fatal(err)
	}
	e := New(Config{
		NoAudio: true, InlineAssets: true, Width: 64, Height: 64, Background: color.White,
		FS: fstest.MapFS{"glow.png": {Data: buf.Bytes()}},
	})
	t.Cleanup(e.Close)
	const lightLayer = 10
	ambient := color.RGBA{B: 255, A: 255}
	e.Groups().Add(render.GroupOptions{From: lightLayer, To: lightLayer, Clear: ambient, Blend: render.BlendMultiply})
	id, err := render.LoadSpriteSync(e.Assets().Global(), "glow.png")
	if err != nil {
		t.Fatal(err)
	}
	light := ecs.NewEntity2(e.World(), gfx.Transform{}, gfx.Sprite{ID: id, Layer: lightLayer, Blend: gfx.BlendAdditive})
	// The view is -32..32; the light reaches 16 units from its center.
	for _, tt := range []struct {
		name string
		x    float32
		want color.RGBA
	}{
		{"glow reaches the edge", 40, color.RGBA{R: 255, G: 255, B: 255, A: 255}},
		{"glow left the screen", 80, ambient},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ecs.GetComp[gfx.Transform](e.World(), light).Teleport(gfx.Vec2{X: tt.x})
			e.Update()
			screen := ebiten.NewImage(64, 64)
			defer screen.Deallocate()
			e.Draw(screen)
			if got := rgba(screen, 60, 32); got != tt.want {
				t.Errorf("the edge draws %v, want %v", got, tt.want)
			}
			if got := rgba(screen, 5, 32); got != ambient {
				t.Errorf("the far side draws %v, want the ambient %v", got, ambient)
			}
		})
	}
}
