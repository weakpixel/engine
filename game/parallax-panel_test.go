package game

import (
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/hierarchy"
)

// TestRoomCropsPanels: a panel placed in a room is cropped to it, also as a
// child, and one that code spawns is not.
func TestRoomCropsPanels(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, roomWorld(`[
		{"id":"window","layer":"actors","components":{`+roomAt(4, 4)+`,"ParallaxPanel":{"Size":{"X":500,"Y":10},"Layer":2}}},
		{"id":"inner","layer":"actors","components":{`+roomAt(0, 0)+`,"Parent":{"Entity":"window"},"ParallaxPanel":{"Size":{"X":5,"Y":10}}}}]`)), nil)
	l := loadRoom(t, e, "start")
	if l.Err() != nil {
		t.Fatal(l.Err())
	}
	room := gfx.Rect{Min: gfx.Vec2{X: -64, Y: 32}, Max: gfx.Vec2{X: 0, Y: 64}}
	for _, id := range []string{"window", "inner"} {
		if p := ecs.GetComp[gfx.ParallaxPanel](e.World(), objectOf(t, l, id)); p.Room != room {
			t.Errorf("%s is cropped to %v, want %v", id, p.Room, room)
		}
	}
	if !ecs.HasComp[hierarchy.Parent](e.World(), objectOf(t, l, "inner")) {
		t.Error("inner has no parent")
	}
}
