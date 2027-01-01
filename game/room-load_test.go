package game

import (
	"errors"
	"fmt"
	"image/color"
	"io/fs"
	"math"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/runtime/physics"
	"github.com/weakpixel/engine/runtime/tilemap"
)

// roomSprite is a full Sprite component with the given Layer.
func roomSprite(layer int) string {
	return fmt.Sprintf(`"Sprite":{"ID":"","Layer":%d,"Origin":{"X":0,"Y":0},"FlipX":false,"FlipY":false,"Tint":"#00000000","Blend":0,"Hidden":false}`, layer)
}

func roomAt(x, y int) string {
	return fmt.Sprintf(`"Transform":{"Pos":{"X":%d,"Y":%d},"Rot":0,"Scale":{"X":1,"Y":1}}`, x, y)
}

// roomParent attaches to parent; mode 0 is LayerRelative, 1 LayerAbsolute.
func roomParent(parent string, mode, offset int) string {
	return fmt.Sprintf(`"Parent":{"Entity":%q,"Local":{"Pos":{"X":5,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1},"PlaceMode":0,"LayerOffset":%d,"LayerMode":%d,"YSortSide":0}}`,
		parent, offset, mode)
}

// knightPrefab has a body (Layer 1), an absolute shadow under it (Layer 0)
// and a relative sword one over the body.
var knightPrefab = `{"objects":[
	{"id":"knight","components":{` + roomAt(0, 0) + `,` + roomSprite(1) + `}},
	{"id":"shadow","components":{` + roomAt(0, 0) + `,` + roomSprite(0) + `,` + roomParent("knight", 1, 0) + `}},
	{"id":"sword","components":{` + roomAt(0, 0) + `,` + roomSprite(0) + `,` + roomParent("knight", 0, 1) + `}}]}`

// roomObjects is the start room's objects; replace parts of it in tests.
var roomObjects = `[
	{"id":"hero","layer":"actors","components":{` + roomAt(10, 0) + `,` + roomSprite(2) + `}},
	{"id":"pet","components":{` + roomAt(0, 0) + `,` + roomSprite(0) + `,` + roomParent("hero", 0, 1) + `}},
	{"id":"badge","layer":"fx","components":{` + roomAt(0, 0) + `,` + roomSprite(5) + `,` + roomParent("hero", 1, 0) + `}},
	{"id":"k1","layer":"actors","prefab":"prefabs/knight.prefab.json","components":{"Transform":{"Pos":{"X":20}}}},
	{"id":"marker","components":{` + roomAt(1, 1) + `}}
]`

// roomLayers are roomWorld's layers: three objects layers (bands 0, 100
// and 200), the tile layer ground (300) and the data-only walls.
const roomLayers = `"layers":[{"id":"back","kind":"objects"},{"id":"actors","kind":"objects","ySort":true},{"id":"fx","kind":"objects","effect":{"clear":"#00000000"}},
	{"id":"ground","kind":"tiles","tilesets":["t"]},{"id":"walls","kind":"tiles","tilesets":["t"],"dataOnly":true}]`

// roomWorld is a world of two rooms; objects are the start room's.
func roomWorld(objects string) string {
	return `{"format":"weakpixel.world","version":0,"defaultRoom":"start","tileSize":{"x":8,"y":8},
	` + roomLayers + `,
	"tilesets":[{"id":"t","source":"t.tsj"}],
	"rooms":[
		{"id":"start","position":{"x":-64,"y":32},"size":{"x":64,"y":32},"layers":{
			"ground":{"width":2,"height":1,"tiles":[0,1]},
			"walls":{"cellOrigin":{"x":0,"y":3},"width":2,"height":1,"tiles":[2,2]}
		},"objects":` + objects + `},
		{"id":"loft","position":{"x":0,"y":0},"size":{"x":32,"y":32},"layers":{
			"ground":{"width":1,"height":1,"tiles":[3]}
		},"objects":[{"id":"lamp","layer":"back","components":{` + roomAt(4, 4) + `,` + roomSprite(0) + `}}]}
	]}`
}

func roomFiles(t *testing.T, world string) fstest.MapFS {
	m := mapFiles(t)
	return fstest.MapFS{
		"w.world.json":               {Data: []byte(world)},
		"t.tsj":                      m["t.tsj"],
		"t.png":                      m["t.png"],
		"prefabs/knight.prefab.json": {Data: []byte(knightPrefab)},
	}
}

func newRoomEngine(t *testing.T, fsys fstest.MapFS, onErr func(error)) *Engine {
	t.Helper()
	e := New(Config{NoAudio: true, InlineAssets: true, FS: fsys, OnAssetError: onErr})
	t.Cleanup(e.Close)
	return e
}

