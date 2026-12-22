package tilemap

import (
	"image"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/weakpixel/engine/gfx"
)

// plainRoomTiles are plainMap's cells as room entries (local ids of t.tsj).
const plainRoomTiles = `[1, {"id":2,"flip":["horizontal"]}, null, 3,
	2, 1, {"id":1,"flip":["diagonal"]}, null,
	3, null, 0, 3]`

// plainWorld is a world in folder w/ (so its root-relative keys exercise
// worldfile.DepPath) whose room "start" has plainMap's tile layer as "l",
// plus an image layer drawn under it and a data-only layer. Room "other"
// has two cells of "l", one from its second tileset.
func plainWorld() string {
	return `{"format":"weakpixel.world","version":0,"defaultRoom":"start","tileSize":{"x":8,"y":8},
	"layers":[
		{"id":"sky","kind":"image","image":"bg.png","repeatX":true,"parallax":{"x":0.5,"y":1},"tint":"#ff000080"},
		{"id":"l","kind":"tiles","tilesets":["t","tall"]},
		{"id":"walls","kind":"tiles","tilesets":["t"],"dataOnly":true,"visible":false},
		{"id":"main","kind":"objects"}],
	"tilesets":[{"id":"tall","source":"tall.tsj"},{"id":"t","source":"t.tsj"}],
	"rooms":[{"id":"start","position":{"x":-32,"y":0},"size":{"x":32,"y":24},"layers":{
		"l":{"width":4,"height":3,"tiles":` + plainRoomTiles + `},
		"walls":{"cellOrigin":{"x":-1,"y":2},"width":2,"height":1,"tiles":[3,null]}
	},"objects":[]},
	{"id":"other","position":{"x":0,"y":0},"size":{"x":8,"y":8},"layers":{
		"l":{"width":2,"height":1,"tiles":[{"set":"tall","id":0},0]}
	},"objects":[]}]}`
}

var image16 = image.Pt(16, 16)

func roomFiles(t testing.TB, world string) fstest.MapFS {
	files := tilesetFiles(t)
	files["w/forest.world.json"] = textFile(world)
	files["m.tmj"] = textFile(plainMap("", ""))
	return files
}

func TestRoomMap(t *testing.T) {
	srv := newServer(t, roomFiles(t, plainWorld()))
	h, err := LoadMapSync(srv.Global(), "w/forest.world.json#start")
	if err != nil {
		t.Fatal(err)
	}
	maps := MapStoreOf(srv)
	m := maps.Get(h)
	if m.TileW != 8 || m.TileH != 8 || m.Tiled != nil || m.RenderOrder != RightDown {
		t.Fatalf("map = %+v", m)
	}
	if m.Bounds() != (gfx.Rect{Max: gfx.Vec2{X: 32, Y: 24}}) {
		t.Fatalf("Bounds = %v, want the room size", m.Bounds())
	}
	// Every world tileset, in document order: ids stay the same in every
	// room of the world.
	if len(m.Tilesets) != 2 || m.Tilesets[0].Name != "tall" || m.Tilesets[0].First != 1 || m.Tilesets[1].First != 2 {
		t.Fatalf("tilesets = %+v", m.Tilesets)
	}
	var names []string
	for _, l := range m.Layers {
		names = append(names, l.Name)
	}
	if !slices.Equal(names, []string{"sky", "l", "walls"}) {
		t.Fatalf("layers = %v, want the world's tile and image layers in order", names)
	}

	sky, l, walls := m.Layers[0], m.Layers[1], m.Layers[2]
	if sky.Kind != Image || !sky.RepeatX || sky.ImageSize != (gfx.Vec2{X: 20, Y: 10}) || sky.Parallax != (gfx.Vec2{X: 0.5, Y: 1}) ||
		sky.Tint != gfx.RGBA(255, 0, 0, 128) || sky.Opacity != 1 || !sky.Visible || sky.DataOnly {
		t.Errorf("sky = %+v", sky)
	}
	// The world layer's "visible": false hides its band at Install, not the
	// map layer, so game code can show it again.
	if walls.DataOnly != true || !walls.Visible || walls.Origin.X != -1 || walls.Origin.Y != 2 || walls.W != 2 {
		t.Errorf("walls = %+v", walls)
	}

	// The room's tile layer equals plainMap's, tile for tile and flip for
	// flip, apart from the tileset's first id.
	th, err := LoadMapSync(srv.Global(), "m.tmj")
	if err != nil {
		t.Fatal(err)
	}
	tm := maps.Get(th)
	ref := tm.Layers[0]
	if l.W != ref.W || l.H != ref.H || len(l.Cells) != len(ref.Cells) {
		t.Fatalf("l = %dx%d, want %dx%d", l.W, l.H, ref.W, ref.H)
	}
	for i := range ref.Cells {
		if (ref.Cells[i] == 0) != (l.Cells[i] == 0) {
			t.Errorf("cell %d = %v, want %v", i, l.Cells[i], ref.Cells[i])
			continue
		}
		if ref.Cells[i] == 0 {
			continue
		}
		rt, _ := tm.Tile(ref.Cells[i].Tile())
		gt, _ := m.Tile(l.Cells[i].Tile())
		if rt.Sprite != gt.Sprite || ref.Cells[i].Flip() != l.Cells[i].Flip() {
			t.Errorf("cell %d = %v, want the tile and flip of %v", i, l.Cells[i], ref.Cells[i])
		}
	}
	if i := m.LayerIndex(&m.Layers[2]); i != 2 {
		t.Errorf("LayerIndex = %d", i)
	}
	if i := m.LayerIndex(&tm.Layers[0]); i != -1 {
		t.Errorf("LayerIndex of another map's layer = %d", i)
	}
}

