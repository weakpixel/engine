//go:build ebitentest

package editor

import (
	"image/color"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// TestOpenBordersDraw: the overview marks the shared edge of two open rooms,
// and nothing in a world without open borders.
func TestOpenBordersDraw(t *testing.T) {
	const layers = `"layers":[{"id":"main","kind":"objects"}],"tilesets":[],"rooms":[
		{"id":"a","position":{"x":0,"y":0},"size":{"x":32,"y":32},"objects":[]},
		{"id":"b","position":{"x":32,"y":0},"size":{"x":32,"y":32},"objects":[]}]}`
	closed := `{"format":"weakpixel.world","version":0,"defaultRoom":"a","tileSize":{"x":8,"y":8},` + layers
	open := strings.Replace(closed, `"version":0,`, `"version":0,"borders":"open",`, 1)
	marked := func(text string, c color.RGBA) (n int) {
		f := newFixtureFS(t, Config{Path: "w.world.json"}, worldFiles(t, text))
		f.update()
		f.open(text)
		f.settleRooms()
		f.update()
		screen := ebiten.NewImage(screenW, screenH)
		f.e.Draw(screen)
		f.s.DrawFinal(f.e, screen)
		pix := make([]byte, 4*screenW*screenH)
		screen.ReadPixels(pix)
		for i := 0; i < len(pix); i += 4 {
			if pix[i] == c.R && pix[i+1] == c.G && pix[i+2] == c.B {
				n++
			}
		}
		return n
	}
	if n := marked(closed, openBorderColor); n != 0 {
		t.Errorf("%d pixels marked with closed borders", n)
	}
	if n := marked(open, openBorderColor); n == 0 {
		t.Error("the open border is not marked")
	}
	if n := marked(strings.Replace(open, `"open"`, `"slide"`, 1), slideBorderColor); n == 0 {
		t.Error("the sliding border is not marked")
	}
}