func mustLoadRoom(t *testing.T, e *Engine, world, room string) *Room {
	t.Helper()
	l, err := e.LoadRoom(world, room, tilemap.SpawnOptions{})
	if err != nil {
		t.Fatal(err)
	}
	tickUntil(t, e, func() bool { return l.Spawned() || l.Err() != nil }, func() {})
	return l
}

// objectOf returns the entity of the level object with the id.
func objectOf(t *testing.T, l *Room, id string) ecs.Entity {
	t.Helper()
	for _, o := range l.Objects() {
		if o.ID == id {
			return o.Entity
		}
	}
	t.Fatalf("no object %q", id)
	return ecs.Entity{}
}

func spriteLayer(e *Engine, en ecs.Entity) int16 { return ecs.GetComp[gfx.Sprite](e.World(), en).Layer }

func TestRoomScreenSpace(t *testing.T) {
	objects := `[
		{"id":"hud","components":{` + roomAt(4, 6) + `,"ScreenSpace":{}}},
		{"id":"child","components":{` + roomAt(0, 0) + `,"ScreenSpace":{},` + roomParent("hud", 0, 0) + `}},
		{"id":"actor","components":{` + roomAt(4, 6) + `}}
	]`
	for _, origin := range []gfx.Vec2{{}, {X: 640}, {X: -320, Y: 192}} {
		t.Run(fmt.Sprint(origin), func(t *testing.T) {
			doc := strings.Replace(roomWorld(objects), `"x":-64,"y":32`, fmt.Sprintf(`"x":%g,"y":%g`, origin.X, origin.Y), 1)
			e := newRoomEngine(t, roomFiles(t, doc), nil)
			room := mustLoadRoom(t, e, "w.world.json", "start")
			if err := room.Err(); err != nil {
				t.Fatal(err)
			}
			if err := e.Update(); err != nil {
				t.Fatal(err)
			}
			for id, want := range map[string]gfx.Vec2{
				"hud": {X: 4, Y: 6}, "child": {X: 9, Y: 6}, "actor": origin.Add(gfx.Vec2{X: 4, Y: 6}),
			} {
				if got := ecs.GetComp[gfx.Transform](e.World(), objectOf(t, room, id)).Pos; got != want {
					t.Errorf("%s at %v, want %v", id, got, want)
				}
			}
		})
	}
}

func TestLoadRoom(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, roomWorld(roomObjects)), nil)
	l := mustLoadRoom(t, e, "w.world.json", "") // the default room
	if err := l.Err(); err != nil {
		t.Fatal(err)
	}
	if w, r := l.World(), l.ID(); w != "w.world.json" || r != "start" || l.Path() != "w.world.json#start" {
		t.Fatalf("Room = %q, %q; Path %q", w, r, l.Path())
	}
	if l.Bounds() != (gfx.Rect{Min: gfx.Vec2{X: -64, Y: 32}, Max: gfx.Vec2{X: 0, Y: 64}}) {
		t.Fatalf("Bounds = %v", l.Bounds())
	}

	// One map at the room position; the data-only layer spawns nothing.
	if len(l.Map().Layers) != 1 || l.Map().Pos != (gfx.Vec2{X: -64, Y: 32}) {
		t.Fatalf("map = %+v", l.Map())
	}
	ground := ecs.GetComp[tilemap.TileLayer](e.World(), l.Map().Layers[0])
	if ground.Layer != 300 {
		t.Fatalf("ground layer = %d, want the base of its band, 300", ground.Layer)
	}

	// Layer resolution at spawn, before any system ran on the objects.
	if err := e.Update(); err != nil { // the hierarchy derives the relative children
		t.Fatal(err)
	}
	w := e.World()
	tests := []struct {
		id    string
		layer int16
	}{
		{"hero", 102},      // actors + 2
		{"pet", 103},       // relative child: hero + 1, by the hierarchy
		{"badge", 205},     // absolute child in its own band: fx + 5, a reference across bands
		{"k1", 101},        // prefab root: actors + 1
		{"k1/shadow", 100}, // absolute part: actors + 0, under the body
		{"k1/sword", 102},  // relative part: body + 1
	}
	for _, tt := range tests {
		if got := spriteLayer(e, objectOf(t, l, tt.id)); got != tt.layer {
			t.Errorf("%s layer = %d, want %d", tt.id, got, tt.layer)
		}
	}
	if !ecs.HasComp[gfx.Transform](w, objectOf(t, l, "marker")) || ecs.HasComp[gfx.Sprite](w, objectOf(t, l, "marker")) {
		t.Fatal("marker")
	}

	// Roots move by the room position; children follow their parent.
	if p := ecs.GetComp[gfx.Transform](w, objectOf(t, l, "hero")).Pos; p != (gfx.Vec2{X: -54, Y: 32}) {
		t.Errorf("hero at %v", p)
	}
	if p := ecs.GetComp[gfx.Transform](w, objectOf(t, l, "marker")).Pos; p != (gfx.Vec2{X: -63, Y: 33}) {
		t.Errorf("marker at %v", p)
	}
	if p := ecs.GetComp[gfx.Transform](w, objectOf(t, l, "pet")).Pos; p != (gfx.Vec2{X: -49, Y: 32}) {
		t.Errorf("pet at %v, want hero + 5", p)
	}

	// The world's layers are installed.
	if !e.Layers().Options(150).YSort || e.Layers().Options(50).YSort || e.Layers().Options(250).YSort {
		t.Error("Y-sort not on the actors band only")
	}
	if e.Groups().Len() != 1 || e.Groups().Free(200, 299) {
		t.Error("fx effect group not installed")
	}
	if e.WorldLayers().Base("fx") != 200 || l.LayerTable().Base("actors") != 100 {
		t.Error("layer tables")
	}

	e.UnloadRoom(l)
	if e.Layers().Options(150).YSort || e.Groups().Len() != 0 || e.WorldLayers().Len() != 0 || len(e.worlds) != 0 {
		t.Fatal("unloading the last room left the world installed")
	}
	if n := count(ecs.NewView1[gfx.Transform](w)); n != 0 {
		t.Fatalf("%d entities left", n)
	}
}

