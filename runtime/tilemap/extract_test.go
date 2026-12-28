package tilemap

import (
	"image"
	"math"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/render/extract"
)

// xenv is a World with the resources TilemapExtract reads and a server with
// fixture maps. The screen is 16x16, the camera zoom 1.
type xenv struct {
	t     testing.TB
	srv   *asset.Server
	w     *ecs.World
	queue *render.Queue
	cam   *render.Camera
	ex    *TilemapExtract
	// canvases holds the chunk images of Chunked layers.
	canvases *render.Canvases
}

// tilesetFiles are "t.tsj", four 8x8 tiles in a 2x2 grid (local 0 animates
// between local 0 and 1, 100 ms each), and "tall.tsj", one 8x24 tile.
func tilesetFiles(t testing.TB) fstest.MapFS {
	return fstest.MapFS{
		"t.tsj": textFile(`{"name":"t","image":"t.png","tilewidth":8,"tileheight":8,"columns":2,"tilecount":4,
			"tiles":[{"id":0,"animation":[{"tileid":0,"duration":100},{"tileid":1,"duration":100}]}]}`),
		"t.png":    pngFile(t, 16, 16),
		"tall.tsj": textFile(`{"name":"tall","image":"tall.png","tilewidth":8,"tileheight":24,"columns":1,"tilecount":1}`),
		"tall.png": pngFile(t, 8, 24),
		"bg.png":   pngFile(t, 20, 10),
	}
}

// plainMap is a 4x3 room of t.tsj (local tile ids) with flipped cells; extra
// fields go into its one tile layer "l".
//
//	row 0: 1  2|H  -    3
//	row 1: 2  1    1|D  -
//	row 2: 3  -    0    3
func plainMap(layerFields string) string {
	return oneRoom(4, 3, 8, []string{"t.tsj"}, tilesLayer("l", "t", layerFields), roomTiles("l", 4, 3, plainRoomTiles))
}

func itoa(n int) string {
	if n >= 10 {
		return itoa(n/10) + string(rune('0'+n%10))
	}
	return string(rune('0' + n))
}

func newXEnv(t testing.TB, maps map[string]string) *xenv {
	t.Helper()
	files := tilesetFiles(t)
	for k, v := range maps {
		files[k] = textFile(v)
	}
	return newXEnvFS(t, files, image.Pt(16, 16), 1)
}

// newXEnvFS is newXEnv with any files, screen size and zoom.
func newXEnvFS(t testing.TB, files fstest.MapFS, screen image.Point, zoom float32) *xenv {
	t.Helper()
	e := &xenv{t: t, srv: newServer(t, files), w: ecs.NewWorld(), queue: &render.Queue{}, cam: &render.Camera{Zoom: zoom}}
	ecs.SetResource(e.w, e.srv)
	ecs.SetResource(e.w, e.queue)
	ecs.SetResource(e.w, e.cam)
	ecs.SetResource(e.w, &extract.Screen{Size: screen})
	e.canvases = render.NewCanvases(render.StoresOf(e.srv))
	ecs.SetResource(e.w, e.canvases)
	e.ex = NewTilemapExtract(e.w)
	e.ex.Init(&system.Context{World: e.w})
	return e
}

// spawn loads key synchronously and spawns it.
func (e *xenv) spawn(key string, opts SpawnOptions) []ecs.Entity {
	e.t.Helper()
	h, err := LoadMapSync(e.srv.Global(), key)
	if err != nil {
		e.t.Fatal(err)
	}
	es, err := Spawn(e.w, MapStoreOf(e.srv), h, opts)
	if err != nil {
		e.t.Fatal(err)
	}
	return es
}

// spawnTiles is spawn with every layer drawn tile by tile.
func (e *xenv) spawnTiles(key string, opts SpawnOptions) []ecs.Entity {
	e.t.Helper()
	es := e.spawn(key, opts)
	for _, en := range es {
		ecs.GetComp[TileLayer](e.w, en).Chunked = false
	}
	return es
}

// spawnAs spawns key in chunks or tile by tile.
func (e *xenv) spawnAs(key string, chunked bool) []ecs.Entity {
	e.t.Helper()
	if chunked {
		return e.spawn(key, SpawnOptions{})
	}
	return e.spawnTiles(key, SpawnOptions{})
}

// run resets the queue and runs the extract for a tick of length delta.
func (e *xenv) run(delta time.Duration) {
	e.queue.Reset()
	e.ex.Run(&system.Context{World: e.w, Time: system.Time{Delta: delta}})
}

