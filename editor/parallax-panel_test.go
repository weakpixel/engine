package editor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
)

// parallaxPanel is an object whose ParallaxPanel has the given size and shows
// box.png (16x8).
func parallaxPanel(id string, x, y, w, h float32) string {
	return fmt.Sprintf(`{"id":%q,"components":{"Transform":{"Pos":{"X":%g,"Y":%g}},"ParallaxPanel":{"Size":{"X":%g,"Y":%g},"Image1":"box.png"}}}`, id, x, y, w, h)
}

func (f *fixture) parallax(id string) *gfx.ParallaxPanel {
	return ecs.GetComp[gfx.ParallaxPanel](f.e.World(), f.entity(id))
}

// TestParallaxPanelResize: the panel is picked by its whole frame and has the
// resize knobs of a NineSlice.
func TestParallaxPanelResize(t *testing.T) {
	f, px := gizmoFixture(t, parallaxPanel("p", 100, 100, 40, 20), parallaxPanel("q", 200, 100, 0, 0))
	if r, _ := f.s.Bounds("p"); r != (gfx.Rect{Min: v2(100, 100), Max: v2(140, 120)}) {
		t.Errorf("Bounds(p) = %v", r)
	}
	if r, _ := f.s.Bounds("q"); r != (gfx.Rect{Min: v2(200, 100), Max: v2(216, 108)}) {
		t.Errorf("Bounds(q) = %v, want the image's size", r)
	}
	if id, _ := f.s.Pick(v2(135, 118)); id != "p" {
		t.Errorf("picked %q, want p", id)
	}
	f.s.Select("p")
	f.gesture(px(100, 110), px(90, 110))
	if p := f.parallax("p"); p.Size != v2(50, 20) || f.pos("p") != v2(90, 100) {
		t.Errorf("Size %v at %v, want (50, 20) at (90, 100)", p.Size, f.pos("p"))
	}
	if f.edits() != 2 {
		t.Fatalf("%d edits, want Transform and ParallaxPanel", f.edits())
	}
	ed := f.lastEdit()
	if ed.Component != "ParallaxPanel" || !strings.Contains(string(ed.JSON), `"Size":{"X":50,"Y":20}`) || strings.Contains(string(ed.JSON), "Scrolled") {
		t.Errorf("edit %s %s", ed.Component, ed.JSON)
	}
}

// TestParallaxPanelCrop: a panel in the open room is cropped to it, also
// after the room or the panel changes.
func TestParallaxPanelCrop(t *testing.T) {
	object := func(w float32) string {
		return strings.Replace(parallaxPanel("p", 4, 4, w, 20), `"components"`, `"layer":"actors","components"`, 1)
	}
	text := worldText(startAt, "[0]", object(40))
	f := worldFixture(t, "w.world.json#start", text)
	want := func(when string, room gfx.Rect) {
		t.Helper()
		if got := f.parallax("p").Room; got != room {
			t.Errorf("%s: cropped to %v, want %v", when, got, room)
		}
	}
	want("opened", gfx.Rect{Min: v2(-64, 32), Max: v2(0, 64)})
	f.apply(worldText(startAt, "[0]", object(30)))
	f.settleRooms()
	want("panel changed", gfx.Rect{Min: v2(-64, 32), Max: v2(0, 64)})
	f.apply(strings.Replace(worldText(startAt, "[0]", object(30)), `"size":{"x":64,"y":32}`, `"size":{"x":80,"y":32}`, 1))
	f.settleRooms()
	want("room resized", gfx.Rect{Min: v2(-64, 32), Max: v2(16, 64)})
}