// TestLoadRoomSharesWorld checks that two rooms of a world share the world
// scope: the second reloads no tileset, and the world stays installed until
// its last room unloads.
func TestLoadRoomSharesWorld(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, roomWorld(roomObjects)), nil)
	start := mustLoadRoom(t, e, "w.world.json", "start")
	ts := tilemap.LoadTileset(e.Assets().Global(), "t.tsj")
	before := e.Stores().Tilesets().Get(ts)

	loft := mustLoadRoom(t, e, "w.world.json", "loft")
	if err := loft.Err(); err != nil {
		t.Fatal(err)
	}
	if len(e.worlds) != 1 || e.worlds["w.world.json"].rooms != 2 {
		t.Fatalf("world scopes = %v", e.worlds)
	}
	e.UnloadRoom(start)
	if err := e.Update(); err != nil {
		t.Fatal(err)
	}
	if e.Stores().Tilesets().Get(ts) != before {
		t.Fatal("the tileset was reloaded")
	}
	if !e.Layers().Options(150).YSort || e.WorldLayers().Len() != 5 {
		t.Fatal("the world was uninstalled while a room of it is loaded")
	}
	if got := spriteLayer(e, objectOf(t, loft, "lamp")); got != 0 {
		t.Fatalf("lamp layer = %d", got)
	}
	floor := ecs.GetComp[tilemap.TileLayer](e.World(), loft.Map().Layers[0])
	if floor.Layer != 300 {
		t.Fatalf("floor layer = %d", floor.Layer)
	}
	e.UnloadRoom(loft)
	if len(e.worlds) != 0 || e.WorldLayers().Len() != 0 {
		t.Fatal("world scope kept")
	}
}

// TestWorldLayerVisible: game code hides and shows a layer's band; the
// next room of the same world keeps it, and unloading the world shows it.
func TestWorldLayerVisible(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, roomWorld(roomObjects)), nil)
	mustPanic(t, `game: SetWorldLayerVisible: unknown layer "actors"`, func() { e.SetWorldLayerVisible("actors", false) })
	start := mustLoadRoom(t, e, "w.world.json", "start")
	if !e.WorldLayerVisible("actors") || e.Layers().Hidden(150) {
		t.Fatal("actors starts hidden")
	}
	e.SetWorldLayerVisible("actors", false)
	if e.WorldLayerVisible("actors") || !e.Layers().Hidden(100) || !e.Layers().Hidden(199) || e.Layers().Hidden(200) {
		t.Fatal("hiding actors did not hide exactly its band")
	}
	mustPanic(t, `game: SetWorldLayerVisible: unknown layer "nope"`, func() { e.SetWorldLayerVisible("nope", true) })
	loft := mustLoadRoom(t, e, "w.world.json", "loft")
	if e.WorldLayerVisible("actors") {
		t.Error("the next room of the world showed actors again")
	}
	e.UnloadRoom(start)
	e.UnloadRoom(loft)
	if err := e.Update(); err != nil {
		t.Fatal(err)
	}
	if e.Layers().Hidden(150) {
		t.Error("the band stayed hidden after the world went")
	}
}