// look puts the camera at pos for this tick and the last.
func (e *xenv) look(pos gfx.Vec2) { e.cam.Pos = pos; e.cam.Jump() }

func (e *xenv) items() []render.Item {
	out := make([]render.Item, e.queue.Len())
	for i := range out {
		out[i] = *e.queue.At(i)
	}
	return out
}

// sprite returns the sprite of local tile id of t.tsj.
func (e *xenv) sprite(id int) gfx.SpriteHandle {
	h, err := render.LoadSpriteSync(e.srv.Global(), "t.tsj#"+itoa(id))
	if err != nil {
		e.t.Fatal(err)
	}
	return h
}

func TestExtractCullsAndPlaces(t *testing.T) {
	e := newXEnv(t, map[string]string{mWorld: plainMap("")})
	e.spawnTiles(mRoom, SpawnOptions{BaseLayer: 2})
	e.look(gfx.Vec2{X: 8, Y: 8}) // bounds [0,16) x [0,16): cells (0..1, 0..1)
	e.run(0)
	items := e.items()
	if len(items) != 4 {
		t.Fatalf("%d items, want 4", len(items))
	}
	wantPos := []gfx.Vec2{{X: 4, Y: 4}, {X: 12, Y: 4}, {X: 4, Y: 12}, {X: 12, Y: 12}}
	wantSprite := []int{1, 2, 2, 1}
	for i, it := range items {
		if it.Pos != wantPos[i] || it.HasPrev || it.Sprite != e.sprite(wantSprite[i]) {
			t.Errorf("item %d: pos %v prev %v sprite %v", i, it.Pos, it.PrevPos, it.Sprite)
		}
		if it.Kind != render.KindSprite || it.Space != render.WorldSpace || it.Layer != 2 ||
			it.Origin != (gfx.Vec2{X: 0.5, Y: 0.5}) || it.Scale != (gfx.Vec2{X: 1, Y: 1}) || it.Color != 0 {
			t.Errorf("item %d = %+v", i, it)
		}
	}
	if items[0].SortY != 8 || items[2].SortY != 16 {
		t.Errorf("SortY = %v, %v", items[0].SortY, items[2].SortY)
	}
	if !items[1].FlipX || items[1].FlipY || items[1].Rot != 0 {
		t.Errorf("H flip: %+v", items[1])
	}

	e.look(gfx.Vec2{X: 20, Y: 12}) // bounds [12,28) x [4,20): cells (1..3, 0..2)
	e.run(0)
	items = e.items()
	if len(items) != 6 {
		t.Fatalf("%d items, want 6", len(items))
	}
	d := items[3] // row 1: (1,1), (2,1)
	if d.Pos != (gfx.Vec2{X: 20, Y: 12}) || math.Abs(float64(d.Rot)-math.Pi/2) > 1e-6 || d.FlipX || !d.FlipY {
		t.Errorf("D flip: %+v", d)
	}
}

// TestTilemapExtractCullsDrawnView checks that the tiles of the whole tick's
// view are pushed: the Renderer blends the camera from the previous view to
// the current one, so the column visible only in the previous view must not
// be culled.
func TestTilemapExtractCullsDrawnView(t *testing.T) {
	e := newXEnv(t, map[string]string{mWorld: plainMap("")})
	e.spawnTiles(mRoom, SpawnOptions{})
	// At Pos the view is [12,28) x [0,16): cells x 1..3. In the previous view it is
	// [0,16): cells x 0..1. Row 0 holds 2, h, 0, 4 and row 1 holds 3, 2, d, 0.
	e.cam.Prev, e.cam.Pos = render.CameraPose{Pos: gfx.Vec2{X: 8, Y: 8}, Set: true}, gfx.Vec2{X: 20, Y: 8}
	e.run(0)
	var col0 int
	for _, it := range e.items() {
		if it.Pos.X == 4 {
			col0++
		}
	}
	if col0 != 2 || e.queue.Len() != 6 {
		t.Fatalf("%d items, %d in column 0; want 6 items, 2 in column 0", e.queue.Len(), col0)
	}
}