// A tile layer with two tilesets: a cell names the second with its set, a
// plain cell is a tile of the first. Every room's map has every tile and
// image layer, empty or not.
func TestRoomMapTilesets(t *testing.T) {
	srv := newServer(t, roomFiles(t, plainWorld()))
	h, err := LoadMapSync(srv.Global(), "w/forest.world.json#other")
	if err != nil {
		t.Fatal(err)
	}
	m := MapStoreOf(srv).Get(h)
	if len(m.Layers) != 3 || m.Layers[2].W != 0 || m.Layers[0].ImageSize != (gfx.Vec2{X: 20, Y: 10}) {
		t.Fatalf("layers = %+v", m.Layers)
	}
	l := m.Layers[1]
	// tall is the world's first tileset (First 1), t the second.
	if got := []uint32{l.Cells[0].Tile(), l.Cells[1].Tile()}; !slices.Equal(got, []uint32{m.Tilesets[0].First, m.Tilesets[1].First}) {
		t.Errorf("cells = %v, want tall's tile 0 then t's tile 0", got)
	}
}

func TestRoomSpawnSkipsDataOnly(t *testing.T) {
	e := newXEnvFS(t, roomFiles(t, plainWorld()), image16, 1)
	var seen []int
	es := e.spawn("w/forest.world.json#start", SpawnOptions{LayerFor: func(m *Map, l *Layer, drawIndex int) (int16, bool) {
		seen = append(seen, m.LayerIndex(l))
		return int16(100 + drawIndex), true
	}})
	if len(es) != 2 || !slices.Equal(seen, []int{0, 1}) {
		t.Fatalf("spawned %d entities for layers %v, want 2 for layers 0 and 1", len(es), seen)
	}
}

