//go:build ebitentest

package editor

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/runtime/room"
)

// TestPreviewTransitionDraws: while a dissolve uncovers the new room the view
// holds pixels of both rooms, and afterwards it is as before.
func TestPreviewTransitionDraws(t *testing.T) {
	text := strings.Replace(rowText(), `{"id":"actors","kind":"objects"}`, `{"id":"actors","kind":"objects","effect":{"clear":"#ff0000"}}`, 1)
	text = strings.Replace(text, `{"id":"loft",`, `{"id":"loft","effects":{"actors":{"clear":"#0000ff"}},`, 1)
	files := worldFiles(t, text)
	files["global/dissolve.kage"] = &fstest.MapFile{Data: []byte(`//kage:unit pixels

package main

var Params vec4

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	if Params.w == 0 || fract(src.x/8) < Params.x {
		return imageSrc1At(src)
	}
	return imageSrc0At(src)
}
`)}
	f := newFixtureFS(t, Config{Path: "w.world.json#start"}, files)
	d := room.Install(f.e, room.Config{})
	d.RegisterTimed("dissolve", room.Shader(f.e, "global/dissolve.kage"), 0, 0.4)
	f.update()
	f.open(text)
	f.settleRooms()
	f.settle()
	now := time.Now()
	f.s.now = func() time.Time { return now }
	shown := func() (red, blue, other int) {
		f.s.Invalidate() // an unchanged frame is not drawn again
		f.update()
		now = now.Add(50 * time.Millisecond)
		screen := ebiten.NewImage(screenW, screenH)
		defer screen.Deallocate()
		f.e.Draw(screen)
		pix := make([]byte, 4*screenW*screenH)
		screen.ReadPixels(pix)
		for i := 0; i < len(pix); i += 4 {
			switch {
			case pix[i] == 255 && pix[i+2] == 0:
				red++
			case pix[i] == 0 && pix[i+2] == 255:
				blue++
			default:
				other++
			}
		}
		return red, blue, other
	}
	if red, blue, other := shown(); blue+other != 0 || red == 0 {
		t.Fatalf("before: %d red, %d blue, %d other pixels", red, blue, other)
	}
	if err := f.s.PreviewTransition("dissolve", "loft"); err != nil {
		t.Fatal(err)
	}
	both := false
	for range 8 {
		red, blue, other := shown()
		both = both || red > 0 && blue > 0
		if other != 0 {
			t.Errorf("%d pixels of neither room", other)
		}
	}
	if !both {
		t.Error("no frame shows both rooms")
	}
	for range 5 {
		shown()
	}
	if red, blue, _ := shown(); blue != 0 || red == 0 || len(f.e.Post().Passes) != 0 {
		t.Errorf("after: %d red, %d blue pixels, %d passes", red, blue, len(f.e.Post().Passes))
	}
}
