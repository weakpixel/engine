package game

import (
	"bytes"
	"image"
	"image/png"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/tilemap"
)

// mapWorld is a world of two 4x2 rooms of 8x8 tiles side by side, "m" and
// "m2" (with one object), each with the tile layers a and b.
const mapWorld = `{"format":"weakpixel.world","version":0,"defaultRoom":"m","tileSize":{"x":8,"y":8},
	"layers":[{"id":"a","kind":"tiles","tilesets":["t"]},{"id":"b","kind":"tiles","tilesets":["t"]}],
	"tilesets":[{"id":"t","source":"t.tsj"}],
	"rooms":[
		{"id":"m","position":{"x":0,"y":0},"size":{"x":32,"y":16},"layers":{
			"a":{"width":4,"height":2,"tiles":[0,1,2,3,0,1,2,3]},"b":{"cellOrigin":{"x":2,"y":0},"width":1,"height":1,"tiles":[0]}},"objects":[]},
		{"id":"m2","position":{"x":32,"y":0},"size":{"x":32,"y":16},"layers":{
			"a":{"width":4,"height":2,"tiles":[0,1,2,3,0,1,2,3]}},"objects":[{"id":"o","components":{"Transform":{}}}]}]}`

// mapFiles is [mapWorld] with its tileset, and a world that names a tile its
// tileset does not have.
func mapFiles(t testing.TB) fstest.MapFS {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return fstest.MapFS{
		"m.world.json":   {Data: []byte(mapWorld)},
		"bad.world.json": {Data: []byte(strings.Replace(mapWorld, "[0,1,2,3,0,1,2,3]", "[9,1,2,3,0,1,2,3]", 1))},
		"t.tsj":          {Data: []byte(`{"name":"t","image":"t.png","tilewidth":8,"tileheight":8,"columns":2,"tilecount":4}`)},
		"t.png":          {Data: buf.Bytes()},
	}
}

// tickUntil updates e until done reports true and checks inv after every
// tick. The engines here load assets inline, so a load takes a few ticks.
func tickUntil(t *testing.T, e *Engine, done func() bool, inv func()) {
	t.Helper()
	for range 60 {
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
		inv()
		if done() {
			return
		}
	}
	t.Fatal("condition not met after 60 ticks")
}

// loadDoc loads the file path of e's asset root with [Engine.LoadDocument].
func loadDoc(e *Engine, path string) (*Room, error) {
	data, err := fs.ReadFile(e.FS(), path)
	if err != nil {
		return nil, err
	}
	return e.LoadDocument(path, data)
}

func layerCount(w *ecs.World) (n int) {
	for range ecs.NewView1[tilemap.TileLayer](w).Each() {
		n++
	}
	return n
}

func TestLoadRoomSpawnsMap(t *testing.T) {
	e := New(Config{InlineAssets: true, FS: mapFiles(t), Width: 64, Height: 32, NoRoomCamera: true, Camera: render.Camera{Pos: gfx.Vec2{X: 48, Y: 8}}})
	defer e.Close()
	var l *Room
	e.Start(func(e *Engine) {
		var err error
		if l, err = e.LoadRoom("m.world.json", "m2", tilemap.SpawnOptions{}); err != nil {
			t.Fatal(err)
		}
	})
	update(t, e, 1)
	tickUntil(t, e, l.Spawned, func() {
		if !l.Spawned() && (l.Bounds() != (gfx.Rect{}) || layerCount(e.World()) != 0) {
			t.Fatalf("before the spawn: Bounds %+v, %d layers", l.Bounds(), layerCount(e.World()))
		}
	})
	if got, want := l.Bounds(), (gfx.Rect{Min: gfx.Vec2{X: 32}, Max: gfx.Vec2{X: 64, Y: 16}}); got != want {
		t.Errorf("Bounds = %+v, want %+v", got, want)
	}
	m := l.Map()
	if len(m.Layers) != 2 || m.Pos != (gfx.Vec2{X: 32}) || layerCount(e.World()) != 2 {
		t.Fatalf("map = %+v", m)
	}
	if tl := ecs.GetComp[tilemap.TileLayer](e.World(), m.Layers[1]); tl.Layer != 100 {
		t.Errorf("second layer on render layer %d, want its band 100", tl.Layer)
	}
	if tr := ecs.GetComp[gfx.Transform](e.World(), m.Layers[0]); tr.Pos != m.Pos || tr.PrevPose().Pos != tr.Pos {
		t.Errorf("transform = %+v", tr)
	}

	// The next tick queues the tiles, all inside the camera.
	update(t, e, 1)
	queued := func() (chunks, tiles int) {
		for i := range e.queue.Len() {
			switch it := e.queue.At(i); {
			case it.Layer == 0 && it.Kind == render.KindCanvas:
				chunks++
			case it.Layer == 0:
				tiles++
			}
		}
		return chunks, tiles
	}
	if chunks, tiles := queued(); chunks != 1 || tiles != 0 {
		t.Errorf("%d chunks and %d tiles queued, want one chunk", chunks, tiles)
	}
	// Game code can draw a layer tile by tile.
	ecs.GetComp[tilemap.TileLayer](e.World(), m.Layers[0]).Chunked = false
	update(t, e, 1)
	if chunks, tiles := queued(); chunks != 0 || tiles != 8 {
		t.Errorf("%d chunks and %d tiles queued, want 8 tiles", chunks, tiles)
	}

	e.UnloadRoom(l)
	if layerCount(e.World()) != 0 || l.Bounds() != (gfx.Rect{}) || l.Map().Layers != nil {
		t.Error("the map survives UnloadRoom")
	}
	e.UnloadRoom(l)
}