func TestRoomMapErrors(t *testing.T) {
	tests := []struct {
		name, world, key string
		want             []string
	}{
		{"unknown room", plainWorld(), "w/forest.world.json#attic", []string{`rooms: unknown room "attic"`}},
		{"no room", plainWorld(), "w/forest.world.json", []string{"a world document is not a map"}},
		{"tile outside the tileset", strings.Replace(plainWorld(), `"tiles":[3,null]`, `"tiles":[9,null]`, 1),
			"w/forest.world.json#start", []string{`rooms[start].layers[walls].tiles[0]: tile 9 is not a tile of tileset "t"`}},
		{"bad document", strings.Replace(plainWorld(), `["t","tall"]`, `["t","tal"]`, 1),
			"w/forest.world.json#start", []string{`layers[l].tilesets: unknown tileset "tal"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newServer(t, roomFiles(t, tt.world))
			_, err := LoadMapSync(srv.Global(), tt.key)
			mustContain(t, err, tt.want...)
		})
	}
}

func TestIsRoomKey(t *testing.T) {
	if !IsRoomKey("w/forest.world.json#start") || IsRoomKey("w/forest.world.json") || IsRoomKey("m.tmj#x") || IsRoomKey("f.world.json#") {
		t.Error("IsRoomKey")
	}
}

func TestRoomExtractNoAllocs(t *testing.T) {
	if testing.CoverMode() != "" || raceEnabled {
		t.Skip("instrumentation allocates")
	}
	e := newXEnvFS(t, roomFiles(t, plainWorld()), image16, 1)
	for range 3 {
		e.spawn("w/forest.world.json#start", SpawnOptions{Pos: gfx.Vec2{X: -32}})
	}
	e.look(gfx.Vec2{X: -16, Y: 12})
	e.run(time.Millisecond)
	if n := testing.AllocsPerRun(50, func() { e.run(16 * time.Millisecond) }); n != 0 {
		t.Fatalf("allocs per run = %v, want 0", n)
	}
	if e.queue.Len() == 0 {
		t.Fatal("nothing queued")
	}
}

// TestRoomEmptyTileLayer loads and spawns a tile layer a room has no cells
// in, as every room has a new layer before its first paint stroke.
func TestRoomEmptyTileLayer(t *testing.T) {
	world := `{"format":"weakpixel.world","version":0,"defaultRoom":"start","tileSize":{"x":8,"y":8},
	"layers":[{"id":"new","kind":"tiles","tilesets":["t"]}],
	"tilesets":[{"id":"t","source":"t.tsj"}],
	"rooms":[{"id":"start","position":{"x":0,"y":0},"size":{"x":32,"y":24},"objects":[]}]}`
	srv := newServer(t, roomFiles(t, world))
	h, err := LoadMapSync(srv.Global(), "w/forest.world.json#start")
	if err != nil {
		t.Fatal(err)
	}
	m := MapStoreOf(srv).Get(h)
	if len(m.Layers) != 1 || m.Layers[0].W != 0 || m.Layers[0].H != 0 || len(m.Layers[0].Cells) != 0 {
		t.Fatalf("layers = %+v, want one empty tile layer", m.Layers)
	}
	e := newXEnvFS(t, roomFiles(t, world), image16, 1)
	es := e.spawn("w/forest.world.json#start", SpawnOptions{LayerFor: func(*Map, *Layer, int) (int16, bool) { return 0, true }})
	if len(es) != 1 {
		t.Fatalf("spawned %d entities, want 1 for the empty layer", len(es))
	}
}

// missingWorld has the tileset "gone" (no file) after "t", a layer shader
// and an image that do not exist, and two rooms that use different ids of
// "gone": the placeholders count the highest of all rooms.
const missingWorld = `{"format":"weakpixel.world","version":0,"defaultRoom":"start","tileSize":{"x":8,"y":8},
	"layers":[
		{"id":"sky","kind":"image","image":"nope.png"},
		{"id":"l","kind":"tiles","tilesets":["t","gone"],"shader":"nope.kage"},
		{"id":"main","kind":"objects"}],
	"tilesets":[{"id":"t","source":"t.tsj"},{"id":"gone","source":"gone.tsj"}],
	"rooms":[{"id":"start","position":{"x":0,"y":0},"size":{"x":24,"y":8},"layers":{
		"l":{"width":3,"height":1,"tiles":[{"id":1},{"set":"gone","id":2},{"set":"gone","id":0,"flip":["horizontal"]}]}
	},"objects":[]},
	{"id":"other","position":{"x":24,"y":0},"size":{"x":8,"y":8},"layers":{
		"l":{"width":2,"height":1,"tiles":[{"set":"gone","id":5},null]}
	},"objects":[]}]}`

// A world with a missing tileset still builds every room: the missing
// tileset's cells are placeholder tiles, numbered the same in every room, and
// the missing image and shader are left out.
func TestRoomMapMissingTileset(t *testing.T) {
	srv, errs := missingServer(t, roomFiles(t, missingWorld))
	maps := MapStoreOf(srv)
	var tilesets []int
	for _, room := range []string{"start", "other"} {
		h, err := LoadMapSync(srv.Global(), "w/forest.world.json#"+room)
		if err != nil {
			t.Fatalf("room %s: %v", room, err)
		}
		m := maps.Get(h)
		if len(m.Tilesets) != 2 || m.Tilesets[0].First != 1 {
			t.Fatalf("room %s: tilesets %+v", room, m.Tilesets)
		}
		tilesets = append(tilesets, int(m.Tilesets[1].First))
		if m.Layers[0].Kind != Image || !m.Layers[0].Image.IsZero() {
			t.Errorf("room %s: the missing image is %+v", room, m.Layers[0].Image)
		}
		if !m.Layers[1].Shader.IsZero() {
			t.Errorf("room %s: the missing shader is set", room)
		}
		for _, id := range []uint32{m.Tilesets[1].First, m.Tilesets[1].First + 5} {
			if tile, ok := m.Tile(id); !ok || !tile.Placeholder {
				t.Errorf("room %s: tile %d = %+v, %v", room, id, tile, ok)
			}
		}
		if _, ok := m.Tile(m.Tilesets[1].First + 6); ok {
			t.Errorf("room %s: more placeholders than the highest id used", room)
		}
	}
	if tilesets[0] != tilesets[1] {
		t.Errorf("tileset numbering differs between rooms: %v", tilesets)
	}
	// The real tileset's cell is a real tile.
	h, _ := LoadMapSync(srv.Global(), "w/forest.world.json#start")
	m := maps.Get(h)
	if c, _, _ := m.Cell(&m.Layers[1], 0, 0); func() bool { tl, ok := m.Tile(c); return !ok || tl.Placeholder }() {
		t.Errorf("cell 0 is not a real tile (id %d)", c)
	}
	// Each missing file is reported by itself, not by the maps built on it.
	for _, want := range []string{"gone.tsj", "nope.png", "nope.kage"} {
		n := 0
		for _, err := range *errs {
			if strings.Contains(err.Error(), want) && !strings.Contains(err.Error(), "forest.world.json") {
				n++
			}
		}
		if n == 0 {
			t.Errorf("no error names %s: %v", want, *errs)
		}
	}
	for _, err := range *errs {
		if strings.Contains(err.Error(), "forest.world.json") {
			t.Errorf("the world or a room reported: %v", err)
		}
	}
}
