package editor

import (
	"image"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
)

// TestScreenLayerInRoom: the room view shows what is on a screen layer in the
// camera frame, a drag writes screen pixels, and an object that changes
// between a screen layer and another one, or whose layer does, is placed again.
func TestScreenLayerInRoom(t *testing.T) {
	text := func(layer string, screen bool) string {
		s := worldText(startAt, "[0]", worldObject("hud", layer, 10, 5, 3))
		if screen {
			s = strings.Replace(s, `{"id":"actors",`, `{"id":"actors","screen":true,`, 1)
		}
		return strings.Replace(s, `"defaultRoom"`, `"camera":{"zoom":{"mode":"fixed","value":2}},"defaultRoom"`, 1)
	}
	f := newFixtureFS(t, Config{Path: "w.world.json#start", Screen: image.Pt(80, 40)}, worldFiles(t, text("actors", true)))
	f.update()
	f.open(text("actors", true))
	f.settleRooms()

	check := func(when string, screen bool, pos gfx.Vec2) {
		t.Helper()
		f.update()
		if got := ecs.HasComp[gfx.ScreenSpace](f.e.World(), f.entity("hud")); got != screen || f.pos("hud") != pos {
			t.Errorf("%s: ScreenSpace %v at %v, want %v at %v", when, got, f.pos("hud"), screen, pos)
		}
	}
	check("on the screen layer", true, v2(10, 5))
	if layers := f.s.WorldLayerList(); layers[0].Screen || !layers[1].Screen {
		t.Errorf("layers %+v", layers)
	}

	// The room is 64x32 at (-64, 32), and at zoom 2 a screen shows 40x20 of it:
	// the frame starts at (-52, 38), and a logical pixel is half a unit.
	q := ecs.GetResource[render.Queue](f.e.World())
	var item *render.Item
	for i := range q.Len() {
		if it := q.At(i); it.Layer == 103 {
			item = it
		}
	}
	if item == nil || item.Space != render.WorldSpace || item.Pos != v2(-47, 40.5) || item.Scale != v2(0.5, 0.5) {
		t.Fatalf("the object draws as %+v, want it at (-47, 40.5) at half size", item)
	}
	cursor := func(x, y float32) gfx.Vec2 { return f.e.Camera().WorldToScreen(v2(x, y), f.s.screenSize()) }
	f.gesture(cursor(-46.5, 41), cursor(-44.5, 41), cursor(-41.5, 41))
	check("dragged by 5 units", true, v2(20, 5))
	if got := f.s.ScreenPos(v2(-47, 40.5)); got != v2(10, 5) {
		t.Errorf("ScreenPos = %v, want (10, 5)", got)
	}

	f.apply(text("back", true))
	check("moved to a world layer", false, v2(-54, 37))
	f.apply(text("actors", true))
	check("moved back", true, v2(10, 5))
	f.apply(text("actors", false))
	check("the layer left the screen", false, v2(-54, 37))
	f.apply(text("actors", true))
	check("the layer is on the screen again", true, v2(10, 5))
	f.s.Play()
	f.update()
	f.s.Stop()
	check("after Play", true, v2(10, 5))
}