func TestExtractMapPositionAndOffset(t *testing.T) {
	e := newXEnv(t, map[string]string{mWorld: plainMap(`,"offset":{"x":3,"y":-2}`)})
	e.spawnTiles(mRoom, SpawnOptions{Pos: gfx.Vec2{X: 100, Y: 50}})
	e.look(gfx.Vec2{X: 111, Y: 56}) // the same view of the map as (8,8) at the origin
	e.run(0)
	items := e.items()
	if len(items) != 4 || items[0].Pos != (gfx.Vec2{X: 107, Y: 52}) {
		t.Fatalf("%d items, first at %v", len(items), items[0].Pos)
	}
}

func TestExtractOversizedTileAtEdge(t *testing.T) {
	e := newXEnv(t, map[string]string{mWorld: oneRoom(4, 3, 8, []string{"t.tsj", "tall.tsj"},
		tilesLayer("l", "tall", ""), roomTiles("l", 4, 3, "null,null,null,null, null,null,null,null, 0,null,null,null"))})
	e.spawnTiles(mRoom, SpawnOptions{})
	e.look(gfx.Vec2{X: 8, Y: 8}) // row 2 (y 16..24) is outside, but the 24 px tile reaches up to y 0
	e.run(0)
	items := e.items()
	if len(items) != 1 || items[0].Pos != (gfx.Vec2{X: 4, Y: 12}) || items[0].SortY != 24 {
		t.Fatalf("items = %+v", items)
	}
	e.look(gfx.Vec2{X: 8, Y: -40})
	e.run(0)
	if e.queue.Len() != 0 {
		t.Fatal("a tile far outside the view was queued")
	}
}

func TestExtractParallax(t *testing.T) {
	e := newXEnv(t, map[string]string{mWorld: plainMap(`,"parallax":{"x":0.5,"y":1}`)})
	e.spawnTiles(mRoom, SpawnOptions{})
	e.look(gfx.Vec2{X: 8, Y: 8})
	e.run(0)
	first := e.items()[0] // cell (0,0): offset (8-0)*0.5 = 4
	if first.Pos != (gfx.Vec2{X: 8, Y: 4}) {
		t.Fatalf("pos = %v", first.Pos)
	}
	e.cam.Prev, e.cam.Pos = render.CameraPose{Pos: gfx.Vec2{X: 8, Y: 8}, Set: true}, gfx.Vec2{X: 18, Y: 8}
	e.run(0)
	var moved *render.Item
	for _, it := range e.items() {
		if it.Pos.Y == 4 && it.Sprite == first.Sprite && it.Pos.X == 13 {
			moved = &it
		}
	}
	if moved == nil {
		t.Fatalf("cell (0,0) not at x 13 after the camera moved 10: %+v", e.items())
	}
	if !moved.HasPrev || moved.PrevPos != (gfx.Vec2{X: 8, Y: 4}) {
		t.Errorf("PrevPos = %v, want the previous tick's position", moved.PrevPos)
	}
}

func TestExtractAnimatedTile(t *testing.T) {
	e := newXEnv(t, map[string]string{mWorld: plainMap("")})
	e.spawnTiles(mRoom, SpawnOptions{})
	e.look(gfx.Vec2{X: 20, Y: 20}) // sees cell (2,2), tile 0
	frame := func() gfx.SpriteHandle {
		for _, it := range e.items() {
			if it.Pos == (gfx.Vec2{X: 20, Y: 20}) {
				return it.Sprite
			}
		}
		t.Fatal("animated cell not queued")
		return gfx.SpriteHandle{}
	}
	f0, f1 := e.sprite(0), e.sprite(1)
	for i, tc := range []struct {
		delta time.Duration
		want  gfx.SpriteHandle
	}{
		{60 * time.Millisecond, f0}, {39 * time.Millisecond, f0}, {1 * time.Millisecond, f1},
		{99 * time.Millisecond, f1}, {1 * time.Millisecond, f0}, {150 * time.Millisecond, f1},
	} {
		e.run(tc.delta)
		if got := frame(); got != tc.want {
			t.Errorf("step %d: frame %v, want %v", i, got, tc.want)
		}
	}
}

