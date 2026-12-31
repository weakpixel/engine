package game

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/render"
)

// TestSetLayout: the new size is there for the systems at once, Draw skips
// the frame whose image has the old size, and the old layout comes back.
func TestSetLayout(t *testing.T) {
	gate := &gateTool{draw: true}
	e := New(Config{NoAudio: true, InlineAssets: true, Width: 320, Height: 180, Tool: gate})
	defer e.Close()
	e.Layout(960, 640)
	screen := ebiten.NewImage(320, 180)
	e.Draw(screen)
	if gate.calls != 1 {
		t.Fatalf("the gate was asked %d times before SetLayout, want 1", gate.calls)
	}

	old := e.SetLayout(render.Layout{Width: 100, Height: 100, Integer: true})
	if want := (render.Layout{Width: 320, Height: 180}); old != want {
		t.Errorf("SetLayout returned %+v, want %+v", old, want)
	}
	if want := image.Pt(160, 106); e.screen.Size != want {
		t.Errorf("screen size %v right after SetLayout, want %v", e.screen.Size, want)
	}
	e.Draw(screen)
	if gate.calls != 1 {
		t.Error("Draw did not skip the image of the old size")
	}
	if w, h := e.Layout(960, 640); w != 160 || h != 106 {
		t.Errorf("Layout = %dx%d, want 160x106", w, h)
	}
	if !e.FrameChanged() {
		t.Error("another layout does not count as a changed frame")
	}
	e.Draw(ebiten.NewImage(160, 106))
	if gate.calls != 2 {
		t.Error("Draw still skips after Layout")
	}

	e.SetLayout(e.layout) // the same one again
	if e.layoutPending {
		t.Error("the layout in use counts as a change")
	}
	mustPanic(t, "game: SetLayout: width and height must be positive", func() { e.SetLayout(render.Layout{}) })
}
