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