// TestWorldLayerGroup: game code changes a layer's effect; the next room of
// the world keeps it, ResetWorldLayers and a new load of the world start
// from the file.
func TestWorldLayerGroup(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, roomWorld(roomObjects)), nil)
	e.ResetWorldLayers() // no world: nothing
	if _, ok := e.WorldLayerGroup("fx"); ok {
		t.Fatal("a group without a world")
	}
	start := mustLoadRoom(t, e, "w.world.json", "start")
	if _, ok := e.WorldLayerGroup("actors"); ok {
		t.Fatal("a group for a layer without an effect")
	}
	param := func() float32 {
		t.Helper()
		g, ok := e.WorldLayerGroup("fx")
		if !ok {
			t.Fatal("no group for fx")
		}
		return e.Groups().Options(g).Params[0]
	}
	set := func() {
		g, _ := e.WorldLayerGroup("fx")
		o := e.Groups().Options(g)
		o.Params[0] = 3
		e.Groups().Set(g, o)
	}
	if n := testing.AllocsPerRun(50, set); n != 0 {
		t.Errorf("%v allocs per change, want 0", n)
	}
	loft := mustLoadRoom(t, e, "w.world.json", "loft")
	if param() != 3 {
		t.Error("the next room of the world lost the change")
	}
	e.ResetWorldLayers()
	if param() != 0 {
		t.Error("ResetWorldLayers kept the change")
	}
	set()
	e.UnloadRoom(start)
	e.UnloadRoom(loft)
	if err := e.Update(); err != nil {
		t.Fatal(err)
	}
	mustLoadRoom(t, e, "w.world.json", "start")
	if param() != 0 {
		t.Error("the world loaded again with the old change")
	}
}

// TestReloadUpdatesWorldLayers: a reload of the world changes the layers
// under the spawned rooms, but only what the new text changes.
func TestReloadUpdatesWorldLayers(t *testing.T) {
	text := roomWorld(roomObjects)
	var errs []error
	e := newRoomEngine(t, roomFiles(t, text), func(err error) { errs = append(errs, err) })
	mustLoadRoom(t, e, "w.world.json", "start")
	reload := func(old, new string) {
		t.Helper()
		if !strings.Contains(text, old) {
			t.Fatalf("the world has no %s", old)
		}
		text = strings.Replace(text, old, new, 1)
		e.SetWorldData("w.world.json", []byte(text))
		for range 5 {
			if err := e.Update(); err != nil {
				t.Fatal(err)
			}
		}
	}
	fx := func() render.GroupOptions {
		t.Helper()
		g, ok := e.WorldLayerGroup("fx")
		if !ok {
			t.Fatal("no group for fx")
		}
		return e.Groups().Options(g)
	}
	g, _ := e.WorldLayerGroup("fx")
	o := fx()
	o.Params[0] = 3
	e.Groups().Set(g, o)

	reload(`"tiles":[0,1]`, `"tiles":[1,1]`)
	if fx().Params[0] != 3 {
		t.Error("painting a tile took back what the game changed")
	}
	reload(`"clear":"#00000000"`, `"clear":"#ff0000"`)
	if o := fx(); o.Clear != (color.RGBA{R: 255, A: 255}) || o.Params[0] != 0 {
		t.Errorf("after a new clear: %+v", o)
	}
	reload(`{"id":"back","kind":"objects"`, `{"id":"back","kind":"objects","visible":false`)
	if e.WorldLayerVisible("back") {
		t.Error("the layer the new text hides still shows")
	}
	if len(errs) != 0 {
		t.Fatal(errs)
	}

	game := e.Groups().Add(render.GroupOptions{From: 50, To: 50})
	reload(`{"id":"back","kind":"objects"`, `{"id":"back","kind":"objects","effect":{}`)
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "layers[back].effect: band 0..99 overlaps") {
		t.Errorf("errors %v, want the overlap once", errs)
	}
	e.Groups().Remove(game)

	if n := testing.AllocsPerRun(50, e.syncWorldLayers); n != 0 {
		t.Errorf("%v allocs without a reload, want 0", n)
	}
}

// TestLoadRoomComplete: a room with SpawnOptions.Complete spawns with its
// assets loaded, and a missing one does not hold it back for good.
func TestLoadRoomComplete(t *testing.T) {
	sprite := func(id string) string {
		return `[{"layer":"actors","components":{` + roomAt(4, 4) + `,"Sprite":{"ID":"` + id + `"}}}]`
	}
	for _, tt := range []struct {
		name, sprite string
		complete     bool
		early        bool // spawned before its assets are done
	}{
		{"complete", "t.png", true, false},
		{"missing asset", "nope.png", true, false},
		{"default", "nope.png", false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newRoomEngine(t, roomFiles(t, roomWorld(sprite(tt.sprite))), func(error) {})
			l, err := e.LoadRoom("w.world.json", "start", tilemap.SpawnOptions{Complete: tt.complete})
			if err != nil {
				t.Fatal(err)
			}
			tickUntil(t, e, l.Spawned, func() {})
			if early := !l.Done(); early != tt.early {
				t.Errorf("spawned before its assets were done: %v, want %v", early, tt.early)
			}
		})
	}
}

