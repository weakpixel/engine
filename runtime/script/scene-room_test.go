package script

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/room"
)

// oneObjectWorld is a world whose room "a" at (8, 0) has one object and a
// tile layer with one tile, class "mud", in its first cell.
const oneObjectWorld = `{"format":"weakpixel.world","version":0,"defaultRoom":"a","tileSize":{"x":8,"y":8},
	"tilesets":[{"id":"t","source":"t.tsj"}],
	"layers":[{"id":"ground","kind":"tiles","tilesets":["t"]},{"id":"main","kind":"objects"}],
	"rooms":[{"id":"a","position":{"x":8,"y":0},"size":{"x":16,"y":8},
		"layers":{"ground":{"width":2,"height":1,"tiles":[1,null]}},
		"objects":[{"components":{"Transform":{"Pos":{"X":1,"Y":2}}}}]}]}`

// roomTestFiles is [oneObjectWorld] with its tileset.
func roomTestFiles() map[string]string {
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 16, 8))); err != nil {
		panic(err)
	}
	return map[string]string{
		"w.world.json": oneObjectWorld,
		"t.png":        img.String(),
		"t.tsj": `{"name":"t","image":"t.png","tilewidth":8,"tileheight":8,"columns":2,"tilecount":2,"tiles":[{"id":1,"class":"mud","properties":[
			{"name":"speed","type":"float","value":0.5},{"name":"depth","type":"int","value":3},{"name":"wet","type":"bool","value":true},
			{"name":"sound","type":"string","value":"splash"},{"name":"shade","type":"color","value":"#ff102030"},{"name":"link","type":"object","value":4}]}]}`,
	}
}

func TestSceneNamespace(t *testing.T) {
	te := newTestEngine(t, nil)
	pause := game.NewScene("pause", game.SceneOptions{})
	te.e.AddScene(pause)
	m := te.load(t, `
func push() { scene.Push("pause") }
func pushMissing() { scene.Push("title") }
func pop() { scene.Pop() }
func names() { return scene.Top(), scene.Name() }
func pushOnLayer(n) { scene.PushOnLayer("pause", n) }
func replaceOnLayer(n) { scene.ReplaceOnLayer("pause", n) }
func layer() { return scene.Layer() }
`)
	if _, err := te.call(t, m, "pop"); err == nil || !strings.Contains(err.Error(), "scene.Pop: only the root scene is on the stack") {
		t.Fatalf("Pop on the root: %v", err)
	}
	if _, err := te.call(t, m, "pushMissing"); err == nil || !strings.Contains(err.Error(), `scene.Push: no scene "title"`) {
		t.Fatalf("Push of an unknown scene: %v", err)
	}
	if _, err := te.call(t, m, "push"); err != nil {
		t.Fatal(err)
	}
	if te.e.Top() != te.e.Root() {
		t.Fatal("the push applied before the next Update")
	}
	gametest.Step(t, te.e, 1)
	if te.e.Top() != pause {
		t.Fatalf("top = %q after Update, want pause", te.e.Top().Name())
	}
	if res, err := te.call(t, m, "names"); err != nil || format(res) != "pause root" {
		t.Fatalf("names: %s, %v", format(res), err)
	}
	if _, err := te.call(t, m, "pop"); err != nil {
		t.Fatal(err)
	}
	gametest.Step(t, te.e, 1)
	if te.e.Top() != te.e.Root() {
		t.Fatal("not popped")
	}

	for _, tt := range []struct {
		fn   string
		arg  int64
		want string
	}{
		{"pushOnLayer", 40000, "scene.PushOnLayer: layer 40000 is not in -32768..32767"},
		{"replaceOnLayer", 5, "scene.ReplaceOnLayer: only the root scene is on the stack"},
		{"layer", 0, `scene.Layer: scene "root" was not opened on a layer`},
	} {
		args := []goscript.Value{goscript.Int(tt.arg)}
		if tt.fn == "layer" {
			args = nil
		}
		if _, err := te.call(t, m, tt.fn, args...); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: error %v, want %q", tt.fn, err, tt.want)
		}
	}
	for _, fn := range []string{"pushOnLayer", "replaceOnLayer"} {
		n := int64(len(fn))
		if _, err := te.call(t, m, fn, goscript.Int(n)); err != nil {
			t.Fatal(err)
		}
		gametest.Step(t, te.e, 1)
		if l, ok := pause.Layer(); te.e.Top() != pause || !ok || int64(l) != n {
			t.Errorf("%s: top %q on layer %d, %v", fn, te.e.Top().Name(), l, ok)
		}
	}
}

