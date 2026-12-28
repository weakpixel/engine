package game

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/runtime/tilemap"
)

// benchWorld is a world of n rooms, each with a 32x32 tile layer and
// objects sprites, as a large hand-made world would have.
func benchWorld(n, objects int) string {
	tiles := strings.TrimSuffix(strings.Repeat("1,", 32*32), ",")
	var rooms []string
	for i := range n {
		var objs []string
		for j := range objects {
			objs = append(objs, fmt.Sprintf(`{"id":"o%d","layer":"actors","components":{%s,%s}}`, j, roomAt(j, j), roomSprite(0)))
		}
		rooms = append(rooms, fmt.Sprintf(`{"id":"r%d","position":{"x":%d,"y":0},"size":{"x":256,"y":256},"layers":{
			"ground":{"width":32,"height":32,"tiles":[%s]}},"objects":[%s]}`,
			i, i*256, tiles, strings.Join(objs, ",")))
	}
	return `{"format":"weakpixel.world","version":0,"defaultRoom":"r0","tileSize":{"x":8,"y":8},
	"layers":[{"id":"ground","kind":"tiles","tilesets":["t"]},{"id":"actors","kind":"objects","ySort":true}],"tilesets":[{"id":"t","source":"t.tsj"}],
	"rooms":[` + strings.Join(rooms, ",") + `]}`
}

// BenchmarkLoadRoom loads, spawns and unloads one room of a 50-room world
// that stays loaded (room r0 holds it), so it measures what a room change
// costs: decoding the room's part of the document, building its map and
// spawning its tiles and 20 objects.
func BenchmarkLoadRoom(b *testing.B) {
	m := mapFiles(b)
	fsys := fstest.MapFS{"w.world.json": {Data: []byte(benchWorld(50, 20))}, "t.tsj": m["t.tsj"], "t.png": m["t.png"]}
	e := New(Config{NoAudio: true, InlineAssets: true, FS: fsys, OnAssetError: func(err error) { b.Fatal(err) }})
	b.Cleanup(e.Close)
	load := func(room string) *Room {
		l, err := e.LoadRoom("w.world.json", room, tilemap.SpawnOptions{})
		if err != nil {
			b.Fatal(err)
		}
		for !l.Spawned() {
			if l.Err() != nil {
				b.Fatal(l.Err())
			}
			if err := e.Update(); err != nil {
				b.Fatal(err)
			}
		}
		return l
	}
	load("r0")
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		e.UnloadRoom(load(fmt.Sprintf("r%d", 1+i%49)))
		i++
	}
}
