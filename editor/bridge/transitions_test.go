package bridge

import (
	"fmt"
	"testing"

	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/runtime/room"
)

// TestTransitions: the bridge lists the game's transitions after "ready", and
// again when a world opens after the game registered others.
func TestTransitions(t *testing.T) {
	f := worldFixture(t, "w.world.json")
	d := room.Install(f.e, room.Config{Default: "cut"})
	f.recv(`{"type":"status"}`)
	want := func(when, names string) {
		t.Helper()
		got := f.host.take("transitions")
		if len(got) != 1 || fmt.Sprint(got[0]["names"]) != names || got[0]["default"] != "cut" {
			t.Errorf("%s: %v, want %s", when, got, names)
		}
	}
	want("ready", "[fade cut]")
	d.Register("iris", room.Cut())
	f.recv(textMsg("open", "w.world.json#start", bridgeWorld(`{"x":0,"y":0}`)))
	want("another one", "[fade cut iris]")
	f.recv(textMsg("document", "", bridgeWorld(`{"x":0,"y":0}`)))
	if got := f.host.take("transitions"); len(got) != 0 {
		t.Errorf("sent again unchanged: %v", got)
	}
}

func TestNoTransitions(t *testing.T) {
	f := worldFixture(t, "w.world.json")
	f.recv(`{"type":"status"}`)
	if got := f.host.take("transitions"); len(got) != 1 || fmt.Sprint(got[0]["names"]) != "[]" {
		t.Errorf("without a director: %v, want an empty list", got)
	}
}

func TestPreviewTransitionMessage(t *testing.T) {
	f := worldFixture(t, "w.world.json")
	var frames []room.Frame
	room.Install(f.e, room.Config{}).Register("probe", room.Func(func(fr *room.Frame) { frames = append(frames, *fr) }))
	f.recv(textMsg("open", "w.world.json#start", bridgeWorld(`{"x":40,"y":0}`)))
	for range 5 {
		f.recv(`{"type":"status"}`) // the room maps spawn
	}
	f.recv(`{"type":"previewTransition","name":"probe","target":"loft"}`)
	if got := f.host.take("error"); len(got) != 0 {
		t.Fatalf("errors %v", got)
	}
	if len(frames) == 0 || frames[0].From != "start" || frames[0].To != "loft" {
		t.Errorf("frames %+v, want start to loft", frames)
	}
	f.recv(`{"type":"previewTransition","name":"nope"}`)
	if got := f.host.take("error"); len(got) != 1 || got[0]["message"] != `bridge: previewTransition: room: unknown transition "nope"` {
		t.Errorf("unknown name: %v", got)
	}
}

// TestCollisionLayers: the bridge lists the names of the collision layers
// after "ready", and again when a world opens after the game named others.
func TestCollisionLayers(t *testing.T) {
	name := func(n int, name string) {
		collision.NameLayers(map[collision.Layers]string{collision.Layer(n): name})
		t.Cleanup(func() { collision.NameLayers(map[collision.Layers]string{collision.Layer(n): ""}) })
	}
	f := worldFixture(t, "w.world.json")
	want := func(when, names string) {
		t.Helper()
		got := f.host.take("collisionLayers")
		if len(got) != 1 || fmt.Sprint(got[0]["names"]) != names {
			t.Errorf("%s: %v, want %s", when, got, names)
		}
	}
	name(4, "wall")
	f.recv(`{"type":"status"}`)
	want("ready", "[wall]")
	name(1, "player")
	f.recv(textMsg("open", "w.world.json#start", bridgeWorld(`{"x":0,"y":0}`)))
	want("another one", "[player wall]")
	f.recv(textMsg("document", "", bridgeWorld(`{"x":0,"y":0}`)))
	if got := f.host.take("collisionLayers"); len(got) != 0 {
		t.Errorf("sent again unchanged: %v", got)
	}
}
