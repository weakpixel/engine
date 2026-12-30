//go:build ebitentest

package game

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
)

// kageParamGreen adds Params.x as green to the layer.
const kageParamGreen = `//kage:unit pixels

package main

var Params vec4

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	return imageSrc0At(src) + vec4(0, Params.x, 0, 0)
}
`

// TestWorldLayerGroupPixels: a changed param and clear color of a layer's
// effect show in the next frame, and ResetWorldLayers shows the file's
// again.
func TestWorldLayerGroupPixels(t *testing.T) {
	files := roomFiles(t, strings.Replace(roomWorld(`[]`), `"effect":{"clear":"#00000000"}`,
		`"effect":{"shader":"green.kage","clear":"#ff0000"}`, 1))
	files["green.kage"] = &fstest.MapFile{Data: []byte(kageParamGreen)}
	e := newRoomEngine(t, files, nil)
	mustLoadRoom(t, e, "w.world.json", "start")
	shot := func() color.RGBA {
		e.Update()
		w, h := e.Layout(0, 0)
		screen := ebiten.NewImage(w, h)
		defer screen.Deallocate()
		e.Draw(screen)
		return rgba(screen, 0, 0)
	}
	if got := shot(); got != (color.RGBA{R: 255, A: 255}) {
		t.Fatalf("the file's effect draws %v, want red", got)
	}

	g, _ := e.WorldLayerGroup("fx")
	o := e.Groups().Options(g)
	o.Params[0], o.Clear = 1, render.ClearColor(gfx.RGBA(0, 0, 255, 255))
	e.Groups().Set(g, o)
	if got := shot(); got != (color.RGBA{G: 255, B: 255, A: 255}) {
		t.Errorf("the changed effect draws %v, want cyan", got)
	}

	e.ResetWorldLayers()
	if got := shot(); got != (color.RGBA{R: 255, A: 255}) {
		t.Errorf("after the reset it draws %v, want red", got)
	}
}

// TestRoomEffectPixels: a room's own clear color draws in its first frame,
// and the next room draws the world's again.
func TestRoomEffectPixels(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, effectWorld), nil)
	shot := func() color.RGBA {
		w, h := e.Layout(0, 0)
		screen := ebiten.NewImage(w, h)
		defer screen.Deallocate()
		e.Draw(screen)
		return rgba(screen, w-1, h-1)
	}
	loadRoom(t, e, "loft")
	if got := shot(); got != loftBlue {
		t.Errorf("loft draws %v, want its blue", got)
	}
	loadRoom(t, e, "start")
	if got := shot(); got != worldRed {
		t.Errorf("start draws %v, want the world's red", got)
	}
}

// TestRoomOwnShaderPixels: a layer without an effect in the world has the
// shader of a room in the room's first frame, and none in the next room.
func TestRoomOwnShaderPixels(t *testing.T) {
	doc := strings.Replace(roomWorld(`[]`), `{"id":"loft",`,
		`{"id":"loft","effects":{"back":{"shader":"green.kage","params":[1,0,0,0],"clear":"#0000ff"}},`, 1)
	files := roomFiles(t, doc)
	files["green.kage"] = &fstest.MapFile{Data: []byte(kageParamGreen)}
	e := newRoomEngine(t, files, nil)
	shot := func() color.RGBA {
		w, h := e.Layout(0, 0)
		screen := ebiten.NewImage(w, h)
		defer screen.Deallocate()
		e.Draw(screen)
		return rgba(screen, w-1, h-1)
	}
	loadRoom(t, e, "start")
	before := shot()
	loadRoom(t, e, "loft")
	if got := shot(); got != (color.RGBA{G: 255, B: 255, A: 255}) {
		t.Errorf("loft draws %v, want cyan", got)
	}
	loadRoom(t, e, "start")
	if got := shot(); got != before {
		t.Errorf("start draws %v, want %v", got, before)
	}
}

