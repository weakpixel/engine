package room

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/camera"
)

// worldExitDoc is an exit at (x, y), 10 by 10, to room target of world
// ("" is the current world).
func worldExitDoc(x, y float32, target, world, spawn string) string {
	return fmt.Sprintf(`{"components":{%s,"RoomExit":{"Target":%q,"World":%q,"Spawn":%q,"Size":{"X":10,"Y":10},"Trigger":0,"Action":"","Transition":""}}}`,
		transform(x, y), target, world, spawn)
}

func worldDoc(layers, defaultRoom string, rooms ...string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(`{"format":"weakpixel.world","version":0,"defaultRoom":"` + defaultRoom +
		`","tileSize":{"x":8,"y":8},"layers":` + layers + `,"tilesets":[],"rooms":[` + strings.Join(rooms, ",") + `]}`)}
}

func worldRoom(id string, x, y, w, h int, objects ...string) string {
	return fmt.Sprintf(`{"id":%q,"position":{"x":%d,"y":%d},"size":{"x":%d,"y":%d},"objects":[%s]}`,
		id, x, y, w, h, strings.Join(objects, ","))
}

const (
	forestKey = "forest/forest.world.json"
	cavesKey  = "caves/caves.world.json"
)

// worldFiles are two native worlds:
//
//   - forest (layers back, actors with Y-sort): room start at the origin
//     with spawn "start" (0, 0), an exit at (100, 0) to loft and one at
//     (200, 0) to the caves' default room; room loft at (1000, 0) with
//     spawn "from-start" at (5, 5) in the room;
//   - caves (layers actors with Y-sort, back: the other order): default
//     room hall at (-500, 0) with spawn "entry" at (2, 2) in the room.
func worldFiles() fstest.MapFS {
	return fstest.MapFS{
		forestKey: worldDoc(`[{"id":"back","kind":"objects"},{"id":"actors","kind":"objects","ySort":true}]`, "start",
			worldRoom("start", 0, 0, 64, 64,
				spawnDoc(0, 0, "start"),
				worldExitDoc(100, 0, "loft", "", "from-start"),
				worldExitDoc(200, 0, "", cavesKey, "entry")),
			worldRoom("loft", 1000, 0, 32, 32, spawnDoc(5, 5, "from-start"))),
		cavesKey: worldDoc(`[{"id":"actors","kind":"objects","ySort":true},{"id":"back","kind":"objects"}]`, "hall",
			worldRoom("hall", -500, 0, 32, 32, spawnDoc(2, 2, "entry"))),
	}
}

func startForest(t *testing.T) *env {
	t.Helper()
	en := newEnvFiles(t, Config{}, worldFiles())
	ecs.SetComp(en.e.World(), en.hero, gfx.Sprite{Layer: 101}) // actors + 1 in forest
	if !en.rooms.Start(forestKey, "", "start") {
		t.Fatal("Start returned false")
	}
	en.idle(t)
	if err := errors.Join(en.errs...); err != nil {
		t.Fatal(err)
	}
	return en
}

func TestStartDefaultRoom(t *testing.T) {
	en := startForest(t)
	if en.rooms.Room() != "start" || en.rooms.World() != forestKey {
		t.Fatalf("room %q world %q", en.rooms.Room(), en.rooms.World())
	}
	if ev := en.entered[0]; ev.To != "start" || ev.World != forestKey {
		t.Fatalf("entered %+v", ev)
	}
	if b := en.e.CameraRig().Bounds; b != (gfx.Rect{Max: gfx.Vec2{X: 64, Y: 64}}) {
		t.Fatalf("camera bounds %v, want the room", b)
	}
	if !en.e.Layers().Options(150).YSort || en.e.Layers().Options(50).YSort {
		t.Fatal("forest's layers not installed")
	}
}

// TestWorldExitInsideWorld: an exit's Target is a room id of the current
// world.
func TestWorldExitInsideWorld(t *testing.T) {
	en := startForest(t)
	en.walk(gfx.Vec2{X: 105, Y: 5})
	en.update(t, 1)
	en.idle(t)
	if en.rooms.Room() != "loft" || en.rooms.World() != forestKey {
		t.Fatalf("room %q world %q", en.rooms.Room(), en.rooms.World())
	}
	if p := en.pos(); p != (gfx.Vec2{X: 1005, Y: 5}) {
		t.Fatalf("hero at %v, want from-start moved by the room position", p)
	}
	if b := en.e.CameraRig().Bounds; b != (gfx.Rect{Min: gfx.Vec2{X: 1000}, Max: gfx.Vec2{X: 1032, Y: 32}}) {
		t.Fatalf("camera bounds %v", b)
	}
	if l := ecs.GetComp[gfx.Sprite](en.e.World(), en.hero).Layer; l != 101 {
		t.Fatalf("hero layer %d changed inside one world", l)
	}
	if ev := en.entered[len(en.entered)-1]; ev.From != "start" || ev.To != "loft" {
		t.Fatalf("entered %+v", ev)
	}
	// A teleport inside the world room.
	if !en.rooms.GoTo("", "from-start") {
		t.Fatal("GoTo refused")
	}
	en.idle(t)
	if en.rooms.Room() != "loft" || len(en.errs) != 0 {
		t.Fatalf("room %q, errors %v", en.rooms.Room(), en.errs)
	}
}

