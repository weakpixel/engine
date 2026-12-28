//go:build ebitentest

package editor

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/formats/worldfile"
)

// TestWorldEditsDoNotFlicker: while an edit of the open world applies, every
// frame shows the room: an edit nobody sees (custom properties, a camera
// block) changes no pixel, and one that spawns the maps again (a tint) never
// leaves the room blank.
func TestWorldEditsDoNotFlicker(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+3] = 255, 255 // opaque red tiles
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	replace := func(text, old, new string) string {
		t.Helper()
		if !strings.Contains(text, old) {
			t.Fatalf("the world has no %s", old)
		}
		return strings.Replace(text, old, new, 1)
	}
	// Enough chunks in view that painting them again would take ticks.
	const side = 200
	cells := strings.TrimSuffix(strings.Repeat("0,", side*side), ",")
	base := replace(worldText(startAt, "[0]"), `"width":2,"height":1,"tiles":[0,1]`, fmt.Sprintf(`"width":%d,"height":%d,"tiles":[%s]`, side, side, cells))
	base = replace(base, `"size":{"x":64,"y":32}`, `"size":{"x":1600,"y":1600}`)
	const ground, start = `"kind":"tiles","tilesets":["t","u"]`, `"name":"Start",`

	tests := []struct {
		name, text string
		same       bool // no pixel changes
	}{
		{"world property", replace(base, `"version":0,`, `"version":0,"props":{"a":1},`), true},
		{"layer property", replace(base, ground, ground+`,"props":{"a":1}`), true},
		{"layer name", replace(base, ground, ground+`,"name":"Ground"`), true},
		{"room property", replace(base, start, start+`"props":{"a":1},`), true},
		{"room camera", replace(base, start, start+`"runtime/camera":{"zoom":{"mode":"fixed","value":2}},`), true},
		{"layer tint", replace(base, ground, ground+`,"tint":"#ff0000"`), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			files := worldFiles(t, base)
			files["t.png"] = &fstest.MapFile{Data: buf.Bytes()}
			f := newFixtureFS(t, Config{Path: "w.world.json#start"}, files)
			f.update()
			f.open(base)
			f.settleRooms()
			for range 40 { // every chunk in view is painted
				f.update()
			}
			screen := ebiten.NewImage(screenW, screenH)
			frame := func() (pix []byte, red int) {
				f.e.Draw(screen)
				pix = make([]byte, 4*screenW*screenH)
				screen.ReadPixels(pix)
				for i := 0; i < len(pix); i += 4 {
					if pix[i] > 200 {
						red++
					}
				}
				return pix, red
			}
			before, red := frame()
			if red == 0 {
				t.Fatal("the room does not show")
			}
			f.apply(tc.text)
			// Until the room and its map come from the new text, and some
			// frames more: a chunk painted again takes a few.
			file, err := worldfile.Decode([]byte(tc.text))
			if err != nil {
				t.Fatal(err)
			}
			for i, left := 0, 12; left > 0; i++ {
				if i == 5000 {
					t.Fatal("the map did not reload")
				}
				f.update()
				if room := f.s.world.maps["start"].room; room.Spawned() &&
					f.e.Stores().Maps().Get(room.Map().Handle).WorldDigest() == file.Digest() {
					left--
				}
				pix, n := frame()
				if n < red*9/10 {
					t.Fatalf("frame %d shows %d tile pixels, want about %d", i, n, red)
				}
				if tc.same && !bytes.Equal(pix, before) {
					t.Fatalf("frame %d differs from the one before the edit", i)
				}
			}
		})
	}
}
