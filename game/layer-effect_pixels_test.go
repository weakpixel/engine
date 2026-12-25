//go:build ebitentest

package game

import (
	"image/color"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/worldmap"
	"github.com/weakpixel/engine/worldmap/worldfile"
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
// nothing is on the layer, and stops while the layer is hidden. A screen
// layer's does not: it goes with what is on it.
func TestEmptyLayerShaderPixels(t *testing.T) {
	files := roomFiles(t, strings.Replace(roomWorld(`[]`), `"effect":{"clear":"#00000000"}`,
		`"effect":{"shader":"green.kage","params":[1,0,0,0]}`, 1))
	files["green.kage"] = &fstest.MapFile{Data: []byte(kageParamGreen)}
	e := New(Config{NoAudio: true, InlineAssets: true, FS: files, ScreenLayers: []worldmap.ScreenLayer{
		{ID: "pause", Effect: &worldfile.Effect{Shader: "green.kage", Params: [4]float32{1}}},
	}})
	t.Cleanup(e.Close)
	green := func() bool {
		e.Update()
		w, h := e.Layout(0, 0)
		screen := ebiten.NewImage(w, h)
		defer screen.Deallocate()
		e.Draw(screen)
		return rgba(screen, 0, 0).G == 255
	}
	if green() {
		t.Error("the effect of an empty screen layer shows")
	}
	mustLoadRoom(t, e, "w.world.json", "start")
	if !green() {
		t.Error("the effect of an empty world layer does not show")
	}
	e.SetWorldLayerVisible("fx", false)
	if green() {
		t.Error("the effect of a hidden layer shows")
	}
}
