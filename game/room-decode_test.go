package game

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/weakpixel/ecs"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/tilemap"
)

// gradualRoom starts loading a room of 10 objects gradually, with a budget
// so small that every tick reads one piece of an object.
func gradualRoom(t *testing.T, world string) (*Engine, *Room) {
	t.Helper()
	m := mapFiles(t)
	fsys := fstest.MapFS{"w.world.json": {Data: []byte(world)}, "t.tsj": m["t.tsj"], "t.png": m["t.png"]}
	e := New(Config{NoAudio: true, CommitBudget: time.Nanosecond, FS: fsys, OnAssetError: func(error) {}})
	t.Cleanup(e.Close)
	r, err := e.LoadRoom("w.world.json", "r0", tilemap.SpawnOptions{Gradual: true})
	if err != nil {
		t.Fatal(err)
	}
	tickUntil(t, e, func() bool { return r.world.decoder != nil || r.Err() != nil }, func() { time.Sleep(time.Millisecond) })
	return e, r
}

func countSprites(e *Engine) int {
	n := 0
	for range ecs.NewView1[gfx.Sprite](e.World()).Each() {
		n++
	}
	return n
}

// TestLoadRoomGradual: the objects are read over several ticks and appear in
// one.
func TestLoadRoomGradual(t *testing.T) {
	e, r := gradualRoom(t, benchWorld(1, 10))
	ticks := 0
	for !r.Spawned() {
		if n := countSprites(e); n != 0 || r.Done() {
			t.Fatalf("tick %d: %d objects exist, done %v, before the room spawned", ticks, n, r.Done())
		}
		if ticks++; ticks > 100 {
			t.Fatal("the room does not spawn")
		}
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
	}
	// Every object is checked, then decoded.
	if ticks < 15 {
		t.Errorf("spawned after %d ticks, want one for each piece of 10 objects", ticks)
	}
	if n := countSprites(e); n != 10 || r.Err() != nil {
		t.Errorf("%d objects, error %v", n, r.Err())
	}
}

func TestRoomHurry(t *testing.T) {
	e, r := gradualRoom(t, benchWorld(1, 10))
	r.Hurry()
	if err := e.Update(); err != nil {
		t.Fatal(err)
	}
	if n := countSprites(e); !r.Spawned() || n != 10 {
		t.Errorf("spawned %v with %d objects in the tick after Hurry", r.Spawned(), n)
	}
}

// TestLoadRoomGradualErrors: a bad object fails the room and leaves nothing.
func TestLoadRoomGradualErrors(t *testing.T) {
	e, r := gradualRoom(t, strings.Replace(benchWorld(1, 10), `"id":"o7","layer":"actors","components":{`, `"id":"o7","layer":"actors","components":{"Nope":{},`, 1))
	tickUntil(t, e, func() bool { return r.Err() != nil }, func() {})
	if !strings.Contains(r.Err().Error(), "component Nope is not registered") || !r.Done() || r.Spawned() {
		t.Errorf("error %v, done %v, spawned %v", r.Err(), r.Done(), r.Spawned())
	}
	if n := countSprites(e); n != 0 {
		t.Errorf("%d objects left", n)
	}
}

// TestUnloadRoomGradual: a room may unload while its objects are read.
func TestUnloadRoomGradual(t *testing.T) {
	e, r := gradualRoom(t, benchWorld(1, 10))
	e.UnloadRoom(r)
	for range 30 {
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
	}
	if n := countSprites(e); n != 0 {
		t.Errorf("%d objects of an unloaded room", n)
	}
}