// TestLoadRoomSwapsWorlds checks that a room of another world replaces the
// installed world's Y-sort and effect groups.
func TestLoadRoomSwapsWorlds(t *testing.T) {
	files := roomFiles(t, roomWorld(roomObjects))
	other := strings.Replace(roomWorld(`[]`), `{"id":"back","kind":"objects"},{"id":"actors","kind":"objects","ySort":true},{"id":"fx","kind":"objects","effect":{"clear":"#00000000"}}`,
		`{"id":"back","kind":"objects","ySort":true},{"id":"actors","kind":"objects"},{"id":"fx","kind":"objects"}`, 1)
	files["o.world.json"] = &fstest.MapFile{Data: []byte(other)}
	e := newRoomEngine(t, files, nil)
	a := mustLoadRoom(t, e, "w.world.json", "start")
	b := mustLoadRoom(t, e, "o.world.json", "start")
	if a.Err() != nil || b.Err() != nil {
		t.Fatal(a.Err(), b.Err())
	}
	if !e.Layers().Options(50).YSort || e.Layers().Options(150).YSort || e.Groups().Len() != 0 {
		t.Fatal("the second world's layers are not installed alone")
	}
	// Unloading the first world's room does not touch the installed world.
	e.UnloadRoom(a)
	if !e.Layers().Options(50).YSort {
		t.Fatal("unloading another world uninstalled the installed one")
	}
}