func TestRoomLoad(t *testing.T) {
	te := newTestEngine(t, roomTestFiles())
	m := te.load(t, `
var r = nil
func load() { r = room.Load("w.world.json", ""); return r.Loaded(), r.Path(), r.World() }
func state() { return r.Loaded(), r.Spawned(), r.ID(), r.Err() }
func unload() { room.Unload(r); room.Unload(r) }
func badKey() { room.Load("nope.json", "") }
func badArg() { room.Load("w.world.json", 1) }
func bounds() { return r.Bounds() }
`)
	objects := func() (n int) {
		for _, r := range te.e.Rooms() {
			n += len(r.Objects())
		}
		return n
	}
	if res, err := te.call(t, m, "load"); err != nil || format(res) != "true w.world.json w.world.json" {
		t.Fatalf("load: %s, %v", format(res), err)
	}
	gametest.StepUntil(t, te.e, 60, "the room spawns", func() bool { return objects() == 1 })
	if res, err := te.call(t, m, "state"); err != nil || format(res) != "true true a " {
		t.Fatalf("state: %s, %v; want loaded and spawned, no error", format(res), err)
	}
	if _, err := te.call(t, m, "bounds"); err != nil {
		t.Fatal(err)
	}
	if _, err := te.call(t, m, "unload"); err != nil {
		t.Fatal(err)
	}
	if len(te.e.Rooms()) != 0 {
		t.Fatal("the room is loaded after room.Unload")
	}
	if res, err := te.call(t, m, "state"); err != nil || format(res) != "false nil nil nil" {
		t.Fatalf("state of an unloaded room: %s, %v", format(res), err)
	}
	if _, err := te.call(t, m, "badKey"); err == nil || !strings.Contains(err.Error(), "room.Load:") {
		t.Fatalf("bad key: %v", err)
	}
	if _, err := te.call(t, m, "badArg"); err == nil || !strings.Contains(err.Error(), "room.Load: argument 2: want a room id (string)") {
		t.Fatalf("bad argument: %v", err)
	}
}

// TestRoomTileAt reads the class and properties of a tile, through the
// current room with and without the director, and through a Room.
func TestRoomTileAt(t *testing.T) {
	const src = `
var r = nil
func load() { r = room.Load("w.world.json", "a") }
func mud() { t := room.TileAt("ground", vec2(9, 1)); return t.Class, t.Prop("speed"), t.Prop("depth"), t.Prop("wet"), t.Prop("sound") }
func shade() { return room.TileAt("ground", vec2(9, 1)).Prop("shade") == rgba(16, 32, 48, 255) }
func none() { t := room.TileAt("ground", vec2(9, 1)); return t.Prop("link"), t.Prop("nope"), room.TileAt("ground", vec2(17, 1)), room.TileAt("nope", vec2(9, 1)) }
func ofRoom() { return r.TileAt("ground", vec2(9, 1)).Class }
func badPos() { room.TileAt("ground", 1) }
`
	check := func(t *testing.T, te *testEngine, m *goscript.Module, fn, want string) {
		t.Helper()
		if res, err := te.call(t, m, fn); err != nil || format(res) != want {
			t.Errorf("%s = %q, %v; want %q", fn, format(res), err, want)
		}
	}
	t.Run("engine", func(t *testing.T) {
		te := newTestEngine(t, roomTestFiles())
		m := te.load(t, src)
		check(t, te, m, "load", "")
		gametest.StepUntil(t, te.e, 60, "the room spawns", func() bool { return te.e.ActiveRoom() != nil })
		check(t, te, m, "mud", "mud 0.5 3 true splash")
		check(t, te, m, "shade", "true")
		check(t, te, m, "none", "4 nil nil nil")
		check(t, te, m, "ofRoom", "mud")
		if _, err := te.call(t, m, "badPos"); err == nil || !strings.Contains(err.Error(), "room.TileAt: argument 2: want Vec2") {
			t.Errorf("bad position: %v", err)
		}
	})
	t.Run("director", func(t *testing.T) {
		te := newTestEngine(t, roomTestFiles())
		m := te.load(t, src)
		rooms := room.Install(te.e, room.Config{OnError: func(error) {}})
		if res, err := te.call(t, m, "ofRoom"); err == nil {
			t.Errorf("a tile of a nil room: %s", format(res))
		}
		rooms.Start("w.world.json", "a", "")
		gametest.StepUntil(t, te.e, 60, "the room is entered", func() bool { return rooms.Current() != nil })
		check(t, te, m, "mud", "mud 0.5 3 true splash")
	})
	t.Run("director without a room", func(t *testing.T) {
		// The editor plays a room that it opened itself.
		te := newTestEngine(t, roomTestFiles())
		m := te.load(t, src)
		room.Install(te.e, room.Config{OnError: func(error) {}})
		check(t, te, m, "load", "")
		gametest.StepUntil(t, te.e, 60, "the room spawns", func() bool { return te.e.ActiveRoom() != nil })
		check(t, te, m, "mud", "mud 0.5 3 true splash")
	})
}

