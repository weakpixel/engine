package game

import (
	"strings"
	"testing"
	"time"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/tilemap"
)

func mustLoadRoomData(t *testing.T, e *Engine, room, text string, opts tilemap.SpawnOptions) *Room {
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
// and NoObjects spawns its map alone.
func TestLoadRoomData(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, roomWorld(roomObjects)), nil)
	text := strings.Replace(roomWorld(roomObjects), `"position":{"x":-64,"y":32}`, `"position":{"x":-80,"y":40}`, 1)
	l := mustLoadRoomData(t, e, "start", text, tilemap.SpawnOptions{NoObjects: true})
	if l.Map().Pos != (gfx.Vec2{X: -80, Y: 40}) {
		t.Errorf("map at %v, want the text's position", l.Map().Pos)
	}
	if len(l.Objects()) != 0 {
		t.Errorf("%d objects spawned with NoObjects", len(l.Objects()))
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
	l := mustLoadRoomData(t, e, "start", text, tilemap.SpawnOptions{NoObjects: true})
	maps := e.Stores().Maps()
	h := l.Map().Handle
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
	en := l.Map().Layers[0]
	if !e.World().IsAlive(en) || ecs.GetComp[tilemap.TileLayer](e.World(), en).Map != h {
		t.Error("the reload respawned the layer")
	}
}

// TestLoadRoomDataWaitsForItsMap: a room whose text gains a layer while its
// map is the old one waits for the map built from the new text.
func TestLoadRoomDataWaitsForItsMap(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, roomWorld(roomObjects)), nil)
	old := mustLoadRoomData(t, e, "start", roomWorld(roomObjects), tilemap.SpawnOptions{NoObjects: true})
	text := strings.Replace(roomWorld(roomObjects), `{"id":"ground",`, `{"id":"sky","kind":"tiles","tilesets":["t"]},{"id":"ground",`, 1)
	e.UnloadRoom(old)
	l := mustLoadRoomData(t, e, "start", text, tilemap.SpawnOptions{NoObjects: true})
	if n := len(l.Map().Layers); n != 2 {
		t.Fatalf("%d layers spawned, want sky and ground", n)
	}
}

// TestReplaceRoomData: with decode workers, the old room shows until the new
// one spawns: every tick has exactly one of them, and the new one has the
// new text's settings although the old map was still loaded.
func TestReplaceRoomData(t *testing.T) {
	e := New(Config{NoAudio: true, Workers: 2, FS: roomFiles(t, roomWorld(roomObjects))})
	t.Cleanup(e.Close)
	opts := tilemap.SpawnOptions{NoObjects: true}
	load := func(old *Room, opacity string) *Room {
		text := strings.Replace(roomWorld(roomObjects), `{"id":"ground",`, `{"id":"ground","opacity":`+opacity+`,`, 1)
		r, err := e.ReplaceRoomData(old, "w.world.json", "start", []byte(text), opts)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	view := ecs.NewView1[tilemap.TileLayer](e.World())
	layers := func() (n int, tint gfx.Color) {
		for _, tl := range view.Each() {
			n, tint = n+1, tl.Tint
		}
		return n, tint
	}
	settle := func(r *Room, want int) {
		t.Helper()
		for range 2000 {
			if err := e.Update(); err != nil {
				t.Fatal(err)
			}
			if n, _ := layers(); want > 0 && n != want {
				t.Fatalf("%d layers while the room is replaced, want %d", n, want)
			}
			if r.Spawned() {
				return
			}
			time.Sleep(100 * time.Microsecond) // the workers decode
		}
		t.Fatalf("the room did not spawn: %v", r.Err())
	}

	r := load(nil, "1")
	settle(r, 0)
	n, full := layers()
	if n == 0 {
		t.Fatal("the room has no layers")
	}
	for i := range 20 {
		opacity := []string{"0.2", "1"}[i%2]
		old := r
		r = load(old, opacity)
		if i%5 == 0 { // edited again before it spawned
			r = load(load(r, "0.5"), opacity)
		}
		settle(r, n)
		if _, tint := layers(); (tint == full) != (opacity == "1") {
			t.Fatalf("round %d: tint %v with opacity %s: the room spawned from the old text", i, tint, opacity)
		}
		if !old.Unloaded() || len(e.Rooms()) != 1 {
			t.Fatalf("round %d: old unloaded %v, %d rooms", i, old.Unloaded(), len(e.Rooms()))
		}
	}

	// Unloading the new room before it spawned takes the old one along.
	next := load(r, "0.3")
	e.UnloadRoom(next)
	if n, _ := layers(); n != 0 || !r.Unloaded() || len(e.Rooms()) != 0 {
		t.Errorf("after unloading the new room: %d layers, old unloaded %v", n, r.Unloaded())
	}
}

func TestSetWorldDataPanics(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, roomWorld(roomObjects)), nil)
	mustPanic(t, "game: SetWorldData \"w.json\": want a .world.json world", func() { e.SetWorldData("w.json", nil) })
	bare := New(Config{NoAudio: true})
	defer bare.Close()
	mustPanic(t, "Config.FS is nil", func() { bare.SetWorldData("w.world.json", nil) })
}