// TestWorldExitToAnotherWorld: RoomExit.World loads the other world's
// default room, swaps the installed layers and moves the traveler's layer
// to the same band of the new world.
func TestWorldExitToAnotherWorld(t *testing.T) {
	en := startForest(t)
	en.walk(gfx.Vec2{X: 205, Y: 5})
	en.update(t, 1)
	en.idle(t)
	if err := errors.Join(en.errs...); err != nil {
		t.Fatal(err)
	}
	if en.rooms.Room() != "hall" || en.rooms.World() != cavesKey {
		t.Fatalf("room %q world %q", en.rooms.Room(), en.rooms.World())
	}
	if !en.e.World().IsAlive(en.hero) || en.pos() != (gfx.Vec2{X: -498, Y: 2}) {
		t.Fatalf("hero at %v", en.pos())
	}
	if l := ecs.GetComp[gfx.Sprite](en.e.World(), en.hero).Layer; l != 1 {
		t.Fatalf("hero layer %d, want caves' actors + 1", l)
	}
	if !en.e.Layers().Options(50).YSort || en.e.Layers().Options(150).YSort {
		t.Fatal("the caves' layers did not replace the forest's")
	}
	if id := en.e.WorldLayers().ID(0); id != "actors" {
		t.Fatalf("installed table starts with %q", id)
	}
	if ev := en.entered[len(en.entered)-1]; ev.From != "start" || ev.To != "hall" || ev.World != cavesKey {
		t.Fatalf("entered %+v", ev)
	}

	// Back into the forest by code, to a named room.
	if !en.rooms.GoTo("loft", "from-start", InWorld(forestKey)) {
		t.Fatal("GoTo refused")
	}
	en.idle(t)
	if en.rooms.Room() != "loft" || en.rooms.World() != forestKey || ecs.GetComp[gfx.Sprite](en.e.World(), en.hero).Layer != 101 {
		t.Fatalf("room %q world %q layer %d", en.rooms.Room(), en.rooms.World(), ecs.GetComp[gfx.Sprite](en.e.World(), en.hero).Layer)
	}
}

