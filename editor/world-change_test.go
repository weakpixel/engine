package editor

import (
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/room"
	"github.com/weakpixel/engine/runtime/tilemap"
)

// insertLayer puts an objects layer above "actors", which moves the bands of
// the tile layers.
func insertLayer(t *testing.T, text string) string {
	t.Helper()
	const actors = `{"id":"actors","kind":"objects"},`
	next := strings.Replace(text, actors, actors+`{"id":"extra","kind":"objects"},`, 1)
	if next == text {
		t.Fatal("no layer inserted")
	}
	return next
}

// tileBand returns the render layer of the first tile layer of a room's map.
func (f *fixture) tileBand(room string) int16 {
	f.t.Helper()
	return ecs.GetComp[tilemap.TileLayer](f.e.World(), f.s.world.maps[room].room.Map().Layers[0]).Layer
}

// TestWorldApplyLayersAndTiles: one text that changes the layers and a room's
// tiles spawns every room's map again, that room's too.
func TestWorldApplyLayersAndTiles(t *testing.T) {
	f := worldFixture(t, "w.world.json", worldText(startAt, "[0]"))
	f.settleRooms()
	start, loft := f.tileBand("start"), f.tileBand("loft")
	f.apply(insertLayer(t, worldText(startAt, "[2]")))
	f.settleRooms()
	if a, b := f.tileBand("start"), f.tileBand("loft"); a != start+100 || b != loft+100 {
		t.Errorf("tile layers %d and %d, want %d and %d", a, b, start+100, loft+100)
	}
}

// TestStopReplacesTheDirectorsRooms: after a Play that entered its rooms the
// session spawns its own maps, from the text as it is now.
func TestStopReplacesTheDirectorsRooms(t *testing.T) {
	f, d := playFixture(t, room.Config{}, heroObject(56, 16))
	band := f.tileBand("start")
	f.s.Play()
	f.updates(6)
	played := d.Current()
	if played == nil {
		t.Fatal("Play entered no room")
	}
	f.apply(insertLayer(t, rowText(heroObject(56, 16))))
	f.updates(3)
	f.s.Stop()
	f.updates(3)
	f.settleRooms()
	if f.s.world.maps["start"].room == played {
		t.Error("the director's room stayed")
	}
	if got := f.tileBand("start"); got != band+100 {
		t.Errorf("tile layer %d, want %d", got, band+100)
	}
}

// TestWorldApplyWithInvalidRoom: an invalid other room does not block edits,
// and not the one that repairs it.
func TestWorldApplyWithInvalidRoom(t *testing.T) {
	good := func(x float32) string { return worldText(startAt, "[0]", worldObject("hero", "actors", x, 0, 2)) }
	broken := func(x float32) string { return strings.Replace(good(x), `"tiles":[0]}`, `"tiles":[0,0]}`, 1) }
	if broken(10) == good(10) {
		t.Fatal("the room is not broken")
	}
	f := worldFixture(t, "w.world.json#start", good(10))
	if err := f.s.Open([]byte(broken(10))); err != nil {
		t.Fatal(err)
	}
	f.apply(broken(20))
	if p := f.pos("hero"); p != (gfx.Vec2{X: -44, Y: 32}) {
		t.Errorf("hero at %v", p)
	}
	f.apply(good(20))
	f.settleRooms()
	if m := f.s.world.maps["loft"]; m == nil || !m.room.Spawned() {
		t.Error("the repaired room did not spawn")
	}
}

// TestScreenSpaceHandles: the resize knobs and the motion knob of a
// ScreenSpace object are on the art as it is shown, and drags write screen
// pixels.
func TestScreenSpaceHandles(t *testing.T) {
	for _, tt := range []struct {
		name string
		cfg  Config
		zoom float32
	}{{"prefab stage", Config{Stage: &Stage{}}, 1}, {"scene", Config{}, 2}} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, tt.cfg)
			hud := strings.Replace(panel("hud", 100, 100, 40, 20, 0, 0), `"components":{`,
				`"components":{"ScreenSpace":{},"TweenMotion":{"Value":{"X":60,"Y":0},"Relative":true,"Seconds":1},`, 1)
			f.open(doc(hud))
			f.settle()
			f.e.Camera().Zoom = tt.zoom
			f.update()
			f.s.Select("hud")
			shown := func(x, y float32) gfx.Vec2 { // screen pixels -> cursor
				p := f.s.objectWorldPoint(f.entity("hud"), gfx.Vec2{X: x, Y: y})
				return f.e.Camera().WorldToScreen(p, f.s.screenSize())
			}
			r, _ := f.s.Bounds("hud")
			ks, _, ok := f.s.shownNineSliceKnobs()
			if wr := f.s.windowRect(r); !ok || ks[0].at != nineSliceKnobs(wr)[0].at {
				t.Fatalf("first knob at %v, the art at %v", ks[0].at, wr)
			}
			if at, ok := f.s.motionKnob(); !ok || at.Sub(f.e.LogicalToWindow(shown(160, 100))).Len() > 0.01 {
				t.Errorf("motion knob at %v %v", at, ok)
			}
			f.gesture(shown(140, 110), shown(150, 110), shown(160, 110))
			if size, pos := f.nineSlice("hud").Size, f.pos("hud"); size != v2(60, 20) || pos != v2(100, 100) {
				t.Errorf("after the drag: size %v at %v, want (60, 20) at (100, 100)", size, pos)
			}
		})
	}
}