func TestExtractSkips(t *testing.T) {
	e := newXEnv(t, map[string]string{mWorld: plainMap(""), "slow.world.json": plainMap("")})
	es := e.spawnTiles(mRoom, SpawnOptions{})
	e.look(gfx.Vec2{X: 8, Y: 8})
	ecs.GetComp[TileLayer](e.w, es[0]).Hidden = true
	e.run(0)
	if e.queue.Len() != 0 {
		t.Fatal("hidden layer queued")
	}
	ecs.GetComp[TileLayer](e.w, es[0]).Index = 7
	ecs.GetComp[TileLayer](e.w, es[0]).Hidden = false
	e.run(0)
	if e.queue.Len() != 0 {
		t.Fatal("out-of-range layer index queued")
	}
	e.w.DeleteEntity(es[0])
	ecs.NewEntity2(e.w, gfx.Transform{}, TileLayer{Map: LoadMap(e.srv.Global(), "slow.world.json#r")})
	ecs.NewEntity2(e.w, gfx.Transform{}, TileLayer{})
	e.run(0)
	if e.queue.Len() != 0 {
		t.Fatal("a map that is not ready queued items")
	}
}

func TestExtractTintAndImageLayer(t *testing.T) {
	e := newXEnv(t, map[string]string{mWorld: oneRoom(1, 1, 8, nil,
		`{"id":"bg","kind":"image","image":"bg.png","offset":{"x":2,"y":3},"opacity":0.5},
		 {"id":"sky","kind":"image","image":"bg.png","repeatX":true,"offset":{"x":6,"y":0}}`, "")})
	es := e.spawnTiles(mRoom, SpawnOptions{})
	e.look(gfx.Vec2{X: 8, Y: 8})
	e.run(0)
	items := e.items()
	if len(items) != 3 {
		t.Fatalf("%d items, want 3: %+v", len(items), items)
	}
	bg := items[0]
	if bg.Pos != (gfx.Vec2{X: 12, Y: 8}) || bg.SortY != 13 || bg.Color != gfx.RGBA(255, 255, 255, 128) || bg.Layer != 0 {
		t.Errorf("bg = %+v", bg)
	}
	// sky repeats along x: copies at x -14..6 and 6..26 cover [0,16).
	if items[1].Pos != (gfx.Vec2{X: -4, Y: 5}) || items[2].Pos != (gfx.Vec2{X: 16, Y: 5}) {
		t.Errorf("sky = %v, %v", items[1].Pos, items[2].Pos)
	}
	ecs.GetComp[TileLayer](e.w, es[0]).Tint = gfx.RGBA(255, 0, 0, 255)
	e.run(0)
	if e.items()[0].Color != gfx.RGBA(255, 0, 0, 255) {
		t.Error("TileLayer.Tint not used")
	}
}

// skyWorld is a world of two rooms side by side, a at the origin and b 30
// further right, with a sky that repeats along X at half speed (the picture
// is 20 wide) and a picture that does neither.
func skyWorld() map[string]string {
	return map[string]string{mWorld: `{"format":"weakpixel.world","version":0,"defaultRoom":"a","tileSize":{"x":8,"y":8},"layers":[
		{"id":"sky","kind":"image","image":"bg.png","repeatX":true,"parallax":{"x":0.5,"y":1}},
		{"id":"house","kind":"image","image":"bg.png"}],"tilesets":[],"rooms":[
		{"id":"a","position":{"x":0,"y":0},"size":{"x":30,"y":30},"objects":[]},
		{"id":"b","position":{"x":30,"y":0},"size":{"x":30,"y":30},"objects":[]}]}`}
}

func TestExtractNoBackdrop(t *testing.T) {
	e := newXEnv(t, skyWorld())
	es := e.spawnTiles(mWorld+"#a", SpawnOptions{})
	e.look(gfx.Vec2{X: 8, Y: 8})
	count := func(layer int16) (n int) {
		e.run(0)
		for _, it := range e.items() {
			if it.Layer == layer {
				n++
			}
		}
		return n
	}
	if count(0) == 0 || count(1) == 0 {
		t.Fatal("want both layers drawn by default")
	}
	for _, en := range es {
		ecs.GetComp[TileLayer](e.w, en).NoBackdrop = true
	}
	if n := count(0); n != 0 {
		t.Errorf("sky drew %d times with NoBackdrop", n)
	}
	if count(1) == 0 {
		t.Error("NoBackdrop hid a layer that is no backdrop")
	}
}

