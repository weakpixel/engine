//go:build ebitentest

package editor

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// TestRoomLabelsDraw: the overview writes on the label's plate, and a room
// view has no labels.
func TestRoomLabelsDraw(t *testing.T) {
	f := labelFixture(t, labelRoom("a", "Forest", 0, 0, 160, 96))
	plate := f.s.roomLabels()[0].rect
	lit := func() (n int) {
		screen := ebiten.NewImage(screenW, screenH)
		f.s.drawRooms(screen)
		pix := make([]byte, 4*screenW*screenH)
		screen.ReadPixels(pix)
		for y := int(plate.Min.Y); y < int(plate.Max.Y); y++ {
			for x := int(plate.Min.X); x < int(plate.Max.X); x++ {
				if pix[4*(y*screenW+x)] > 150 {
					n++
				}
			}
		}
		return n
	}
	if n := lit(); n < 50 {
		t.Errorf("%d light pixels on the label, want its text", n)
	}
	f.s.world.room = "a"
	f.s.cfg.Screen = image.Pt(40*screenW, 40*screenH) // the camera's frame is outside of the picture
	if n := lit(); n != 0 {
		t.Errorf("%d light pixels in the room view, want no label", n)
	}
}