// TestOldWorldStaysUntilSwap: until the swap of a transition to another world
// only the old room is there, with its own world's effects, also when the new
// room lies at the same place and one of its pictures loads late. A shader
// transition keeps that picture, and a cut shows it.
func TestOldWorldStaysUntilSwap(t *testing.T) {
	layers := func(ambient string) string {
		return `[{"id":"actors","kind":"objects"},{"id":"lights","kind":"objects","effect":{"blend":"multiply","clear":"` + ambient + `"}}]`
	}
	lamp := `{"layer":"actors","components":{` + transform(3, 3) + `,"Sprite":{"ID":"home/lamp.png"}}}`
	files := fstest.MapFS{
		forestKey:       worldDoc(layers("#ffffff"), "start", worldRoom("start", 0, 0, 64, 64, spawnDoc(0, 0, "start"))),
		cavesKey:        worldDoc(layers("#000000"), "hall", worldRoom("hall", 0, 0, 64, 64, spawnDoc(2, 2, "entry"), lamp)),
		"home/lamp.png": tileset(t),
	}
	for _, transition := range []string{"fade", "cut"} {
		t.Run(transition, func(t *testing.T) {
			en := newEnvFiles(t, Config{}, files)
			en.rooms.Start(forestKey, "", "start")
			en.idle(t)
			ambient := func() uint8 {
				g, ok := en.e.WorldLayerGroup("lights")
				if !ok {
					t.Fatal("no light layer")
				}
				return en.e.Groups().Options(g).Clear.R
			}
			en.rooms.GoTo("hall", "entry", InWorld(cavesKey), With(transition), Seconds(0.05, 0.05))
			en.tickUntil(t, "the swap", func() bool {
				if en.rooms.World() == cavesKey {
					return true
				}
				spawned := 0
				for _, l := range en.e.Rooms() {
					if l.Spawned() {
						spawned++
					}
				}
				if spawned != 1 || ambient() != 255 {
					t.Fatalf("%d spawned rooms, ambient %d before the swap", spawned, ambient())
				}
				return false
			})
			if ambient() != 0 {
				t.Error("the new world's effect is not there at the swap")
			}
			en.idle(t)
			if err := errors.Join(en.errs...); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestWorldGoToErrors(t *testing.T) {
	tests := []struct {
		name, room string
		opts       []Option
		want       string
	}{
		{"unknown room", "attic", nil, `room: GoTo "forest/forest.world.json#attic"`},
		{"unknown world", "", []Option{InWorld("nope/nope.world.json")}, `room: GoTo "nope/nope.world.json#"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			en := startForest(t)
			en.walk(gfx.Vec2{X: 1, Y: 2})
			en.update(t, 1)
			if !en.rooms.GoTo(tt.room, "start", tt.opts...) {
				t.Fatal("GoTo returned false")
			}
			en.idle(t)
			if err := errors.Join(en.errs...); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("errors %v, want %q", err, tt.want)
			}
			if en.rooms.Room() != "start" || en.rooms.World() != forestKey || en.pos() != (gfx.Vec2{X: 1, Y: 2}) {
				t.Fatalf("room %q world %q hero %v", en.rooms.Room(), en.rooms.World(), en.pos())
			}
			if !en.e.Layers().Options(150).YSort {
				t.Fatal("a failed GoTo uninstalled the current world")
			}
		})
	}
}

const arenaKey = "arena/arena.world.json"

// arenaFiles is a native world whose own camera block is smooth, with a
// room hall that sets a static camera and a room yard that sets none.
func arenaFiles() fstest.MapFS {
	return fstest.MapFS{arenaKey: {Data: []byte(`{"format":"weakpixel.world","version":0,"defaultRoom":"hall",
	"tileSize":{"x":8,"y":8},"runtime/camera":{"mode":"smooth","zoom":{"mode":"fit"}},
	"layers":[{"id":"back","kind":"objects"}],"tilesets":[],"rooms":[
	{"id":"hall","runtime/camera":{"mode":"static","zoom":{"mode":"fixed","value":2}},"position":{"x":0,"y":0},"size":{"x":128,"y":64},
	 "objects":[` + spawnDoc(0, 0, "start") + `,` + worldExitDoc(100, 0, "yard", "", "from-hall") + `]},
	{"id":"yard","position":{"x":1000,"y":0},"size":{"x":32,"y":32},"objects":[` + spawnDoc(5, 5, "from-hall") + `]}]}`)}}
}

func startArena(t *testing.T, cfg Config) *env {
	t.Helper()
	en := newEnvFiles(t, cfg, arenaFiles())
	if !en.rooms.Start(arenaKey, "", "start") {
		t.Fatal("Start returned false")
	}
	en.idle(t)
	if err := errors.Join(en.errs...); err != nil {
		t.Fatal(err)
	}
	return en
}

// TestWorldRoomCamera: each room's camera settings are on the rig when the
// director has entered it, merged over the world's block.
func TestWorldRoomCamera(t *testing.T) {
	en := startArena(t, Config{})
	rig := en.e.CameraRig()
	if rig.Mode != "static" || rig.Zoom.Mode != "fixed" || rig.Zoom.Value != 2 {
		t.Fatalf("hall: settings %+v", rig.Settings())
	}
	if want := (gfx.Rect{Max: gfx.Vec2{X: 128, Y: 64}}); rig.Bounds != want {
		t.Fatalf("hall: bounds %v, want %v", rig.Bounds, want)
	}
	en.walk(gfx.Vec2{X: 105, Y: 5})
	en.update(t, 1)
	en.idle(t)
	if en.rooms.Room() != "yard" {
		t.Fatalf("room %q, errors %v", en.rooms.Room(), en.errs)
	}
	if rig.Mode != "smooth" || rig.Zoom.Mode != "fit" {
		t.Fatalf("yard: settings %+v, want the world's block", rig.Settings())
	}
	if want := (gfx.Rect{Min: gfx.Vec2{X: 1000}, Max: gfx.Vec2{X: 1032, Y: 32}}); rig.Bounds != want {
		t.Fatalf("yard: bounds %v, want %v", rig.Bounds, want)
	}
}

// TestWorldRoomCameraOnEnterWins: what OnEnter sets stays: the director's
// placing of the travelers changes neither the zoom nor bounds OnEnter set.
func TestWorldRoomCameraOnEnterWins(t *testing.T) {
	mine := gfx.Rect{Max: gfx.Vec2{X: 10, Y: 10}}
	var en *env
	cfg := Config{OnEnter: func(Entered) {
		rig := en.e.CameraRig()
		rig.Bounds = mine
		rig.Zoom = camera.Zoom{Mode: camera.ZoomFixed, Value: 5}
	}}
	en = newEnvFiles(t, cfg, arenaFiles())
	if !en.rooms.Start(arenaKey, "", "start") {
		t.Fatal("Start returned false")
	}
	en.idle(t)
	rig := en.e.CameraRig()
	if rig.Bounds != mine || rig.Zoom.Value != 5 {
		t.Errorf("bounds %v zoom %+v, want OnEnter's", rig.Bounds, rig.Zoom)
	}
	if rig.Mode != "static" {
		t.Errorf("mode %q: OnEnter did not set it, the room's stays", rig.Mode)
	}
}

// TestStartWithoutSpawn: a room entered without a spawn name, such as a menu,
// leaves the travelers where they are and reports nothing.
func TestStartWithoutSpawn(t *testing.T) {
	en := newEnvFiles(t, Config{}, worldFiles())
	en.walk(gfx.Vec2{X: 3, Y: 4})
	en.update(t, 1)
	en.rooms.Start(forestKey, "loft", "")
	en.idle(t)
	if en.rooms.Room() != "loft" || en.pos() != (gfx.Vec2{X: 3, Y: 4}) || len(en.errs) != 0 {
		t.Fatalf("room %q, hero %v, errors %v", en.rooms.Room(), en.pos(), en.errs)
	}
}
