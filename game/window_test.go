package game

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// TestWindowEnumsMatchEbiten checks the conversions of window-ebiten.go: the
// game's modes are Ebiten's by value.
func TestWindowEnumsMatchEbiten(t *testing.T) {
	pairs := []struct {
		name      string
		got, want int
	}{
		{"CursorVisible", int(CursorVisible), int(ebiten.CursorModeVisible)},
		{"CursorHidden", int(CursorHidden), int(ebiten.CursorModeHidden)},
		{"CursorCaptured", int(CursorCaptured), int(ebiten.CursorModeCaptured)},
		{"ShapeDefault", int(CursorShapeDefault), int(ebiten.CursorShapeDefault)},
		{"ShapeText", int(CursorShapeText), int(ebiten.CursorShapeText)},
		{"ShapeCrosshair", int(CursorShapeCrosshair), int(ebiten.CursorShapeCrosshair)},
		{"ShapePointer", int(CursorShapePointer), int(ebiten.CursorShapePointer)},
		{"ShapeEWResize", int(CursorShapeEWResize), int(ebiten.CursorShapeEWResize)},
		{"ShapeNSResize", int(CursorShapeNSResize), int(ebiten.CursorShapeNSResize)},
		{"ShapeNESWResize", int(CursorShapeNESWResize), int(ebiten.CursorShapeNESWResize)},
		{"ShapeNWSEResize", int(CursorShapeNWSEResize), int(ebiten.CursorShapeNWSEResize)},
		{"ShapeMove", int(CursorShapeMove), int(ebiten.CursorShapeMove)},
		{"ShapeNotAllowed", int(CursorShapeNotAllowed), int(ebiten.CursorShapeNotAllowed)},
		{"ResizingDisabled", int(ResizingDisabled), int(ebiten.WindowResizingModeDisabled)},
		{"ResizingOnlyFullscreen", int(ResizingOnlyFullscreen), int(ebiten.WindowResizingModeOnlyFullscreenEnabled)},
		{"ResizingEnabled", int(ResizingEnabled), int(ebiten.WindowResizingModeEnabled)},
	}
	for _, p := range pairs {
		if p.got != p.want {
			t.Errorf("%s = %d, Ebiten has %d", p.name, p.got, p.want)
		}
	}
}

func TestMemoryWindowRemembers(t *testing.T) {
	w := NewMemoryWindow(320, 180)
	w.SetPosition(10, 20)
	w.SetFullscreen(true)
	w.Maximize()
	w.SetDecorated(false)
	w.SetCursorMode(CursorCaptured)
	if x, y := w.Position(); x != 10 || y != 20 {
		t.Errorf("Position = %d,%d", x, y)
	}
	if !w.Fullscreen() || !w.Maximized() || w.Decorated() || w.CursorMode() != CursorCaptured {
		t.Error("a MemoryWindow must return what was set")
	}
	w.Restore()
	if w.Maximized() || w.Minimized() {
		t.Error("Restore must clear Maximize")
	}
	if !w.Vsync() {
		t.Error("vsync is on by default, like Ebiten")
	}
}

func TestEngineWindowDefaults(t *testing.T) {
	win := NewMemoryWindow(1, 1)
	e := New(Config{NoAudio: true, InlineAssets: true, Window: win})
	defer e.Close()
	if e.Window() != Window(win) {
		t.Error("Config.Window must be the engine's window")
	}
	if e.InTool() {
		t.Error("no tool attached")
	}
}
