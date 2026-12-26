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

	"github.com/weakpixel/engine/gfx"
)

// TestParallaxPanelPixels: a panel of a room draws inside its frame and its
// room only, whatever the camera shows, while its image scrolls and wraps. So
// does what its shader paints.
func TestParallaxPanelPixels(t *testing.T) {
	t.Run("plain", func(t *testing.T) { testParallaxPanelPixels(t, "") })
	t.Run("shader", func(t *testing.T) { testParallaxPanelPixels(t, `"Shader":"fill.kage",`) })
}

func testParallaxPanelPixels(t *testing.T, shader string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	// start is at (-64, 32), 64x32. The panel goes from (-34, 42) far over
	// the room's right border at 0, and ends at y 52.
	files := roomFiles(t, roomWorld(`[{"id":"window","layer":"actors","components":{"Transform":{"Pos":{"X":30,"Y":10}},
		"ParallaxPanel":{`+shader+`"Size":{"X":500,"Y":10},"Image1":"white.png","Look1":{"Parallax":{"X":0.3,"Y":0.5},"Scroll":{"X":100,"Y":-70}}}}}]`))
	files["white.png"] = &fstest.MapFile{Data: buf.Bytes()}
	files["fill.kage"] = &fstest.MapFile{Data: []byte("//kage:unit pixels\n\npackage main\n\nfunc Fragment(dst vec4, src vec2, color vec4) vec4 {\n\treturn color\n}\n")}
	e := newRoomEngine(t, files, nil)
	loadRoom(t, e, "start")
	want := gfx.Rect{Min: gfx.Vec2{X: -34, Y: 42}, Max: gfx.Vec2{X: 0, Y: 52}}
	cam := e.Camera()
	w, h := e.Layout(0, 0)
	screen := ebiten.NewImage(w, h)
	defer screen.Deallocate()
	for i := range 12 {
		cam.Pos = gfx.Vec2{X: float32(i) - 10, Y: 45}
		cam.Jump()
		e.Update()
		cam.Pos = gfx.Vec2{X: float32(i) - 10, Y: 45}
		cam.Jump()
		screen.Clear()
		e.Draw(screen)
		for _, p := range []gfx.Vec2{{X: -33, Y: 43}, {X: -33, Y: 51}, {X: -1, Y: 43}, {X: -1, Y: 51}, {X: -17, Y: 47},
			{X: -36, Y: 47}, {X: 2, Y: 47}, {X: 60, Y: 47}, {X: -17, Y: 40}, {X: -17, Y: 54}} {
			at := cam.WorldToScreen(p, image.Pt(w, h))
			white := rgba(screen, int(at.X), int(at.Y)) == (color.RGBA{R: 255, G: 255, B: 255, A: 255})
			if in := want.Contains(p); white != in {
				t.Errorf("frame %d: %v drawn = %v, want %v", i, p, white, in)
			}
		}
	}
}
