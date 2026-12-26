//go:build ebitentest

package editor

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"testing/fstest"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// TestPaintPreviewPixels: the stroke's tile shows in the viewport before
// the document changes, and an erased cell is tinted.
func TestPaintPreviewPixels(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+3] = 255, 255 // opaque red tiles
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	files := worldFiles(t, worldText(startAt, "[0]"))
	files["t.png"] = &fstest.MapFile{Data: buf.Bytes()}
	f := newFixtureFS(t, Config{Path: "w.world.json#start"}, files)
	f.update()
	f.open(worldText(startAt, "[0]"))
	f.settleRooms()
	f.update()
	f.unzoom()
	if err := f.s.SetBrush(Brush{Tool: PaintTiles, Layer: "ground", Stamp: TileStamp(worldfile.Tile{ID: 0})}); err != nil {
		t.Fatal(err)
	}
	f.stroke(past) // two cells right of the layer: no map tile there yet

	screen := ebiten.NewImage(screenW, screenH)
	f.s.drawPaint(screen)
	r := f.s.windowRect(f.s.world.cellRect(f.s.world.mustTileLayer(t, "ground"), image.Pt(3, 0)))
	at := screen.At(int(r.Min.X+r.Max.X)/2, int(r.Min.Y+r.Max.Y)/2)
	if c := color.RGBAModel.Convert(at).(color.RGBA); c.R < 200 || c.A < 200 {
		t.Errorf("preview pixel %v, want the red tile", c)
	}
	outside := screen.At(int(r.Max.X)+4, int(r.Max.Y)+4)
	if _, _, _, a := outside.RGBA(); a != 0 {
		t.Errorf("pixel next to the cell %v, want nothing drawn", outside)
	}

	// The stamp under the cursor shows before the click, see-through.
	if err := f.s.SetBrush(Brush{Tool: PaintTiles, Layer: "ground", Stamp: ids(2, 0, 0)}); err != nil {
		t.Fatal(err)
	}
	f.s.mouse.pos = f.e.Camera().WorldToScreen(gfx.Vec2{X: -44, Y: 52}, image.Pt(screenW, screenH)) // cell 2, 2
	hover := ebiten.NewImage(screenW, screenH)
	f.s.drawBrushHover(hover)
	for x := 1; x <= 4; x++ {
		r := f.s.windowRect(f.s.world.cellRect(f.s.world.mustTileLayer(t, "ground"), image.Pt(x, 2)))
		_, _, _, a := hover.At(int(r.Min.X+r.Max.X)/2, int(r.Min.Y+r.Max.Y)/2).RGBA()
		if want := x == 2 || x == 3; (a > 0) != want {
			t.Errorf("cell %d of the hover preview: alpha %d, want drawn %v", x, a, want)
		}
	}
}