// TestRoomProps reads custom properties of the current room and of a Room.
func TestRoomProps(t *testing.T) {
	files := roomTestFiles()
	files["w.world.json"] = strings.NewReplacer(
		`"version":0,`, `"version":0,"props":{"music":"forest","chapter":2,"speed":1.5},`,
		`{"id":"a",`, `{"id":"a","props":{"music":"cave","dark":true},`,
		`{"id":"ground",`, `{"id":"ground","props":{"friction":0.8},`,
	).Replace(files["w.world.json"])
	te := newTestEngine(t, files)
	m := te.load(t, `
var r = nil
func load() { r = room.Load("w.world.json", "a") }
func current() { return room.Prop("music"), room.Prop("chapter"), room.Prop("dark"), room.Prop("nope") }
func ofWorld() { return room.WorldProp("music"), room.WorldProp("speed"), room.WorldProp("dark") }
func layer() { return room.LayerProp("ground", "friction"), room.LayerProp("ground", "nope"), room.LayerProp("nope", "friction") }
func ofRoom() { return r.Prop("music"), r.WorldProp("music"), r.LayerProp("ground", "friction") }
func unload() { room.Unload(r) }
func badName() { room.LayerProp("ground", 1) }
`)
	check := func(fn, want string) {
		t.Helper()
		if res, err := te.call(t, m, fn); err != nil || format(res) != want {
			t.Errorf("%s = %q, %v; want %q", fn, format(res), err, want)
		}
	}
	check("current", "nil nil nil nil")
	check("load", "")
	gametest.StepUntil(t, te.e, 60, "the room spawns", func() bool { return te.e.ActiveRoom() != nil })
	check("current", "cave 2 true nil")
	check("ofWorld", "forest 1.5 nil")
	check("layer", "0.8 nil nil")
	check("ofRoom", "cave forest 0.8")
	if _, err := te.call(t, m, "badName"); err == nil || !strings.Contains(err.Error(), "room.LayerProp: argument 2: want a property name (string)") {
		t.Errorf("bad name: %v", err)
	}
	check("unload", "")
	check("ofRoom", "nil nil nil")
}

// TestRoomPoppedWithScene: a room a scene's system loaded goes with the
// scene, and its handle reads as unloaded.
func TestRoomPoppedWithScene(t *testing.T) {
	te := newTestEngine(t, roomTestFiles())
	s := game.NewScene("play", game.SceneOptions{})
	te.e.Push(s)
	gametest.Step(t, te.e, 1)
	m := te.load(t, `
var r = nil
func load() { r = room.Load("w.world.json", "a") }
func loaded() { return r.Loaded() }
`)
	ctx := te.ctx()
	ctx.Scene = s
	te.rt.begin(ctx)
	_, err := m.Func("load").Call(nil, make([]goscript.Value, 1))
	te.rt.end()
	if err != nil {
		t.Fatal(err)
	}
	te.e.Pop()
	gametest.Step(t, te.e, 1)
	if res, err := te.call(t, m, "loaded"); err != nil || format(res) != "false" {
		t.Fatalf("loaded after the pop: %s, %v", format(res), err)
	}
}

// TestRoomQueries reads the rooms of the director with open borders.
func TestRoomQueries(t *testing.T) {
	files := roomTestFiles()
	world := strings.Replace(files["w.world.json"], `"version":0,`, `"version":0,"borders":"open",`, 1)
	files["w.world.json"] = strings.Replace(world, `"rooms":[`, `"rooms":[{"id":"b","position":{"x":24,"y":0},"size":{"x":16,"y":8},
		"layers":{"ground":{"width":2,"height":1,"tiles":[1,null]}},"objects":[]},`, 1)
	te := newTestEngine(t, files)
	m := te.load(t, `
func current() { return room.Current() == nil, len(room.Loaded()), room.At(vec2(9, 1)) == nil }
func loaded() { return room.Current().ID(), len(room.Loaded()), room.Current() == room.Loaded()[0] }
func at() { return room.At(vec2(9, 1)).ID(), room.At(vec2(25, 1)).ID(), room.At(vec2(99, 1)) }
func tile() { return room.TileAt("ground", vec2(25, 1)).Class }
func of(e) { return room.Of(e).ID() }
func unload() { room.Unload(room.Current()) }
func badAt() { room.At(1) }
func badOf() { room.Of("hero") }
`)
	check := func(fn, want string, args ...goscript.Value) {
		t.Helper()
		if res, err := te.call(t, m, fn, args...); err != nil || format(res) != want {
			t.Errorf("%s = %q, %v; want %q", fn, format(res), err, want)
		}
	}
	check("current", "true 0 true")
	rooms := room.Install(te.e, room.Config{OnError: func(err error) { t.Error(err) }})
	rooms.Start("w.world.json", "a", "")
	gametest.StepUntil(t, te.e, 60, "both rooms are loaded", func() bool { return len(rooms.Loaded()) == 2 && !rooms.Busy() })
	check("loaded", "a 2 true")
	check("at", "a b nil")
	check("tile", "mud")
	check("of", "a", te.entity(rooms.Current().Objects()[0].Entity))
	for fn, want := range map[string]string{
		"unload": `room.Unload: room "a" belongs to the room director`,
		"badAt":  "room.At: argument 1: want Vec2",
		"badOf":  "room.Of: argument 1: want Entity",
	} {
		if _, err := te.call(t, m, fn); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", fn, err, want)
		}
	}
}
