package game

import (
	"strings"
	"testing"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/tilemap"
)

func mustLoadRoomData(t *testing.T, e *Engine, room, text string, opts tilemap.SpawnOptions) *Level {
	t.Helper()
	l, err := e.LoadRoomData("w.world.json", room, []byte(text), opts)
	if err != nil {
		t.Fatal(err)
	}
	tickUntil(t, e, func() bool { return l.Spawned() || l.Err() != nil }, func() {})
	if err := l.Err(); err != nil {
		t.Fatal(err)
	}
	return l
}

// TestLoadRoomData: the room comes from the given text, not from the file,
// and NoDocuments spawns its map alone.
func TestLoadRoomData(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, roomWorld(roomObjects)), nil)
	text := strings.Replace(roomWorld(roomObjects), `"position":{"x":-64,"y":32}`, `"position":{"x":-80,"y":40}`, 1)
	l := mustLoadRoomData(t, e, "start", text, tilemap.SpawnOptions{NoDocuments: true})
	if l.Maps()[0].Pos != (gfx.Vec2{X: -80, Y: 40}) {
		t.Errorf("map at %v, want the text's position", l.Maps()[0].Pos)
	}
	if len(l.Objects()) != 0 {
		t.Errorf("%d objects spawned with NoDocuments", len(l.Objects()))
	}
	l2 := mustLoadRoomData(t, e, "loft", text, tilemap.SpawnOptions{})
	if len(l2.Objects()) != 1 {
		t.Errorf("loft has %d objects, want 1", len(l2.Objects()))
	}
}

// TestSetWorldDataReloads: a new text reloads the loaded room maps in place,
// like a changed file; the same text reloads nothing.
func TestSetWorldDataReloads(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, roomWorld(roomObjects)), nil)
	text := roomWorld(roomObjects)
	l := mustLoadRoomData(t, e, "start", text, tilemap.SpawnOptions{NoDocuments: true})
	maps := e.Stores().Maps()
	h := l.Maps()[0].Map
	for range 3 { // the first SetWorldData may still reload what it started
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
	}
	v := maps.Generic().Version(asset.HandleOf[tilemap.Map](h.Ref))
	e.SetWorldData("w.world.json", []byte(text))
	for range 3 {
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
	}
	if got := maps.Generic().Version(asset.HandleOf[tilemap.Map](h.Ref)); got != v {
		t.Fatalf("the same text reloaded the map (version %d -> %d)", v, got)
	}
	e.SetWorldData("w.world.json", []byte(strings.Replace(text, `"tiles":[0,1]`, `"tiles":[1,1]`, 1)))
	tickUntil(t, e, func() bool { return maps.Get(h).Layers[0].Cells[0].Tile() == 2 }, func() {})
	en := l.Maps()[0].Layers[0]
	if !e.World().IsAlive(en) || ecs.GetComp[tilemap.TileLayer](e.World(), en).Map != h {
		t.Error("the reload respawned the layer")
	}
}

// TestLoadRoomDataWaitsForItsMap: a room whose text gains a layer while its
// map is the old one waits for the map built from the new text.
func TestLoadRoomDataWaitsForItsMap(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, roomWorld(roomObjects)), nil)
	old := mustLoadRoomData(t, e, "start", roomWorld(roomObjects), tilemap.SpawnOptions{NoDocuments: true})
	text := strings.Replace(roomWorld(roomObjects), `"mapLayers":[`, `"mapLayers":[{"kind":"tiles","id":"sky","layer":"back","tileset":"t","width":1,"height":1,"tiles":[0]},`, 1)
	e.UnloadLevel(old)
	l := mustLoadRoomData(t, e, "start", text, tilemap.SpawnOptions{NoDocuments: true})
	if n := len(l.Maps()[0].Layers); n != 2 {
		t.Fatalf("%d layers spawned, want sky and ground", n)
	}
}

func TestSetWorldDataPanics(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, roomWorld(roomObjects)), nil)
	mustPanic(t, "game: SetWorldData \"w.tmj\": want a .world.json world", func() { e.SetWorldData("w.tmj", nil) })
	bare := New(Config{NoAudio: true})
	defer bare.Close()
	mustPanic(t, "Config.FS is nil", func() { bare.SetWorldData("w.world.json", nil) })
}