// TestEmptyLayerShaderPixels: the shader of a world layer's effect runs while
// nothing is on the layer, and stops while the layer is hidden. On a layer
// that is fixed to the screen it goes with what is on it, and reads the world
// below it.
func TestEmptyLayerShaderPixels(t *testing.T) {
	const effect = `"effect":{"clear":"#00000000"}`
	shader := `"effect":{"shader":"green.kage","params":[1,0,0,0]}`
	for _, screen := range []bool{false, true} {
		layer := shader
		if screen {
			layer = `"screen":true,` + shader
		}
		files := roomFiles(t, strings.Replace(roomWorld(`[]`), effect, layer, 1))
		files["green.kage"] = &fstest.MapFile{Data: []byte(kageParamGreen)}
		files["menu.prefab.json"] = &fstest.MapFile{Data: []byte(knightPrefab)}
		e := newRoomEngine(t, files, nil)
		green := func() bool {
			e.Update()
			w, h := e.Layout(0, 0)
			screen := ebiten.NewImage(w, h)
			defer screen.Deallocate()
			e.Draw(screen)
			return rgba(screen, w-1, h-1).G == 255
		}
		loadRoom(t, e, "start")
		if got := green(); got == screen {
			t.Errorf("screen %v: the effect of the empty layer shows: %v", screen, got)
		}
		menu := spawnOnLayer(t, e, "menu.prefab.json", "fx")
		if !green() {
			t.Errorf("screen %v: the effect does not show with an object on the layer", screen)
		}
		e.SetWorldLayerVisible("fx", false)
		if green() {
			t.Errorf("screen %v: the effect of a hidden layer shows", screen)
		}
		e.SetWorldLayerVisible("fx", true)
		e.World().DeleteEntity(menu)
		e.Update() // the parts go with the root
		if got := green(); got == screen {
			t.Errorf("screen %v: after the menu closed the effect shows: %v", screen, got)
		}
	}
}

// kageSwap draws the red of the layer as green and the green as red.
const kageSwap = `//kage:unit pixels

package main

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	return imageSrc0At(src).grba
}
`

// redPNG returns a red picture of the size of the PNG data.
func redPNG(t *testing.T, data []byte) []byte {
	t.Helper()
	size, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, size.Width, size.Height))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: 255, A: 255}), image.Point{}, draw.Src)
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// TestEffectOverLayersPixels: with effectFrom one shader draws what is on the
// layers behind too, once, and also while its own layer is hidden.
func TestEffectOverLayersPixels(t *testing.T) {
	shot := func(fx string, hide ...string) *ebiten.Image {
		files := roomFiles(t, strings.Replace(roomWorld(`[]`), `"dataOnly":true`, `"dataOnly":true`+fx, 1))
		files["t.png"] = &fstest.MapFile{Data: redPNG(t, files["t.png"].Data)}
		files["swap.kage"] = &fstest.MapFile{Data: []byte(kageSwap)}
		e := newRoomEngine(t, files, nil)
		mustLoadRoom(t, e, "w.world.json", "start")
		for _, id := range hide {
			e.SetWorldLayerVisible(id, false)
		}
		e.Update()
		w, h := e.Layout(0, 0)
		screen := ebiten.NewImage(w, h)
		t.Cleanup(screen.Deallocate)
		e.Draw(screen)
		return screen
	}
	plain := shot("")
	over := `,"effectFrom":"ground","effect":{"shader":"swap.kage"}`
	for name, img := range map[string]*ebiten.Image{"all": shot(over), "its own layer hidden": shot(over, "walls")} {
		swapped := 0
		for y := range plain.Bounds().Dy() {
			for x := range plain.Bounds().Dx() {
				was, got := rgba(plain, x, y), rgba(img, x, y)
				if got.R != was.G || got.G != was.R || got.B != was.B {
					t.Fatalf("%s: (%d,%d) is %v, without the effect %v", name, x, y, got, was)
				}
				if was.R != was.G {
					swapped++
				}
			}
		}
		if swapped == 0 {
			t.Errorf("%s: nothing in the picture tells the two apart", name)
		}
	}
}

// TestGlowPixels: the glow of a layer in the world file shines beside its
// tiles, and a room's own glow without strength turns it off there.
func TestGlowPixels(t *testing.T) {
	lit := func(layer, room string) int {
		world := strings.Replace(roomWorld(`[]`), `"tilesets":["t"]}`, `"tilesets":["t"]`+layer+`}`, 1)
		files := roomFiles(t, strings.Replace(world, `{"id":"start",`, `{"id":"start",`+room, 1))
		files["t.png"] = &fstest.MapFile{Data: redPNG(t, files["t.png"].Data)}
		e := newRoomEngine(t, files, nil)
		mustLoadRoom(t, e, "w.world.json", "start")
		e.Update()
		w, h := e.Layout(0, 0)
		screen := ebiten.NewImage(w, h)
		defer screen.Deallocate()
		e.Draw(screen)
		n := 0
		for y := range h {
			for x := range w {
				if rgba(screen, x, y).R > 0 {
					n++
				}
			}
		}
		return n
	}
	const glow, off = `,"effect":{"glow":{"strength":2}}`, `"effects":{"ground":{"glow":{"strength":0}}},`
	plain := lit("", "")
	if got := lit(glow, ""); plain == 0 || got <= plain {
		t.Errorf("%d red pixels with a glow, %d without", got, plain)
	}
	if got := lit(glow, off); got != plain {
		t.Errorf("%d red pixels in a room that turns the glow off, want %d", got, plain)
	}
}