func TestLoadRoomFailsAndCancels(t *testing.T) {
	e := New(Config{InlineAssets: true, FS: mapFiles(t), OnAssetError: func(error) {}})
	defer e.Close()
	update(t, e, 1)
	bad, err := e.LoadRoom("bad.world.json", "m", tilemap.SpawnOptions{})
	if err != nil {
		t.Fatal(err)
	}
	tickUntil(t, e, bad.Done, func() {})
	if bad.Spawned() || bad.Err() == nil || bad.Bounds() != (gfx.Rect{}) || layerCount(e.World()) != 0 || len(e.pending) != 0 {
		t.Errorf("a failed room: spawned %v, err %v, bounds %v, %d pending", bad.Spawned(), bad.Err(), bad.Bounds(), len(e.pending))
	}

	// Unloading a room that has not spawned yet cancels it.
	late, _ := e.LoadRoom("m.world.json", "m2", tilemap.SpawnOptions{})
	e.UnloadRoom(late)
	for range 20 {
		update(t, e, 1)
	}
	if late.Spawned() || layerCount(e.World()) != 0 {
		t.Error("an unloaded room spawned")
	}
}

func TestRoomTileAt(t *testing.T) {
	e := New(Config{NoAudio: true, InlineAssets: true, FS: mapFiles(t)})
	defer e.Close()
	r, err := e.LoadRoom("m.world.json", "m2", tilemap.SpawnOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := r.TileAt("a", gfx.Vec2{X: 33, Y: 1}); ok {
		t.Error("a tile before the room spawned")
	}
	tickUntil(t, e, r.Spawned, func() {})
	m := e.Stores().Maps().Get(r.Map().Handle)
	for _, tc := range []struct {
		name, layer string
		pos         gfx.Vec2
		tile        uint32 // 0: none
	}{
		{"first cell", "a", gfx.Vec2{X: 33, Y: 1}, 1},
		{"last cell", "a", gfx.Vec2{X: 63.5, Y: 15}, 4},
		{"empty layer", "b", gfx.Vec2{X: 33, Y: 1}, 0},
		{"left of the room", "a", gfx.Vec2{X: 31, Y: 1}, 0},
		{"unknown layer", "nope", gfx.Vec2{X: 33, Y: 1}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := r.TileAt(tc.layer, tc.pos)
			if ok != (tc.tile != 0) {
				t.Fatalf("ok = %v", ok)
			}
			if want, _ := m.Tile(tc.tile); ok && got.Sprite != want.Sprite {
				t.Errorf("tile %+v, want %+v", got, want)
			}
		})
	}
	if testing.CoverMode() == "" && !raceEnabled {
		if n := testing.AllocsPerRun(100, func() { r.TileAt("a", gfx.Vec2{X: 40, Y: 4}) }); n != 0 {
			t.Errorf("TileAt allocates %v times", n)
		}
	}
	e.UnloadRoom(r)
	if _, ok := r.TileAt("a", gfx.Vec2{X: 33, Y: 1}); ok {
		t.Error("a tile after UnloadRoom")
	}
	doc, err := e.LoadDocument("d.json", []byte(visualDoc))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := doc.TileAt("a", gfx.Vec2{}); ok {
		t.Error("a document has a tile")
	}
}

func TestTickNoAllocsWithMap(t *testing.T) {
	if testing.CoverMode() != "" || raceEnabled {
		t.Skip("instrumentation allocates")
	}
	if pixelsEnabled {
		t.Skip("a real graphics driver renders the chunk canvases, which allocates")
	}
	e := New(Config{InlineAssets: true, FS: mapFiles(t), Width: 64, Height: 32, Camera: render.Camera{Pos: gfx.Vec2{X: 16, Y: 8}}})
	defer e.Close()
	if err := e.Update(); err != nil {
		t.Fatal(err)
	}
	l, err := e.LoadRoom("m.world.json", "m", tilemap.SpawnOptions{})
	if err != nil {
		t.Fatal(err)
	}
	tickUntil(t, e, l.Spawned, func() {})
	e.Update() // warm up the queue with the tiles
	if n := testing.AllocsPerRun(20, func() { e.Update() }); n != 0 {
		t.Fatalf("allocs per tick = %v, want 0", n)
	}
	if e.queue.Len() == 0 {
		t.Fatal("nothing queued")
	}
}