func TestLoadRoomErrors(t *testing.T) {
	tests := []struct {
		name, world, room string
		want              []string
	}{
		{"unknown room", roomWorld(roomObjects), "attic", []string{`game: LoadRoom "w.world.json#attic": rooms: unknown room "attic"`}},
		{"drawing object without layer", roomWorld(strings.Replace(roomObjects, `{"id":"hero","layer":"actors",`, `{"id":"hero",`, 1)), "start",
			[]string{`rooms[start].objects[hero]: draws (Sprite) but has no layer`}},
		{"offset out of range", roomWorld(strings.Replace(roomObjects, roomAt(10, 0)+`,`+roomSprite(2), roomAt(10, 0)+`,`+roomSprite(100), 1)), "start",
			[]string{`rooms[start].objects[hero]: Sprite.Layer 100 is a sublayer offset outside 0..99`}},
		{"prefab part out of range", strings.Replace(roomWorld(roomObjects), `"layer":"actors","prefab"`, `"layer":"actors","children":{"shadow":{"Sprite":{"Layer":-1}}},"prefab"`, 1), "start",
			[]string{`rooms[start].objects[k1].children[shadow]: Sprite.Layer -1 is a sublayer offset outside 0..99`}},
		{"unknown layer", roomWorld(strings.Replace(roomObjects, `"layer":"fx"`, `"layer":"fz"`, 1)), "start",
			[]string{`rooms[start].objects[badge].layer: unknown layer "fz"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var reported []error
			e := newRoomEngine(t, roomFiles(t, tt.world), func(err error) { reported = append(reported, err) })
			l := mustLoadRoom(t, e, "w.world.json", tt.room)
			err := l.Err()
			if err == nil || l.Spawned() {
				t.Fatal("room spawned")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("err %q\nmissing %q", err, w)
				}
			}
			if len(reported) != 1 {
				t.Errorf("reported %d errors", len(reported))
			}
			if n := count(ecs.NewView1[gfx.Transform](e.World())); n != 0 {
				t.Errorf("%d entities left by a failed room", n)
			}
		})
	}
}

func TestLoadRoomBadKey(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, roomWorld(roomObjects)), nil)
	if _, err := e.LoadRoom("w.json", "", tilemap.SpawnOptions{}); err == nil || !strings.Contains(err.Error(), `game: LoadRoom "w.json": want a .world.json world`) {
		t.Fatalf("err = %v", err)
	}
	if len(e.Rooms()) != 0 {
		t.Fatal("a refused room was listed")
	}
}

// TestLoadRoomPacked checks a world inside a packed library package: the
// room spawns once the pack is mounted, a second room of the world mounts
// nothing, and the pack stays mounted until the world's last room unloads.
func TestLoadRoomPacked(t *testing.T) {
	m := mapFiles(t)
	world := strings.ReplaceAll(roomWorld(roomObjects), `"source":"t.tsj"`, `"source":"forest/t.tsj"`)
	world = strings.ReplaceAll(world, `prefabs/knight.prefab.json`, `forest/knight.prefab.json`)
	files := fstest.MapFS{
		"global/ui.png":             m["t.png"],
		"forest/forest.world.json":  {Data: []byte(world)},
		"forest/t.tsj":              m["t.tsj"],
		"forest/t.png":              m["t.png"],
		"forest/knight.prefab.json": {Data: []byte(knightPrefab)},
	}
	e := newLibraryEngine(t, packedLibrary(t, files), nil)

	start, err := e.LoadRoom("forest/forest.world.json", "start", tilemap.SpawnOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if start.Spawned() || start.Done() {
		t.Fatal("a packed room spawned before its pack was mounted")
	}
	tickUntil(t, e, func() bool { return start.Spawned() && start.Done() }, func() {})
	if err := start.Err(); err != nil {
		t.Fatal(err)
	}
	if got := e.Library().Mounted(); !slices.Equal(got, []string{"forest", "global"}) && !slices.Equal(got, []string{"global", "forest"}) {
		t.Fatalf("mounted = %v", got)
	}

	// The pack is mounted: the second room starts at once, from the world
	// scope's hold.
	loft, err := e.LoadRoom("forest/forest.world.json", "loft", tilemap.SpawnOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !loft.started {
		t.Fatal("the second room waited for a pack")
	}
	tickUntil(t, e, loft.Spawned, func() {})

	e.UnloadRoom(start)
	if err := e.Update(); err != nil {
		t.Fatal(err)
	}
	if _, err := fs.ReadFile(e.Library().FS(), "forest/t.tsj"); err != nil {
		t.Fatalf("pack unmounted while a room of the world is loaded: %v", err)
	}
	e.UnloadRoom(loft)
	if err := e.Update(); err != nil {
		t.Fatal(err)
	}
	if _, err := fs.ReadFile(e.Library().FS(), "forest/t.tsj"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("pack still mounted after the last room: %v", err)
	}

	if _, err := e.LoadRoom("nope/x.world.json", "", tilemap.SpawnOptions{}); err == nil ||
		!strings.Contains(err.Error(), `game: LoadRoom "nope/x.world.json": the library has no package nope`) {
		t.Fatalf("unknown package: %v", err)
	}
}

// wallLayer is the collision category the room tests name "room-wall".
const wallLayer = collision.Categories(1 << 9)

// TestLoadRoomCollision checks that a data-only tile layer with a
// collisionCategory collides at the room's (negative) position, and that its
// grid leaves the Space with the room.
func TestLoadRoomCollision(t *testing.T) {
	collision.NameCategories(map[collision.Categories]string{wallLayer: "room-wall"})
	files := roomFiles(t, strings.Replace(roomWorld(roomObjects), `"id":"walls",`, `"id":"walls","collisionCategory":"room-wall",`, 1))
	files["t.tsj"] = &fstest.MapFile{Data: []byte(`{"name":"t","image":"t.png","tilewidth":8,"tileheight":8,"columns":2,"tilecount":4,
		"tiles":[{"id":2,"objectgroup":{"objects":[{"id":1,"x":0,"y":0,"width":8,"height":8}]}}]}`)}
	e := newRoomEngine(t, files, nil)
	l := mustLoadRoom(t, e, "w.world.json", "start")
	if err := l.Err(); err != nil {
		t.Fatal(err)
	}
	space := ecs.GetResourceOrNil[collision.Space](e.World())
	if space == nil {
		t.Fatal("no Space")
	}
	var grids []collision.TileGrid
	for g, opts := range space.TileGrids() {
		if opts.Category != wallLayer {
			t.Errorf("grid category = %v", opts.Category)
		}
		grids = append(grids, g)
	}
	if len(grids) != 1 {
		t.Fatalf("%d grids, want 1", len(grids))
	}
	// The walls are cells (0,3) and (1,3) of a room at (-64, 32).
	g := grids[0].(*tilemap.CollisionGrid)
	for _, tt := range []struct {
		pos   gfx.Vec2
		solid bool
	}{{gfx.Vec2{X: -60, Y: 60}, true}, {gfx.Vec2{X: -52, Y: 60}, true}, {gfx.Vec2{X: -44, Y: 60}, false}, {gfx.Vec2{X: 4, Y: 28}, false}} {
		if got := g.SolidAt(tt.pos); got != tt.solid {
			t.Errorf("SolidAt(%v) = %v, want %v", tt.pos, got, tt.solid)
		}
	}
	if hit, ok := space.Raycast(gfx.Vec2{X: -100, Y: 60}, gfx.Vec2{X: 0, Y: 60}, wallLayer); !ok || hit.Point.X != -64 {
		t.Errorf("Raycast = %+v, %v; want a hit at x -64", hit, ok)
	}

	e.UnloadRoom(l)
	for range space.TileGrids() {
		t.Fatal("the room's grid is still in the Space")
	}
}

// TestLoadRoomOneWay: the tiles of a layer with oneWay stop a body that falls
// on them and let it through from below.
func TestLoadRoomOneWay(t *testing.T) {
	collision.NameCategories(map[collision.Categories]string{wallLayer: "room-wall"})
	files := roomFiles(t, strings.Replace(roomWorld(roomObjects), `"id":"walls",`, `"id":"walls","collisionCategory":"room-wall","oneWay":"up",`, 1))
	files["t.tsj"] = &fstest.MapFile{Data: []byte(`{"name":"t","image":"t.png","tilewidth":8,"tileheight":8,"columns":2,"tilecount":4,
		"tiles":[{"id":2,"objectgroup":{"objects":[{"id":1,"x":0,"y":0,"width":8,"height":8}]}}]}`)}
	e := newRoomEngine(t, files, nil)
	mustLoadRoom(t, e, "w.world.json", "start")
	w := e.World()
	// The platform is 16 wide with its top at y 56 and its bottom at 64.
	for _, tt := range []struct {
		name     string
		from, by float32
		want     float32
	}{{"falls on it", 40, 40, 54}, {"jumps through", 80, -40, 40}} {
		body := ecs.NewEntity2(w, gfx.Transform{Pos: gfx.Vec2{X: -56, Y: tt.from}},
			collision.Collider{Offset: gfx.Vec2{X: -2, Y: -2}, Size: gfx.Vec2{X: 4, Y: 4}, ReactsTo: wallLayer})
		physics.MoveAndSlide(w, body, gfx.Vec2{Y: tt.by}, physics.MoveOptions{})
		if y := ecs.GetComp[gfx.Transform](w, body).Pos.Y; math.Abs(float64(y-tt.want)) > 0.1 {
			t.Errorf("%s: y %v, want %v", tt.name, y, tt.want)
		}
	}
}

func TestLoadRoomCollisionErrors(t *testing.T) {
	// No collisionCategory: the World gets no Space.
	e := newRoomEngine(t, roomFiles(t, roomWorld(roomObjects)), nil)
	mustLoadRoom(t, e, "w.world.json", "start")
	if ecs.GetResourceOrNil[collision.Space](e.World()) != nil {
		t.Fatal("a room without collision categories created a Space")
	}

	for _, tt := range []struct{ name, set, want string }{
		{"old key", `"collisionLayer":"wall"`, `layers[walls].collisionLayer: the key is "collisionCategory" now`},
		{"one-way without a category", `"oneWay":"up"`, "layers[walls].oneWay: needs a collisionCategory"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			files := roomFiles(t, strings.Replace(roomWorld(roomObjects), `"id":"walls",`, `"id":"walls",`+tt.set+`,`, 1))
			e := newRoomEngine(t, files, func(error) {})
			_, err := e.LoadRoom("w.world.json", "start", tilemap.SpawnOptions{})
			if err == nil {
				err = mustLoadRoom(t, e, "w.world.json", "start").Err()
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

// onlyTileset fails the test unless err is the missing tileset's own error:
// the level's Err lists the failed assets it holds, and the room and its
// world are not among them.
func onlyTileset(t *testing.T, err error) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), "t.tsj") || strings.Contains(err.Error(), "w.world.json") {
		t.Fatalf("Room.Err = %v, want the tileset's error alone", err)
	}
}

// TestLoadRoomMissingTileset: a world whose tileset file is missing still
// loads its rooms. The tile layers spawn with placeholder tiles and the
// objects spawn; the tileset's own error is the only one reported. Restoring
// the file brings the real tiles back without a reload of the room.
func TestLoadRoomMissingTileset(t *testing.T) {
	files := roomFiles(t, roomWorld(roomObjects))
	tsj, png := files["t.tsj"], files["t.png"]
	files["tiles.world.json"] = &fstest.MapFile{Data: []byte(strings.Replace(roomWorld(roomObjects),
		`"id":"ground",`, `"id":"ground","chunked":false,`, 1))}
	delete(files, "t.tsj")
	delete(files, "t.png")
	var errs []error
	e := newRoomEngine(t, files, func(err error) { errs = append(errs, err) })

	for _, world := range []string{"w.world.json", "tiles.world.json"} {
		l, err := e.LoadRoom(world, "start", tilemap.SpawnOptions{})
		if err != nil {
			t.Fatal(err)
		}
		tickUntil(t, e, func() bool { return l.Spawned() || l.Err() != nil }, func() {})
		onlyTileset(t, l.Err())
		if len(l.Objects()) == 0 || len(l.Map().Layers) == 0 {
			t.Fatalf("%s: objects %d, layers %d", world, len(l.Objects()), len(l.Map().Layers))
		}
		m := e.Stores().Maps().Get(l.Map().Handle)
		if tile, ok := m.Tile(1); !ok || !tile.Placeholder {
			t.Errorf("%s: tile 1 = %+v, %v", world, tile, ok)
		}
		e.UnloadRoom(l)
	}
	// LoadRoomData: the editor's way in, with the text of the room.
	l, err := e.LoadRoomData("w.world.json", "start", []byte(roomWorld(roomObjects)), tilemap.SpawnOptions{NoObjects: true})
	if err != nil {
		t.Fatal(err)
	}
	tickUntil(t, e, func() bool { return l.Spawned() || l.Err() != nil }, func() {})
	onlyTileset(t, l.Err())

	// The missing file is reported once, by the tileset itself.
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "t.tsj") || strings.Contains(errs[0].Error(), "w.world.json") {
		t.Fatalf("reported %d errors: %v", len(errs), errs)
	}

	// Restoring the file brings the real tiles back, in the same layers.
	layers := slices.Clone(l.Map().Layers)
	files["t.tsj"], files["t.png"] = tsj, png
	e.Assets().Changed("t.tsj")
	mh := l.Map().Handle
	maps := e.Stores().Maps()
	tickUntil(t, e, func() bool {
		tile, ok := maps.Get(mh).Tile(1)
		return ok && !tile.Placeholder
	}, func() {})
	for i, en := range l.Map().Layers {
		if !e.World().IsAlive(en) || en != layers[i] {
			t.Errorf("layer %d was respawned", i)
		}
	}
}

// A room whose world still loads has no assets yet and must not read as
// done: package room takes a room that is done but not spawned as failed.
func TestLoadRoomNotDoneBeforeWorld(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, roomWorld("[]")), nil)
	r, err := e.LoadRoom("w.world.json", "start", tilemap.SpawnOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Done() {
		t.Error("done before the world was read")
	}
	tickUntil(t, e, r.Spawned, func() {})
	if !r.Done() {
		t.Error("not done after it spawned")
	}
}

// TestRoomTileCategories: a tile with a collision category of its own has that
// one and not the layer's, and is solid as a whole when it has no shape.
func TestRoomTileCategories(t *testing.T) {
	collision.NameCategories(map[collision.Categories]string{wallLayer: "room-wall"})
	tileset := func(props string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte(`{"name":"t","image":"t.png","tilewidth":8,"tileheight":8,"columns":2,"tilecount":4,"tiles":[
			{"id":1,"properties":[` + props + `]},
			{"id":2,"objectgroup":{"objects":[{"id":1,"x":0,"y":0,"width":8,"height":8}]}}]}`)}
	}
	world := strings.Replace(roomWorld(roomObjects), `"id":"walls",`, `"id":"walls","collisionCategory":"room-wall",`, 1)
	world = strings.Replace(world, `"tiles":[2,2]`, `"tiles":[2,1]`, 1)
	files := roomFiles(t, world)
	files["t.tsj"] = tileset(`{"name":"collisionCategory","type":"string","value":"room-hazard"}`)
	e := newRoomEngine(t, files, nil)
	if err := mustLoadRoom(t, e, "w.world.json", "start").Err(); err != nil {
		t.Fatal(err)
	}
	hazard, ok := collision.CategoryNamed("room-hazard")
	if !ok {
		t.Fatal("no category room-hazard")
	}
	space := collision.SpaceOf(e.World())
	// Cells (0,3), a wall, and (1,3), a spike, of a room at (-64, 32).
	for _, tt := range []struct {
		name string
		x    float32
		of   collision.Categories
		want bool
	}{
		{"wall is a wall", -60, wallLayer, true}, {"wall is no hazard", -60, hazard, false},
		{"spike is a hazard", -52, hazard, true}, {"spike is no wall", -52, wallLayer, false},
		{"between the two", -56, wallLayer | hazard, true}, {"edge of the wall alone", -56, wallLayer, false},
	} {
		if _, got := space.Raycast(gfx.Vec2{X: tt.x, Y: 40}, gfx.Vec2{X: tt.x, Y: 62}, tt.of); got != tt.want {
			t.Errorf("%s: hit = %v, want %v", tt.name, got, tt.want)
		}
	}
	// The spike's cell, from 1 to 7 of its 8 pixels.
	spike := gfx.Rect{Min: gfx.Vec2{X: -55, Y: 57}, Max: gfx.Vec2{X: -49, Y: 63}}
	if !space.Overlaps(spike, hazard, collision.OverlapOptions{}) || space.Overlaps(spike, wallLayer, collision.OverlapOptions{}) {
		t.Error("the spike's area: want the hazard only")
	}

	files["t.tsj"] = tileset(`{"name":"collisionCategory","type":"int","value":1}`)
	err := mustLoadRoom(t, newRoomEngine(t, files, nil), "w.world.json", "start").Err()
	if want := `layers[walls]: tileset "t": tile 1: property collisionCategory: want type string, not int`; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("wrong type: %v, want %q", err, want)
	}
}