// TestExtractWorldAnchor: with WorldAnchor the sky's pattern is the same
// whichever of the two rooms draws it; without, it starts at each room.
func TestExtractWorldAnchor(t *testing.T) {
	sky := func(room string, pos gfx.Vec2, anchor bool) (at []gfx.Vec2) {
		e := newXEnv(t, skyWorld())
		en := e.spawnTiles(mWorld+"#"+room, SpawnOptions{Pos: pos})[0]
		ecs.GetComp[TileLayer](e.w, en).WorldAnchor = anchor
		e.look(gfx.Vec2{X: 30, Y: 8})
		e.run(0)
		for _, it := range e.items() {
			if it.Layer == 0 {
				at = append(at, it.Pos)
			}
		}
		return at
	}
	b := gfx.Vec2{X: 30}
	if got, want := sky("b", b, true), sky("a", gfx.Vec2{}, true); len(want) == 0 || !slices.Equal(got, want) {
		t.Errorf("anchored to the world: b draws %v, a draws %v", got, want)
	}
	if slices.Equal(sky("b", b, false), sky("a", gfx.Vec2{}, false)) {
		t.Error("without WorldAnchor the two rooms should differ, or this test shows nothing")
	}
	// The axis that does not repeat stays at the room's corner.
	low := sky("a", gfx.Vec2{Y: 4}, true)
	if len(low) == 0 || low[0].Y != sky("a", gfx.Vec2{}, true)[0].Y+4 {
		t.Errorf("anchored sky of a lower room at %v", low)
	}
}

func TestExtractNoAllocs(t *testing.T) {
	if testing.CoverMode() != "" || raceEnabled {
		t.Skip("instrumentation allocates")
	}
	e := newXEnv(t, map[string]string{mWorld: plainMap("")})
	for range 3 {
		e.spawnTiles(mRoom, SpawnOptions{})
	}
	e.look(gfx.Vec2{X: 16, Y: 12})
	e.run(time.Millisecond) // warm up the queue
	if n := testing.AllocsPerRun(50, func() { e.run(16 * time.Millisecond) }); n != 0 {
		t.Fatalf("allocs per run = %v, want 0", n)
	}
	if e.queue.Len() == 0 {
		t.Fatal("nothing queued")
	}
}

// TestExtractScroll: a scrolling image repeats along its axis, moves by its
// speed also over the wrap at its width (20), covers the view at both ends of
// a tick, and is at the same place in two rooms.
func TestExtractScroll(t *testing.T) {
	world := func(speed string) map[string]string {
		w := skyWorld()
		w[mWorld] = strings.Replace(w[mWorld], `"repeatX":true,"parallax":{"x":0.5,"y":1}`, `"scroll":{"x":`+speed+`,"y":0}`, 1)
		return w
	}
	for _, tt := range []struct {
		speed string
		step  float32
	}{{"180", 3}, {"-180", -3}} {
		t.Run(tt.speed, func(t *testing.T) {
			e := newXEnv(t, world(tt.speed))
			en := e.spawnTiles(mWorld+"#a", SpawnOptions{})[0]
			m := MapStoreOf(e.srv).Get(ecs.GetComp[TileLayer](e.w, en).Map)
			if l := m.Layers[0]; !l.RepeatX || l.RepeatY || !l.Backdrop() {
				t.Fatalf("layer repeats %v, %v, backdrop %v", l.RepeatX, l.RepeatY, l.Backdrop())
			}
			e.look(gfx.Vec2{X: 8, Y: 8}) // sees 0..16
			for tick := range 20 {
				e.run(time.Second / 60)
				lo, hi := float32(math.Inf(1)), float32(math.Inf(-1))
				for _, it := range e.items() {
					if it.Layer != 0 {
						continue
					}
					if d := it.Pos.X - it.PrevPos.X; !it.HasPrev || math.Abs(float64(d-tt.step)) > 1e-3 {
						t.Fatalf("tick %d moved %v, want %v", tick, d, tt.step)
					}
					lo = min(lo, max(it.Pos.X, it.PrevPos.X)-10)
					hi = max(hi, min(it.Pos.X, it.PrevPos.X)+10)
				}
				if lo > 0 || hi < 16 {
					t.Fatalf("tick %d covers %v..%v during the whole tick, want 0..16", tick, lo, hi)
				}
			}
		})
	}
	at := func(room string, pos gfx.Vec2) float32 {
		e := newXEnv(t, world("50"))
		en := e.spawnTiles(mWorld+"#"+room, SpawnOptions{Pos: pos})[0]
		ecs.GetComp[TileLayer](e.w, en).WorldAnchor = true
		e.look(gfx.Vec2{X: 30, Y: 8})
		for range 30 {
			e.run(time.Second / 60)
		}
		return e.items()[0].Pos.X
	}
	if a, b := at("a", gfx.Vec2{}), at("b", gfx.Vec2{X: 30}); a != b {
		t.Errorf("the picture is at %v in room a and %v in b", a, b)
	}
}
