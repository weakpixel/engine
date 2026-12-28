package editor

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"iter"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/runtime/tilemap"
	"github.com/weakpixel/engine/support/worldedit"
	"github.com/weakpixel/engine/formats/worldfile"
)

// worldObject is a room record: a visual at room-local (x, y) with sprite
// sublayer offset sub, in the world layer layer.
func worldObject(id, layer string, x, y float32, sub int) string {
	return strings.Replace(visual(id, x, y, sub), `"components"`, fmt.Sprintf(`"layer":%q,"components"`, layer), 1)
}

// worldText is a world of two rooms, start (at -64,32) with the objects
// and loft (at 0,0) with a lamp. Layers back and actors hold objects
// (bands 0 and 100), ground (tilesets t and u) and floor tiles (200 and
// 300): start has ground cells, loft floor cells, loftTiles.
func worldText(start, loftTiles string, objects ...string) string {
	return `{"format":"weakpixel.world","version":0,"defaultRoom":"start","tileSize":{"x":8,"y":8},
	"layers":[{"id":"back","kind":"objects"},{"id":"actors","kind":"objects"},
		{"id":"ground","kind":"tiles","tilesets":["t","u"]},{"id":"floor","kind":"tiles","tilesets":["t"]}],
	"tilesets":[{"id":"t","source":"t.tsj"},{"id":"u","source":"t.tsj"}],
	"rooms":[
		{"id":"start","name":"Start","position":` + start + `,"size":{"x":64,"y":32},"layers":{
			"ground":{"width":2,"height":1,"tiles":[0,1]}
		},"objects":[` + strings.Join(objects, ",") + `]},
		{"id":"loft","position":{"x":0,"y":0},"size":{"x":32,"y":32},"layers":{
			"floor":{"width":1,"height":1,"tiles":` + loftTiles + `}
		},"objects":[` + worldObject("lamp", "back", 4, 4, 0) + `]}
	]}`
}

const startAt = `{"x":-64,"y":32}`

func worldFiles(t *testing.T, text string) fstest.MapFS {
	files := testFiles(t)
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	files["w.world.json"] = &fstest.MapFile{Data: []byte(text)}
	files["t.tsj"] = &fstest.MapFile{Data: []byte(`{"name":"t","image":"t.png","tilewidth":8,"tileheight":8,"columns":2,"tilecount":4}`)}
	files["t.png"] = &fstest.MapFile{Data: buf.Bytes()}
	return files
}

// worldFixture opens text at path (a world, with or without a room); the
// file on disk is an older world text, so what spawns must come from text.
func worldFixture(t *testing.T, path, text string) *fixture {
	t.Helper()
	return worldFixtureFiles(t, path, text, nil)
}

// worldFixtureFiles is worldFixture with more files on disk.
func worldFixtureFiles(t *testing.T, path, text string, extra map[string]string) *fixture {
	t.Helper()
	files := worldFiles(t, worldText(startAt, "[0]"))
	for name, data := range extra {
		files[name] = &fstest.MapFile{Data: []byte(data)}
	}
	f := newFixtureFS(t, Config{Path: path}, files)
	f.update()
	f.open(text)
	f.settleRooms()
	return f
}

// settleRooms ticks until every room map of the world has spawned.
func (f *fixture) settleRooms() {
	f.t.Helper()
	gametest.StepUntil(f.t, f.e, 60, "the room maps spawn", func() bool {
		for _, m := range f.s.world.maps {
			if !m.room.Spawned() && m.room.Err() == nil {
				return false
			}
		}
		return true
	})
	for id, m := range f.s.world.maps {
		if err := m.room.Err(); err != nil {
			f.t.Fatalf("room %s: %v", id, err)
		}
	}
}

func TestWorldPath(t *testing.T) {
	tests := []struct {
		path, key, room string
		ok              bool
	}{
		{"a/w.world.json", "a/w.world.json", "", true},
		{"a/w.world.json#start", "a/w.world.json", "start", true},
		{"a/w.prefab.json", "a/w.prefab.json", "", false},
		{"a/w.world", "a/w.world", "", false},
	}
	for _, tt := range tests {
		key, room, ok := WorldPath(tt.path)
		if key != tt.key || room != tt.room || ok != tt.ok {
			t.Errorf("WorldPath(%q) = %q, %q, %v", tt.path, key, room, ok)
		}
	}
}

// TestWorldOverview: the path alone spawns every room's map at its position
// and no objects, and frames the rooms.
func TestWorldOverview(t *testing.T) {
	text := worldText(`{"x":-80,"y":32}`, "[1]", worldObject("hero", "actors", 10, 0, 2))
	f := worldFixture(t, "w.world.json", text)
	if !f.s.InWorld() || f.s.OpenRoom() != "" {
		t.Fatalf("InWorld %v, OpenRoom %q", f.s.InWorld(), f.s.OpenRoom())
	}
	if len(f.s.IDs()) != 0 {
		t.Errorf("the overview spawned objects %v", f.s.IDs())
	}
	rooms := f.s.Rooms()
	if len(rooms) != 2 || rooms[0].ID != "start" || rooms[0].Name != "Start" || rooms[0].Position != (gfx.Vec2{X: -80, Y: 32}) {
		t.Fatalf("Rooms = %+v", rooms)
	}
	if len(f.s.world.maps) != 2 {
		t.Fatalf("%d room maps spawned, want 2", len(f.s.world.maps))
	}
	if p := f.mapPos("start"); p != (gfx.Vec2{X: -80, Y: 32}) {
		t.Errorf("start map at %v, want the text's position", p)
	}
	f.update()
	cam := f.e.Camera().Pos
	if want := (gfx.Vec2{X: -24, Y: 32}); cam != want {
		t.Errorf("camera at %v, want the rooms' center %v", cam, want)
	}
}

// TestWorldRoomView: a room fragment opens that room's objects, in world
// coordinates and in their bands; every room's map spawns, so the
// neighbors show (dimmed) around it.
func TestWorldRoomView(t *testing.T) {
	text := worldText(startAt, "[0]", worldObject("hero", "actors", 10, 0, 2), worldObject("rock", "back", 0, 8, 0))
	f := worldFixture(t, "w.world.json#start", text)
	if f.s.OpenRoom() != "start" || len(f.s.world.maps) != 2 || f.s.world.maps["start"] == nil {
		t.Fatalf("OpenRoom %q, maps %v", f.s.OpenRoom(), f.s.world.maps)
	}
	if p := f.pos("hero"); p != (gfx.Vec2{X: -54, Y: 32}) {
		t.Errorf("hero at %v, want the room position + (10, 0)", p)
	}
	if l := ecs.GetComp[gfx.Sprite](f.e.World(), f.entity("hero")).Layer; l != 102 {
		t.Errorf("hero layer %d, want actors + 2", l)
	}
	if l := ecs.GetComp[gfx.Sprite](f.e.World(), f.entity("rock")).Layer; l != 0 {
		t.Errorf("rock layer %d, want back + 0", l)
	}
	if _, ok := f.s.Entity("lamp"); ok {
		t.Error("another room's object spawned")
	}
}

// TestWorldApplyOpenRoom: a change of an object of the open room is applied
// by id; changing the sprite keeps it in its band.
func TestWorldApplyOpenRoom(t *testing.T) {
	f := worldFixture(t, "w.world.json#start", worldText(startAt, "[0]", worldObject("hero", "actors", 10, 0, 2)))
	hero := f.entity("hero")
	f.apply(worldText(startAt, "[0]", worldObject("hero", "actors", 20, 0, 3)))
	if f.entity("hero") != hero {
		t.Fatal("the change respawned the object")
	}
	if p := f.pos("hero"); p != (gfx.Vec2{X: -44, Y: 32}) {
		t.Errorf("hero at %v", p)
	}
	if l := ecs.GetComp[gfx.Sprite](f.e.World(), hero).Layer; l != 103 {
		t.Errorf("hero layer %d, want actors + 3", l)
	}
	// Moving the room moves its objects; the map spawns again there.
	f.apply(worldText(`{"x":0,"y":0}`, "[0]", worldObject("hero", "actors", 20, 0, 3)))
	f.settleRooms()
	if p := f.pos("hero"); p != (gfx.Vec2{X: 20, Y: 0}) {
		t.Errorf("hero at %v after the room moved", p)
	}
	if l := ecs.GetComp[gfx.Sprite](f.e.World(), hero).Layer; l != 103 {
		t.Errorf("hero layer %d after the room moved, want 103", l)
	}
	if p := f.mapPos("start"); p != (gfx.Vec2{}) {
		t.Errorf("map at %v after the room moved", p)
	}
}

// TestWorldApplyOtherRoom: a change in another room respawns nothing of the
// open room.
func TestWorldApplyOtherRoom(t *testing.T) {
	f := worldFixture(t, "w.world.json#start", worldText(startAt, "[0]", worldObject("hero", "actors", 10, 0, 2)))
	hero, l := f.entity("hero"), f.s.world.maps["start"].room
	layer := l.Map().Layers[0]
	ecs.GetComp[gfx.Transform](f.e.World(), hero).Rot = 1 // a runtime-only mark
	f.apply(worldText(startAt, "[2]", worldObject("hero", "actors", 10, 0, 2)))
	f.settle()
	if f.entity("hero") != hero || ecs.GetComp[gfx.Transform](f.e.World(), hero).Rot != 1 {
		t.Error("the open room's object was applied again")
	}
	if f.s.world.maps["start"].room != l || !f.e.World().IsAlive(layer) {
		t.Error("the open room's map spawned again")
	}
}

// TestWorldOverviewFollowsRooms: in the overview a moved room's map spawns
// again at its new position, a new room spawns and a removed one goes.
func TestWorldOverviewFollowsRooms(t *testing.T) {
	f := worldFixture(t, "w.world.json", worldText(startAt, "[0]"))
	loft := f.s.world.maps["loft"].room
	f.apply(worldText(`{"x":-32,"y":0}`, "[1]"))
	f.settleRooms()
	if f.s.world.maps["loft"].room != loft {
		t.Error("a tile change spawned the room again")
	}
	if p := f.mapPos("start"); p != (gfx.Vec2{X: -32}) {
		t.Errorf("start at %v after the move", p)
	}
	one := strings.Replace(worldText(startAt, "[0]"), `"defaultRoom":"start"`, `"defaultRoom":"loft"`, 1)
	one = one[:strings.Index(one, `{"id":"start"`)] + one[strings.Index(one, `{"id":"loft"`):]
	f.apply(one)
	if len(f.s.world.maps) != 1 || len(f.s.Rooms()) != 1 {
		t.Errorf("after removing start: %d maps, rooms %v", len(f.s.world.maps), f.s.Rooms())
	}
}

// TestWorldOpenAt: OpenAt moves between the overview and a room.
func TestWorldOpenAt(t *testing.T) {
	text := worldText(startAt, "[0]", worldObject("hero", "actors", 10, 0, 2))
	f := worldFixture(t, "w.world.json", text)
	if err := f.s.OpenAt("w.world.json#loft", []byte(text)); err != nil {
		t.Fatal(err)
	}
	f.settleRooms()
	if f.s.OpenRoom() != "loft" || len(f.s.world.maps) != 2 || f.s.IDs()[0] != "lamp" {
		t.Fatalf("room %q, maps %d, ids %v", f.s.OpenRoom(), len(f.s.world.maps), f.s.IDs())
	}
	if err := f.s.OpenAt("w.world.json#nope", []byte(text)); err == nil || !strings.Contains(err.Error(), `unknown room "nope"`) {
		t.Errorf("OpenAt an unknown room = %v", err)
	}
	if err := f.s.OpenAt("a.prefab.json", []byte(doc(visual("a", 0, 0, 0)))); err != nil {
		t.Fatal(err)
	}
	if f.s.InWorld() || len(f.e.Rooms()) != 1 {
		t.Errorf("a document after a world: InWorld %v, %d levels", f.s.InWorld(), len(f.e.Rooms()))
	}
}

func TestLevelRejectsLayer(t *testing.T) {
	f := newFixture(t, Config{})
	f.update()
	err := f.s.Open([]byte(doc(worldObject("a", "back", 0, 0, 0))))
	if err == nil || !strings.Contains(err.Error(), `"layer" is a field of the objects of world rooms`) {
		t.Errorf("Open = %v", err)
	}
}

// mapPos is where the first layer of room's map is.
func (f *fixture) mapPos(room string) gfx.Vec2 {
	f.t.Helper()
	return ecs.GetComp[gfx.Transform](f.e.World(), f.s.world.maps[room].room.Map().Layers[0]).Pos
}

// edits returns the events of type T.
func eventsOf[T Event](f *fixture) []T {
	var out []T
	for _, ev := range f.events {
		if e, ok := ev.(T); ok {
			out = append(out, e)
		}
	}
	return out
}

// dragWorld drags with the left button from world position a to b in
// steps.
func (f *fixture) dragWorld(a, b gfx.Vec2) {
	f.t.Helper()
	at := func(p gfx.Vec2) gfx.Vec2 { return f.e.Camera().WorldToScreen(p, image.Pt(screenW, screenH)) }
	pa, pb := at(a), at(b)
	f.mouse(pa.X, pa.Y, input.MouseLeft)
	f.update()
	mid := pa.Add(pb).Mul(0.5)
	f.mouse(mid.X, mid.Y, input.MouseLeft)
	f.update()
	f.mouse(pb.X, pb.Y, input.MouseLeft)
	f.update()
	f.mouse(pb.X, pb.Y)
	f.update()
}

// TestWorldDragWritesRoomLocal: dragging an object of a room at a negative
// position reports its room-local Transform, and the echo changes nothing.
func TestWorldDragWritesRoomLocal(t *testing.T) {
	f := worldFixture(t, "w.world.json#start", worldText(startAt, "[0]", worldObject("hero", "actors", 10, 4, 2)))
	f.update()
	f.unzoom()
	f.dragWorld(gfx.Vec2{X: -54, Y: 36}, gfx.Vec2{X: -44, Y: 46})
	if p := f.pos("hero"); p != (gfx.Vec2{X: -44, Y: 46}) {
		t.Fatalf("hero at %v after the drag", p)
	}
	edits := eventsOf[Edit](f)
	if len(edits) != 1 || edits[0].ID != "hero" || !strings.Contains(string(edits[0].JSON), `"Pos":{"X":20,"Y":14}`) {
		t.Fatalf("edits %v", edits)
	}
	hero := f.entity("hero")
	ecs.GetComp[gfx.Transform](f.e.World(), hero).Rot = 1 // a runtime-only mark
	// The host writes the edit's JSON into the record.
	echo := worldObject("hero", "actors", 10, 4, 2)
	echo = strings.Replace(echo, `{"Pos":{"X":10,"Y":4},"Rot":0,"Scale":{"X":1,"Y":1}}`, string(edits[0].JSON), 1)
	f.apply(worldText(startAt, "[0]", echo))
	if ecs.GetComp[gfx.Transform](f.e.World(), hero).Rot != 1 || f.pos("hero") != (gfx.Vec2{X: -44, Y: 46}) {
		t.Error("the echo of the drag applied the Transform again")
	}
}

// TestWorldDragRoom: selecting then dragging a room in the overview moves its
// map and reports only its new position; the echo spawns nothing.
func TestWorldDragRoom(t *testing.T) {
	f := worldFixture(t, "w.world.json", worldText(startAt, "[0]"))
	f.update()
	f.unzoom()
	l := f.s.world.maps["start"].room
	f.clickWorld(gfx.Vec2{X: -40, Y: 48})
	f.dragWorld(gfx.Vec2{X: -40, Y: 48}, gfx.Vec2{X: -50, Y: 38})
	// The default snap mode is pixel, but rooms follow the grid (8 by 8 here):
	// (-64, 32) + (-10, -10) = (-74, 22) rounds to (-72, 24).
	moves := eventsOf[RoomMove](f)
	if len(moves) != 1 || moves[0] != (RoomMove{Room: "start", X: -72, Y: 24}) {
		t.Fatalf("moves %v, want start to (-72, 24)", moves)
	}
	if len(eventsOf[Edit](f)) != 0 {
		t.Error("a room drag emitted object edits")
	}
	if p := f.mapPos("start"); p != (gfx.Vec2{X: -72, Y: 24}) {
		t.Errorf("start's map at %v while the host has not answered", p)
	}
	f.apply(worldText(`{"x":-72,"y":24}`, "[0]"))
	if f.s.world.maps["start"].room != l || f.mapPos("start") != (gfx.Vec2{X: -72, Y: 24}) {
		t.Error("the echo of the room move spawned the map again or moved it")
	}
}

// TestRoomSelectionEvents: the overview's selected room is reported as it
// changes, and only then: a click on a room or on empty space, and a text
// without the room.
func TestRoomSelectionEvents(t *testing.T) {
	f := worldFixture(t, "w.world.json", worldText(startAt, "[0]"))
	f.update()
	f.unzoom()
	want := func(rooms ...string) {
		t.Helper()
		var got []string
		for _, ev := range eventsOf[RoomSelection](f) {
			got = append(got, ev.Room)
		}
		if !slices.Equal(got, rooms) {
			t.Fatalf("reported %q, want %q", got, rooms)
		}
	}
	want()
	f.clickWorld(gfx.Vec2{X: -32, Y: 48})
	want("start")
	f.clickWorld(gfx.Vec2{X: -32, Y: 48}) // the same room again
	want("start")
	f.clickWorld(gfx.Vec2{X: 16, Y: 16})
	want("start", "loft")
	f.clickWorld(gfx.Vec2{X: 200, Y: 200})
	want("start", "loft", "")
	f.clickWorld(gfx.Vec2{X: 16, Y: 16})
	f.apply(strings.Replace(worldText(startAt, "[0]"), `"id":"loft"`, `"id":"attic"`, 1))
	want("start", "loft", "", "loft", "")
}

func TestRoomSelectBeforeMoveAndResize(t *testing.T) {
	t.Run("click selects and exposes handles", func(t *testing.T) {
		f := worldFixture(t, "w.world.json", worldText(startAt, "[0]"))
		f.update()
		f.unzoom()

		edge := gfx.Vec2{X: 0, Y: 48}
		screen := f.e.Camera().WorldToScreen(edge, image.Pt(screenW, screenH))
		window := f.e.LogicalToWindow(screen)
		if _, _, ok := f.s.roomHandleAt(window); ok {
			t.Fatal("an unselected room has an active resize handle")
		}

		f.clickWorld(gfx.Vec2{X: -32, Y: 48})
		if f.s.world.selectedRoom != "start" {
			t.Fatalf("selected room = %q, want start", f.s.world.selectedRoom)
		}
		if _, _, ok := f.s.roomHandleAt(window); !ok {
			t.Error("selected room has no resize handle")
		}
	})

	t.Run("move", func(t *testing.T) {
		f := worldFixture(t, "w.world.json", worldText(startAt, "[0]"))
		f.update()
		f.unzoom()

		from := gfx.Vec2{X: -32, Y: 48}
		f.dragWorld(from, from.Add(gfx.Vec2{X: 16}))
		if f.s.world.selectedRoom != "start" || len(eventsOf[RoomMove](f)) != 0 {
			t.Fatalf("first drag selected %q and moved rooms %v", f.s.world.selectedRoom, eventsOf[RoomMove](f))
		}
		if got := f.s.Rooms()[0].Position; got != (gfx.Vec2{X: -64, Y: 32}) {
			t.Fatalf("first drag moved room to %v", got)
		}

		f.dragWorld(from, from.Add(gfx.Vec2{X: 16}))
		if got := eventsOf[RoomMove](f); len(got) != 1 || got[0].X != -48 {
			t.Fatalf("selected room drag reported %v", got)
		}

		f.clickWorld(gfx.Vec2{X: 200, Y: 200})
		if f.s.world.selectedRoom != "" {
			t.Errorf("clicking empty space left room %q selected", f.s.world.selectedRoom)
		}
	})

	t.Run("resize", func(t *testing.T) {
		f := worldFixture(t, "w.world.json", worldText(startAt, "[0]"))
		f.update()
		f.unzoom()

		edge := gfx.Vec2{X: -1, Y: 48}
		f.dragWorld(edge, edge.Add(gfx.Vec2{X: 16}))
		if f.s.world.selectedRoom != "start" || len(resizes(f)) != 0 {
			t.Fatalf("first drag selected %q and resized rooms %v", f.s.world.selectedRoom, resizes(f))
		}
		if got := f.s.Rooms()[0].Size; got != (gfx.Vec2{X: 64, Y: 32}) {
			t.Fatalf("first drag resized room to %v", got)
		}

		f.dragWorld(edge, edge.Add(gfx.Vec2{X: 16}))
		if got := resizes(f); len(got) != 1 || got[0].Size.X != 80 {
			t.Fatalf("selected room resize reported %v", got)
		}
	})
}

// withEditor puts an editor block into a world text.
func withEditor(text, block string) string {
	return strings.Replace(text, `"tileSize"`, `"editor":`+block+`,"tileSize"`, 1)
}

// TestWorldGrids: the overview snaps rooms to editor.worldGrid; a room view
// snaps to the band's layer grid placed at the room (the current band,
// else the grabbed object's), else to the tile grid from the room's corner.
func TestWorldGrids(t *testing.T) {
	block := `{"worldGrid":{"cellSize":{"x":32,"y":16},"origin":{"x":0,"y":0}},"defaultLayer":"back",
		"layerGrids":{"actors":{"cellSize":{"x":10,"y":10},"origin":{"x":1,"y":0}},"nope":{"cellSize":{"x":1,"y":1}}}}`
	over := worldFixture(t, "w.world.json", withEditor(worldText(startAt, "[0]"), block))
	if g := over.s.ActiveGrid(); g != (Grid{CellSize: gfx.Vec2{X: 32, Y: 16}}) {
		t.Errorf("overview grid %v", g)
	}
	if w := over.s.world.warnings; len(w) != 1 || !strings.Contains(w[0].Error(), "world: editor.layerGrids[nope]: unknown layer") {
		t.Errorf("warnings %v", w)
	}
	over.update()
	over.unzoom()
	// Rooms snap to the grid in the default pixel mode too. (-64, 32) + (-20, -10) = (-84, 22) rounds to (-96, 16) on 32 by 16.
	over.clickWorld(gfx.Vec2{X: -40, Y: 48})
	over.dragWorld(gfx.Vec2{X: -40, Y: 48}, gfx.Vec2{X: -60, Y: 38})
	if m := eventsOf[RoomMove](over); len(m) != 1 || m[0] != (RoomMove{Room: "start", X: -96, Y: 16}) {
		t.Errorf("moves %v", m)
	}

	text := withEditor(worldText(startAt, "[0]", worldObject("hero", "actors", 10, 0, 0), worldObject("rock", "back", 0, 8, 0)), block)
	f := worldFixture(t, "w.world.json#start", text)
	f.s.SetSnap(SnapGrid)
	if g := f.s.ActiveGrid(); g != (Grid{CellSize: gfx.Vec2{X: 8, Y: 8}, Origin: gfx.Vec2{X: -64, Y: 32}}) {
		t.Errorf("room grid without a band %v, want tiles from the room's corner", g)
	}
	if err := f.s.SetBand("actors"); err != nil {
		t.Fatal(err)
	}
	if g := f.s.ActiveGrid(); g != (Grid{CellSize: gfx.Vec2{X: 10, Y: 10}, Origin: gfx.Vec2{X: -63, Y: 32}}) {
		t.Errorf("actors grid %v, want the layer grid at the room", g)
	}
	if err := f.s.SetBand("ground"); err == nil || !strings.Contains(err.Error(), `layer "ground" is a tiles layer; objects go on objects layers`) {
		t.Errorf("SetBand(ground) = %v", err)
	}
	if err := f.s.SetBand("nope"); err == nil {
		t.Error("SetBand of an unknown layer")
	}
	if err := f.s.SetBand(""); err != nil {
		t.Fatal(err)
	}
	f.update()
	f.unzoom()
	// The grabbed rock is in back: no layer grid, so tiles from the corner.
	f.dragWorld(gfx.Vec2{X: -64, Y: 40}, gfx.Vec2{X: -61, Y: 45})
	if p := f.pos("rock"); p != (gfx.Vec2{X: -64, Y: 48}) {
		t.Errorf("rock at %v, want the tile corner (-64, 48)", p)
	}
	// The grabbed hero is in actors: its layer grid.
	f.dragWorld(gfx.Vec2{X: -54, Y: 32}, gfx.Vec2{X: -50, Y: 36})
	if p := f.pos("hero"); p != (gfx.Vec2{X: -53, Y: 32}) {
		t.Errorf("hero at %v, want the actors grid corner (-53, 32)", p)
	}
}

func TestObjectBandStopsTilePainting(t *testing.T) {
	f := worldFixture(t, "w.world.json#start", worldText(startAt, "[0]"))
	if err := f.s.SetBrush(Brush{Tool: PaintTiles, Layer: "ground", Stamp: TileStamp(worldfile.Tile{ID: 2})}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SetBand("actors"); err != nil {
		t.Fatal(err)
	}
	if b := f.s.Brush(); b.Tool != PaintOff || b.Layer != "ground" {
		t.Fatalf("brush after selecting objects layer: %+v", b)
	}
	f.events = nil
	f.stroke(cell0)
	if got := eventsOf[Tiles](f); len(got) != 0 {
		t.Errorf("painting while an objects layer is selected: %+v", got)
	}
	if err := f.s.SetBrush(Brush{Tool: PaintTiles, Layer: "ground", Stamp: TileStamp(worldfile.Tile{ID: 3})}); err == nil ||
		!strings.Contains(err.Error(), `objects layer "actors" is selected`) {
		t.Errorf("SetBrush on selected objects layer = %v", err)
	}
	if err := f.s.SetBand(""); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SetBrush(Brush{Tool: PaintTiles, Layer: "ground", Stamp: TileStamp(worldfile.Tile{ID: 3})}); err != nil {
		t.Errorf("SetBrush after clearing objects layer = %v", err)
	}
}

// TestRoomSnapAlt: Alt rounds a room drag to whole pixels instead of the
// grid, to whole tiles in a world with a tile layer (here the same as the grid), and Ctrl does not change what rooms snap to.
func TestRoomSnapAlt(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  input.Key
		want RoomMove
	}{
		{"alt", input.KeyAltLeft, RoomMove{Room: "start", X: -72, Y: 24}},
		{"ctrl", input.KeyControlLeft, RoomMove{Room: "start", X: -72, Y: 24}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := worldFixture(t, "w.world.json", worldText(startAt, "[0]"))
			f.update()
			f.unzoom()
			f.clickWorld(gfx.Vec2{X: -40, Y: 48})
			f.src.Frame.Keys.Set(tc.key)
			f.dragWorld(gfx.Vec2{X: -40, Y: 48}, gfx.Vec2{X: -50, Y: 38})
			if m := eventsOf[RoomMove](f); len(m) != 1 || m[0] != tc.want {
				t.Errorf("moves %v, want %v", m, tc.want)
			}
		})
	}
}

// relChild is a visual child of parent, LayerRelative with offset.
func relChild(id, parent string, offset int) string {
	return fmt.Sprintf(`{"id":%q,"components":{"Transform":{"Pos":{"X":0,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1}},`+
		`"Sprite":{"ID":"box.png","Layer":0,"Origin":{"X":0,"Y":0},"FlipX":false,"FlipY":false,"Tint":"#00000000","Blend":0,"Hidden":false},`+
		`"Parent":{"Entity":%q,"Local":{"Pos":{"X":0,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1},"PlaceMode":0,"LayerOffset":%d,"LayerMode":0,"YSortSide":0}}}}`, id, parent, offset)
}

// TestWorldWarnings: the three warnings of a room, none of which stops it
// from applying.
func TestWorldWarnings(t *testing.T) {
	text := worldText(startAt, "[0]",
		visual("nolayer", 0, 0, 0),               // draws without a layer
		worldObject("hero", "actors", 10, 0, 98), // actors + 98
		relChild("cape", "hero", 1),              // 199: still in actors
		relChild("halo", "hero", 3),              // 201: past actors
	)
	text = strings.Replace(text, `{"id":"actors","kind":"objects"}`, `{"id":"actors","kind":"objects","ySort":true}`, 1)
	f := worldFixture(t, "w.world.json#start", text)
	var got []string
	for _, w := range f.s.Warnings() {
		got = append(got, w.Error())
	}
	want := []string{
		`world: rooms[start].objects[nolayer]: draws (Sprite) but has no layer`,
		`world: rooms[start].objects[halo]: its LayerOffset chain puts it on render layer 201, outside the band of layer "actors"`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("warnings\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if len(f.s.IDs()) != 4 {
		t.Errorf("ids %v: the warnings stopped objects", f.s.IDs())
	}
}

// TestDefaultBand: the current band, else editor.defaultLayer, and only in
// a room.
func TestDefaultBand(t *testing.T) {
	text := withEditor(worldText(startAt, "[0]"), `{"defaultLayer":"back"}`)
	f := worldFixture(t, "w.world.json", text)
	if b := f.s.DefaultBand(); b != "" {
		t.Errorf("overview band %q", b)
	}
	if err := f.s.OpenAt("w.world.json#start", []byte(text)); err != nil {
		t.Fatal(err)
	}
	if b := f.s.DefaultBand(); b != "back" {
		t.Errorf("band %q, want editor.defaultLayer", b)
	}
	if err := f.s.SetBand("actors"); err != nil {
		t.Fatal(err)
	}
	if b := f.s.DefaultBand(); b != "actors" {
		t.Errorf("band %q, want the current band", b)
	}
}

// TestRoomTool: the tool is set in the overview only, parses its names and
// starts as select again after every open.
func TestRoomTool(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want RoomTool
		err  string
	}{
		{"select", RoomToolSelect, ""},
		{"create", RoomToolCreate, ""},
		{"draw", 0, `unknown room tool "draw"`},
	} {
		got, err := ParseRoomTool(tc.in)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("ParseRoomTool(%q) error %v, want %q", tc.in, err, tc.err)
			}
			continue
		}
		if err != nil || got != tc.want || got.String() != tc.in {
			t.Errorf("ParseRoomTool(%q) = %v, %v", tc.in, got, err)
		}
	}

	f := worldFixture(t, "w.world.json", worldText(startAt, "[0]"))
	if f.s.RoomTool() != RoomToolSelect {
		t.Errorf("a new overview starts with %v", f.s.RoomTool())
	}
	if err := f.s.SetRoomTool(RoomToolCreate); err != nil || f.s.RoomTool() != RoomToolCreate {
		t.Fatalf("SetRoomTool(create) = %v, tool %v", err, f.s.RoomTool())
	}
	if err := f.s.SetRoomTool(RoomTool(9)); err == nil {
		t.Error("SetRoomTool of an unknown tool")
	}
	if err := f.s.OpenAt("w.world.json", []byte(worldText(startAt, "[0]"))); err != nil {
		t.Fatal(err)
	}
	if f.s.RoomTool() != RoomToolSelect {
		t.Errorf("the tool is %v after OpenAt, want select", f.s.RoomTool())
	}

	room := worldFixture(t, "w.world.json#start", worldText(startAt, "[0]"))
	if err := room.s.SetRoomTool(RoomToolCreate); err == nil || !strings.Contains(err.Error(), "for the overview") {
		t.Errorf("create in a room view: %v", err)
	}
	if err := room.s.SetRoomTool(RoomToolSelect); err != nil {
		t.Errorf("select in a room view: %v", err)
	}

	lvl := newFixture(t, Config{})
	if err := lvl.s.SetRoomTool(RoomToolSelect); err == nil || !strings.Contains(err.Error(), "no world is open") {
		t.Errorf("outside a world: %v", err)
	}
}

// withRoom adds an empty room to a world text.
func withRoom(text, id string, x, y, w, h float32) string {
	room := fmt.Sprintf(`{"id":%q,"position":{"x":%g,"y":%g},"size":{"x":%g,"y":%g},"objects":[]},`, id, x, y, w, h)
	return strings.Replace(text, `"rooms":[`, `"rooms":[`+room, 1)
}

// createFixture is an overview with the create tool on.
func createFixture(t *testing.T) *fixture {
	t.Helper()
	f := worldFixture(t, "w.world.json", worldText(startAt, "[0]"))
	f.update()
	f.unzoom()
	if err := f.s.SetRoomTool(RoomToolCreate); err != nil {
		t.Fatal(err)
	}
	return f
}

// TestRoomCreate: a drag with the create tool reports one RoomCreate with a
// rectangle on the 8 by 8 grid, whatever the snap mode, and the tool goes
// back to select.
func TestRoomCreate(t *testing.T) {
	f := createFixture(t)
	// (200, 200)-(250, 230) rounds to (200, 200)-(248, 232).
	f.dragWorld(gfx.Vec2{X: 200, Y: 200}, gfx.Vec2{X: 250, Y: 230})
	want := RoomCreate{Room: "room-1", Position: gfx.Vec2{X: 200, Y: 200}, Size: gfx.Vec2{X: 48, Y: 32}}
	if got := eventsOf[RoomCreate](f); len(got) != 1 || got[0] != want {
		t.Fatalf("creates %v, want %v", got, want)
	}
	if got := eventsOf[RoomToolChange](f); len(got) != 1 || got[0].Tool != RoomToolSelect {
		t.Errorf("tool changes %v", got)
	}
	if f.s.RoomTool() != RoomToolSelect {
		t.Errorf("the tool is %v after the drop", f.s.RoomTool())
	}
	if len(eventsOf[RoomMove](f)) != 0 || len(eventsOf[Edit](f)) != 0 {
		t.Error("a create drag moved a room or edited an object")
	}

	// Dragging up and to the left gives the same kind of rectangle.
	g := createFixture(t)
	g.dragWorld(gfx.Vec2{X: -98, Y: 112}, gfx.Vec2{X: -150, Y: 82})
	want = RoomCreate{Room: "room-1", Position: gfx.Vec2{X: -152, Y: 80}, Size: gfx.Vec2{X: 56, Y: 32}}
	if got := eventsOf[RoomCreate](g); len(got) != 1 || got[0] != want {
		t.Errorf("creates %v, want %v", got, want)
	}

	// A drag that begins inside a room neither creates nor moves one (the
	// tool wins over moves), and keeps the tool.
	in := createFixture(t)
	in.dragWorld(gfx.Vec2{X: -40, Y: 50}, gfx.Vec2{X: -90, Y: 20})
	if len(in.events) != 0 || in.s.RoomTool() != RoomToolCreate {
		t.Errorf("a create drag from inside a room: tool %v, events %v", in.s.RoomTool(), in.events)
	}
}

// TestRoomCreateTooSmall: a click, or a drag inside one cell, creates
// nothing and keeps the tool.
func TestRoomCreateTooSmall(t *testing.T) {
	f := createFixture(t)
	f.dragWorld(gfx.Vec2{X: 200, Y: 200}, gfx.Vec2{X: 203, Y: 203})
	f.dragWorld(gfx.Vec2{X: 300, Y: 200}, gfx.Vec2{X: 360, Y: 201})
	if got := eventsOf[RoomCreate](f); len(got) != 0 {
		t.Errorf("creates %v from drags below a cell", got)
	}
	if f.s.RoomTool() != RoomToolCreate || len(eventsOf[RoomToolChange](f)) != 0 {
		t.Errorf("the tool is %v after drags that created nothing", f.s.RoomTool())
	}
}

// TestRoomCreateEcho: the host's text with the room adds it to Rooms and
// spawns its map, ends the preview, and reports nothing more.
func TestRoomCreateEcho(t *testing.T) {
	f := createFixture(t)
	f.dragWorld(gfx.Vec2{X: 200, Y: 200}, gfx.Vec2{X: 250, Y: 230})
	if len(f.s.world.created) != 1 || len(f.s.Rooms()) != 2 {
		t.Fatalf("before the echo: %d waiting, %d rooms", len(f.s.world.created), len(f.s.Rooms()))
	}
	n := len(f.events)
	f.apply(withRoom(worldText(startAt, "[0]"), "room-1", 200, 200, 48, 32))
	if len(f.s.world.created) != 0 {
		t.Error("the preview stays after the room arrived")
	}
	rooms := f.s.Rooms()
	if len(rooms) != 3 || rooms[0].ID != "room-1" || rooms[0].Size != (gfx.Vec2{X: 48, Y: 32}) {
		t.Errorf("rooms %v", rooms)
	}
	f.update()
	if f.s.world.maps["room-1"] == nil {
		t.Error("the new room's map did not spawn")
	}
	if len(f.events) != n {
		t.Errorf("the echo reported %v", f.events[n:])
	}
	// Undo is the old text: the room and its map go away.
	f.apply(worldText(startAt, "[0]"))
	f.update()
	if f.s.world.maps["room-1"] != nil || len(f.s.Rooms()) != 2 {
		t.Errorf("after undo: %d rooms, map %v", len(f.s.Rooms()), f.s.world.maps["room-1"])
	}
}

// TestRoomCreateIDs: ids skip the ones in the text and the ones waiting for
// it.
func TestRoomCreateIDs(t *testing.T) {
	f := createFixture(t)
	f.apply(withRoom(worldText(startAt, "[0]"), "room-1", 400, 0, 16, 16))
	f.dragWorld(gfx.Vec2{X: 200, Y: 200}, gfx.Vec2{X: 250, Y: 230})
	f.s.SetRoomTool(RoomToolCreate)
	f.dragWorld(gfx.Vec2{X: 300, Y: 300}, gfx.Vec2{X: 350, Y: 330})
	got := eventsOf[RoomCreate](f)
	if len(got) != 2 || got[0].Room != "room-2" || got[1].Room != "room-3" {
		t.Errorf("creates %v, want room-2 then room-3", got)
	}
}

// resizes returns the RoomResize events so far.
func resizes(f *fixture) []RoomResize { return eventsOf[RoomResize](f) }

// sizeFixture is an overview of the test world: start at (-64, 32), size
// (64, 32), loft at (0, 0), size (32, 32), on an 8 by 8 grid.
func sizeFixture(t *testing.T) *fixture {
	t.Helper()
	f := worldFixture(t, "w.world.json", worldText(startAt, "[0]"))
	f.update()
	f.unzoom()
	f.clickWorld(gfx.Vec2{X: -32, Y: 48})
	return f
}

// TestRoomResizeRightBottom: dragging the right edge, the bottom edge or the
// corner between them changes only the size, rounded to the grid, and the
// map stays.
func TestRoomResizeRightBottom(t *testing.T) {
	for _, tc := range []struct {
		name     string
		from, to gfx.Vec2
		size     gfx.Vec2
	}{
		// The right edge is at x = 0, the bottom at y = 64.
		{"right", gfx.Vec2{X: 0, Y: 48}, gfx.Vec2{X: 21, Y: 48}, gfx.Vec2{X: 88, Y: 32}},
		{"bottom", gfx.Vec2{X: -32, Y: 64}, gfx.Vec2{X: -32, Y: 53}, gfx.Vec2{X: 64, Y: 24}},
		{"corner", gfx.Vec2{X: 0, Y: 64}, gfx.Vec2{X: 13, Y: 73}, gfx.Vec2{X: 80, Y: 40}},
		{"outside the corner", gfx.Vec2{X: 2, Y: 66}, gfx.Vec2{X: 15, Y: 75}, gfx.Vec2{X: 80, Y: 40}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := sizeFixture(t)
			l := f.s.world.maps["start"].room
			f.dragWorld(tc.from, tc.to)
			want := RoomResize{Room: "start", Position: gfx.Vec2{X: -64, Y: 32}, Size: tc.size}
			if got := resizes(f); len(got) != 1 || !reflect.DeepEqual(got[0], want) {
				t.Fatalf("resizes %+v, want %+v", got, want)
			}
			if len(eventsOf[RoomMove](f)) != 0 {
				t.Error("a resize reported a move")
			}
			if f.s.world.maps["start"].room != l || f.mapPos("start") != (gfx.Vec2{X: -64, Y: 32}) {
				t.Error("the resize moved or respawned the map")
			}
			// The echo is what the host writes: nothing spawns again.
			f.apply(strings.Replace(worldText(startAt, "[0]"), `"size":{"x":64,"y":32}`, fmt.Sprintf(`"size":{"x":%g,"y":%g}`, tc.size.X, tc.size.Y), 1))
			if f.s.world.maps["start"].room != l {
				t.Error("the echo spawned the map again")
			}
			if r := f.s.Rooms(); r[0].Size != tc.size {
				t.Errorf("rooms %v", r)
			}
		})
	}
}

// TestRoomResizeLeftTop: the left and top edges move the position and keep
// the opposite edge.
func TestRoomResizeLeftTop(t *testing.T) {
	f := sizeFixture(t)
	// The left edge at x = -64 moves by -13 to -77 -> -80; the top edge at
	// y = 32 moves by 9 to 41 -> 40.
	f.dragWorld(gfx.Vec2{X: -64, Y: 32}, gfx.Vec2{X: -77, Y: 41})
	want := RoomResize{Room: "start", Position: gfx.Vec2{X: -80, Y: 40}, Size: gfx.Vec2{X: 80, Y: 24}}
	if got := resizes(f); len(got) != 1 || got[0].Position != want.Position || got[0].Size != want.Size {
		t.Fatalf("resizes %+v, want %+v", got, want)
	}
}

// TestRoomResizeMinimum: a room keeps one cell, an edge stops at the
// opposite one, and Alt makes the minimum one tile in a world with tiles.
func TestRoomResizeMinimum(t *testing.T) {
	f := sizeFixture(t)
	f.dragWorld(gfx.Vec2{X: 0, Y: 48}, gfx.Vec2{X: -100, Y: 48})
	if got := resizes(f); len(got) != 1 || got[0].Size != (gfx.Vec2{X: 8, Y: 32}) || got[0].Position.X != -64 {
		t.Errorf("right edge dragged far left: %+v", got)
	}
	g := sizeFixture(t)
	g.dragWorld(gfx.Vec2{X: -64, Y: 48}, gfx.Vec2{X: 100, Y: 48})
	if got := resizes(g); len(got) != 1 || got[0].Position.X != -8 || got[0].Size != (gfx.Vec2{X: 8, Y: 32}) {
		t.Errorf("left edge dragged far right: %+v", got)
	}
	h := sizeFixture(t)
	h.src.Frame.Keys.Set(input.KeyAltLeft)
	h.dragWorld(gfx.Vec2{X: 0, Y: 48}, gfx.Vec2{X: -100, Y: 48})
	if got := resizes(h); len(got) != 1 || got[0].Size != (gfx.Vec2{X: 8, Y: 32}) {
		t.Errorf("with Alt: %+v", got)
	}
}

// TestRoomResizeHandlesVsMove: a press near an edge resizes, in the body it
// moves; with the create tool it does neither.
func TestRoomResizeHandlesVsMove(t *testing.T) {
	f := sizeFixture(t)
	f.dragWorld(gfx.Vec2{X: -32, Y: 48}, gfx.Vec2{X: -16, Y: 48})
	if len(resizes(f)) != 0 || len(eventsOf[RoomMove](f)) != 1 {
		t.Errorf("a drag in the body: %d resizes, %d moves", len(resizes(f)), len(eventsOf[RoomMove](f)))
	}
	// 2 pixels inside the right edge is within reach, 4 is not.
	g := sizeFixture(t)
	g.dragWorld(gfx.Vec2{X: -2, Y: 48}, gfx.Vec2{X: 14, Y: 48})
	if len(resizes(g)) != 1 {
		t.Errorf("a press 2 inside the edge: %d resizes", len(resizes(g)))
	}
	h := sizeFixture(t)
	h.dragWorld(gfx.Vec2{X: -4, Y: 48}, gfx.Vec2{X: 12, Y: 48})
	if len(resizes(h)) != 0 || len(eventsOf[RoomMove](h)) != 1 {
		t.Errorf("a press 4 inside the edge: %d resizes", len(resizes(h)))
	}
	c := createFixture(t)
	c.dragWorld(gfx.Vec2{X: 0, Y: 48}, gfx.Vec2{X: 24, Y: 48})
	if len(resizes(c)) != 0 {
		t.Error("the create tool resized a room")
	}
}

// TestRoomResizeUnchanged: a press on an edge without moving, and a drag
// that ends where it began, report nothing.
func TestRoomResizeUnchanged(t *testing.T) {
	f := sizeFixture(t)
	f.dragWorld(gfx.Vec2{X: 0, Y: 48}, gfx.Vec2{X: 0, Y: 48})
	f.dragWorld(gfx.Vec2{X: 0, Y: 48}, gfx.Vec2{X: 2, Y: 48}) // rounds back to the edge
	if len(resizes(f)) != 0 {
		t.Errorf("resizes %+v", resizes(f))
	}
}

// TestRoomResizeCursor: the cursor over a handle names the edge.
func TestRoomResizeCursor(t *testing.T) {
	f := sizeFixture(t)
	at := func(p gfx.Vec2) ebiten.CursorShapeType {
		sp := f.e.Camera().WorldToScreen(p, image.Pt(screenW, screenH))
		f.mouse(sp.X, sp.Y)
		f.update()
		return f.s.roomCursor()
	}
	for _, tc := range []struct {
		p    gfx.Vec2
		want ebiten.CursorShapeType
	}{
		{gfx.Vec2{X: 0, Y: 48}, ebiten.CursorShapeEWResize},
		{gfx.Vec2{X: -32, Y: 64}, ebiten.CursorShapeNSResize},
		{gfx.Vec2{X: 0, Y: 64}, ebiten.CursorShapeNWSEResize},
		{gfx.Vec2{X: -64, Y: 64}, ebiten.CursorShapeNESWResize},
		{gfx.Vec2{X: -32, Y: 48}, ebiten.CursorShapeDefault},
	} {
		if got := at(tc.p); got != tc.want {
			t.Errorf("cursor at %v is %v, want %v", tc.p, got, tc.want)
		}
	}
}

func TestRoomResizeHandlesFollowGizmoScale(t *testing.T) {
	f := sizeFixture(t)
	wr := f.s.windowRect(f.s.world.rooms[0].Rect())
	at := gfx.Vec2{X: wr.Max.X + 4, Y: (wr.Min.Y + wr.Max.Y) / 2}
	if _, _, ok := f.s.roomHandleAt(at); ok {
		t.Fatal("the room handle extends beyond its default reach")
	}

	f.s.SetGizmoScale(2)
	if _, _, ok := f.s.roomHandleAt(at); !ok {
		t.Error("the room handle reach did not grow with the gizmo scale")
	}
}

// shiftFixture is an overview whose start room holds a plain object at
// (10, 4) and one at (0, 8), a child of the first, and two instances of a
// prefab whose root is at (30, 12): one as it is, one with a Transform
// override at (5, 6).
func shiftFixture(t *testing.T, mutate func(string) string) *fixture {
	t.Helper()
	text := worldText(startAt, "[0]",
		worldObject("hero", "actors", 10, 4, 0),
		worldObject("rock", "back", 0, 8, 0),
		strings.Replace(relChild("kid", "hero", 1), `{"id":"kid",`, `{"id":"kid","layer":"actors",`, 1),
		`{"id":"crate","layer":"actors","runtime/prefab":"crate.prefab.json"}`,
		`{"id":"crate2","layer":"actors","runtime/prefab":"crate.prefab.json","components":{"Transform":{"Pos":{"X":5,"Y":6}}}}`)
	if mutate != nil {
		text = mutate(text)
	}
	f := worldFixtureFiles(t, "w.world.json", text, map[string]string{"crate.prefab.json": doc(visual("crate", 30, 12, 1))})
	f.update()
	f.unzoom()
	f.clickWorld(gfx.Vec2{X: -32, Y: 48})
	return f
}

// resizeLeft drags the left edge of start (at x = -64) to x and waits for
// the RoomResize, which can wait for the prefabs.
func resizeLeft(t *testing.T, f *fixture, to float32) RoomResize {
	t.Helper()
	f.dragWorld(gfx.Vec2{X: -64, Y: 48}, gfx.Vec2{X: to, Y: 48})
	gametest.StepUntil(t, f.e, 60, "the resize is reported", func() bool { return len(resizes(f)) > 0 })
	if len(resizes(f)) != 1 {
		t.Fatalf("resizes %+v", resizes(f))
	}
	return resizes(f)[0]
}

// TestRoomResizeShiftObjects: moving the left edge by -16 shifts every root
// object's Transform by +16, as the file holds it: a plain object's whole
// Transform, an instance's override. A child with a Parent is left alone.
func TestRoomResizeShiftObjects(t *testing.T) {
	f := shiftFixture(t, nil)
	ev := resizeLeft(t, f, -80)
	if ev.Position != (gfx.Vec2{X: -80, Y: 32}) || ev.Size != (gfx.Vec2{X: 80, Y: 32}) {
		t.Errorf("rect %v %v", ev.Position, ev.Size)
	}
	got := map[string]string{}
	for _, e := range ev.Edits {
		if e.Component != TransformKey {
			t.Errorf("edit of %s", e.Component)
		}
		got[e.ID] = fmt.Sprintf("%s override=%v", e.JSON, e.Override)
	}
	want := map[string]string{
		"hero":   `{"Pos":{"X":26,"Y":4}} override=false`,
		"rock":   `{"Pos":{"X":16,"Y":8}} override=false`,
		"crate":  `{"Pos":{"X":46,"Y":12}} override=true`,
		"crate2": `{"Pos":{"X":21,"Y":6}} override=true`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("edits\n got %v\nwant %v", got, want)
	}
}

// TestRoomResizeShiftTop: the top edge shifts Y only, and a resize that
// moved only the right edge shifts nothing.
func TestRoomResizeShiftTop(t *testing.T) {
	f := shiftFixture(t, nil)
	f.dragWorld(gfx.Vec2{X: -32, Y: 32}, gfx.Vec2{X: -32, Y: 24}) // the top edge up by 8
	gametest.StepUntil(t, f.e, 60, "the resize is reported", func() bool { return len(resizes(f)) > 0 })
	ev := resizes(f)[0]
	if ev.Position != (gfx.Vec2{X: -64, Y: 24}) {
		t.Fatalf("position %v", ev.Position)
	}
	for _, e := range ev.Edits {
		if e.ID == "hero" && string(e.JSON) != `{"Pos":{"X":10,"Y":12}}` {
			t.Errorf("hero edit %s", e.JSON)
		}
	}
	g := shiftFixture(t, nil)
	g.dragWorld(gfx.Vec2{X: 0, Y: 48}, gfx.Vec2{X: 16, Y: 48})
	if ev := resizes(g)[0]; len(ev.Edits) != 0 || len(ev.Layers) != 0 {
		t.Errorf("a right edge resize shifted %+v %+v", ev.Layers, ev.Edits)
	}
}

// TestRoomResizeShiftInstance: an instance's prefab loads while the edge is
// dragged, and a prefab that is missing leaves its instance unshifted with a
// warning, without stopping the others.
func TestRoomResizeShiftInstance(t *testing.T) {
	f := shiftFixture(t, func(s string) string {
		return strings.Replace(s, `{"id":"crate2","layer":"actors","runtime/prefab":"crate.prefab.json"`, `{"id":"crate2","layer":"actors","runtime/prefab":"gone.prefab.json"`, 1)
	})
	ev := resizeLeft(t, f, -80)
	ids := map[string]bool{}
	for _, e := range ev.Edits {
		ids[e.ID] = true
	}
	if !ids["hero"] || !ids["crate"] || ids["crate2"] {
		t.Errorf("edits for %v", ids)
	}
	found := false
	for _, w := range f.s.Warnings() {
		found = found || strings.Contains(w.Error(), "objects[crate2]: not shifted by the resize")
	}
	if !found {
		t.Errorf("no warning for crate2 in %v", f.s.Warnings())
	}
}

// TestRoomResizeShiftLayers: with tile layers in the world, the left edge
// moves in whole tiles that are also whole grid cells, and each tile layer
// the room has cells in moves its cellOrigin back by as many tiles.
func TestRoomResizeShiftLayers(t *testing.T) {
	block := `{"worldGrid":{"cellSize":{"x":12,"y":12},"origin":{"x":0,"y":0}}}`
	f := shiftFixture(t, func(s string) string { return withEditor(s, block) })
	// The left edge at -64 goes to -85: the grid's -84 is not a whole tile,
	// so the edge moves on the common grid of 24 (grid 12, tiles of 8) to
	// -96: four tiles.
	ev := resizeLeft(t, f, -85)
	if ev.Position.X != -96 {
		t.Errorf("position %v, want x -96", ev.Position)
	}
	want := []worldedit.LayerShift{{Layer: "ground", CellOrigin: worldfile.Point{X: 4}}}
	if !reflect.DeepEqual(ev.Layers, want) {
		t.Errorf("layers %+v\nwant   %+v", ev.Layers, want)
	}
}

// TestRoomResizeNoTileLayers: a world without tile layers moves the left
// edge on the grid alone.
func TestRoomResizeNoTileLayers(t *testing.T) {
	block := `{"worldGrid":{"cellSize":{"x":12,"y":12},"origin":{"x":0,"y":0}}}`
	f := shiftFixture(t, func(s string) string {
		s = withEditor(s, block)
		s = strings.Replace(s, `,
		{"id":"ground","kind":"tiles","tilesets":["t","u"]},{"id":"floor","kind":"tiles","tilesets":["t"]}]`, `]`, 1)
		s = strings.Replace(s, `"layers":{
			"ground":{"width":2,"height":1,"tiles":[0,1]}
		},`, ``, 1)
		return strings.Replace(s, `"layers":{
			"floor":{"width":1,"height":1,"tiles":[0]}
		},`, ``, 1)
	})
	ev := resizeLeft(t, f, -85)
	if ev.Position.X != -84 || len(ev.Layers) != 0 {
		t.Errorf("resize %+v, want x -84 and no layer shifts", ev)
	}
}

// writeResize applies the resize event to the world text with the engine's
// host-side function, as a host does.
func writeResize(t *testing.T, text string, ev RoomResize) string {
	t.Helper()
	edits := make([]worldedit.ObjectEdit, len(ev.Edits))
	for i, e := range ev.Edits {
		edits[i] = worldedit.ObjectEdit(e)
	}
	next, err := worldedit.ResizeRoom([]byte(text), ev.Room,
		worldfile.Vec{X: float64(ev.Position.X), Y: float64(ev.Position.Y)},
		worldfile.Vec{X: float64(ev.Size.X), Y: float64(ev.Size.Y)}, ev.Layers, edits)
	if err != nil {
		t.Fatal(err)
	}
	return string(next)
}

// mapLayers iterates the map layer entities with their transforms.
func mapLayers(f *fixture) iter.Seq2[*tilemap.TileLayer, *gfx.Transform] {
	return func(yield func(*tilemap.TileLayer, *gfx.Transform) bool) {
		for _, row := range ecs.NewView2[tilemap.TileLayer, gfx.Transform](f.e.World()).Each() {
			if !yield(row.Comp1, row.Comp2) {
				return
			}
		}
	}
}

// groundCorner is the world position of the top-left cell of start's
// "ground" tile layer (the 2 by 1 one): the layer entity's position (the
// room's), its offset, and its cell origin in tiles of 8.
func groundCorner(t *testing.T, f *fixture) gfx.Vec2 {
	t.Helper()
	for tl, tr := range mapLayers(f) {
		if l := f.e.Stores().Maps().Get(tl.Map).Layers[tl.Index]; l.W == 2 && l.H == 1 {
			return tr.Pos.Add(l.Offset).Add(gfx.Vec2{X: float32(l.Origin.X) * 8, Y: float32(l.Origin.Y) * 8})
		}
	}
	t.Fatal("no ground layer")
	return gfx.Vec2{}
}

// TestRoomResizeEcho: the text a host writes from the event leaves every
// object and the tiles where they were in the world, and applies to the
// overview without losing the room.
func TestRoomResizeEcho(t *testing.T) {
	objects := []string{"hero", "rock", "kid", "crate", "crate2"}
	prefabs := map[string]string{"crate.prefab.json": doc(visual("crate", 30, 12, 1))}
	var text string
	f := shiftFixture(t, func(s string) string { text = s; return s })
	was := map[string]gfx.Vec2{}
	room := worldFixtureFiles(t, "w.world.json#start", text, prefabs)
	for _, id := range objects {
		was[id] = room.pos(id)
	}
	tiles := groundCorner(t, f)

	ev := resizeLeft(t, f, -80)
	next := writeResize(t, text, ev)
	f.apply(next)
	f.settleRooms()
	if r := f.s.Rooms()[0]; r.Position != (gfx.Vec2{X: -80, Y: 32}) || r.Size != (gfx.Vec2{X: 80, Y: 32}) {
		t.Errorf("rooms %v", f.s.Rooms())
	}
	if got := groundCorner(t, f); got != tiles {
		t.Errorf("the tiles are at %v after the resize, were at %v", got, tiles)
	}

	after := worldFixtureFiles(t, "w.world.json#start", next, prefabs)
	for id, w := range was {
		if id == "kid" {
			continue // placed relative to hero
		}
		if got := after.pos(id); got != w {
			t.Errorf("%s at %v after the resize, was at %v", id, got, w)
		}
	}
	if got, want := after.pos("kid").Sub(after.pos("hero")), was["kid"].Sub(was["hero"]); got != want {
		t.Errorf("kid is %v from hero, was %v", got, want)
	}
}

// mapRenderLayer is the render layer of the map layer entity of the tile
// layer that is w by h cells (the fixture's "ground" is 2 by 1, loft's
// "floor" 1 by 1).
func mapRenderLayer(t *testing.T, f *fixture, w, h int) int16 {
	t.Helper()
	for tl := range mapLayers(f) {
		if l := f.e.Stores().Maps().Get(tl.Map).Layers[tl.Index]; l.W == w && l.H == h {
			return tl.Layer
		}
	}
	t.Fatalf("no %dx%d tile layer", w, h)
	return 0
}

// TestWorldLayerEdits: the text a host makes with worldedit applies without
// reopening: a moved layer moves its map layers to the new band, a ySort
// change reaches the render layers, a rename keeps objects in place with no
// warnings, and a delete removes the objects on the layer and drops them
// from the selection.
func TestWorldLayerEdits(t *testing.T) {
	text := worldText(startAt, "[0]", worldObject("hero", "actors", 10, 0, 2), worldObject("rock", "back", 0, 8, 0))

	t.Run("move in the overview", func(t *testing.T) {
		f := worldFixture(t, "w.world.json", text)
		if g, fl := mapRenderLayer(t, f, 2, 1), mapRenderLayer(t, f, 1, 1); g != 200 || fl != 300 {
			t.Fatalf("ground %d, floor %d", g, fl)
		}
		next, err := worldedit.MoveLayer([]byte(text), "ground", 3)
		if err != nil {
			t.Fatal(err)
		}
		f.apply(string(next))
		f.settleRooms()
		if g, fl := mapRenderLayer(t, f, 2, 1), mapRenderLayer(t, f, 1, 1); g != 300 || fl != 200 {
			t.Errorf("after the move ground %d, floor %d, want 300 and 200", g, fl)
		}
	})

	t.Run("ySort", func(t *testing.T) {
		f := worldFixture(t, "w.world.json", text)
		if f.e.Layers().Options(5).YSort {
			t.Fatal("back is Y-sorted before the edit")
		}
		next, err := worldedit.SetLayer([]byte(text), worldfile.Layer{ID: "back", Kind: worldfile.KindObjects, YSort: true})
		if err != nil {
			t.Fatal(err)
		}
		f.apply(string(next))
		f.settleRooms()
		if !f.e.Layers().Options(5).YSort {
			t.Error("back is not Y-sorted after the edit")
		}
		f.apply(text) // undo
		f.settleRooms()
		if f.e.Layers().Options(5).YSort {
			t.Error("back is still Y-sorted after the undo")
		}
	})

	t.Run("rename in a room", func(t *testing.T) {
		f := worldFixture(t, "w.world.json#start", text)
		before := f.pos("hero")
		next, err := worldedit.RenameLayer([]byte(text), "actors", "mobs")
		if err != nil {
			t.Fatal(err)
		}
		f.apply(string(next))
		f.settleRooms()
		if got := f.s.IDs(); !reflect.DeepEqual(got, []string{"hero", "rock"}) {
			t.Errorf("objects %v", got)
		}
		if got := f.pos("hero"); got != before {
			t.Errorf("hero at %v, was at %v", got, before)
		}
		if w := f.s.Warnings(); len(w) != 0 {
			t.Errorf("warnings %v", w)
		}
		if got := f.s.WorldLayers(); got.ID(1) != "mobs" {
			t.Errorf("layers %v", got.ID(1))
		}
	})

	t.Run("delete in a room", func(t *testing.T) {
		f := worldFixture(t, "w.world.json#start", text)
		f.s.Select("hero", "rock")
		next, _, err := worldedit.DeleteLayer([]byte(text), "actors")
		if err != nil {
			t.Fatal(err)
		}
		f.apply(string(next))
		f.settleRooms()
		if got := f.s.IDs(); !reflect.DeepEqual(got, []string{"rock"}) {
			t.Errorf("objects %v", got)
		}
		if got := f.s.Selected(); !reflect.DeepEqual(got, []string{"rock"}) {
			t.Errorf("selection %v", got)
		}
	})
}

// clickWorld presses and releases the left button at the world position p.
func (f *fixture) clickWorld(p gfx.Vec2) {
	f.t.Helper()
	at := f.e.Camera().WorldToScreen(p, image.Pt(screenW, screenH))
	f.mouse(at.X, at.Y, input.MouseLeft)
	f.update()
	f.mouse(at.X, at.Y)
	f.update()
}

// TestRoomOpen: two clicks on a room of the overview within DoubleClick
// report one RoomOpen; a slow second click, a drag between, a click on
// another room and the New Room tool do not.
func TestRoomOpen(t *testing.T) {
	in := gfx.Vec2{X: -40, Y: 48} // inside start
	cases := []struct {
		name  string
		steps func(f *fixture, clock *time.Time)
		want  int
	}{
		{"double click", func(f *fixture, clock *time.Time) {
			f.clickWorld(in)
			*clock = clock.Add(DoubleClick)
			f.clickWorld(in)
		}, 1},
		{"triple click opens once", func(f *fixture, clock *time.Time) {
			f.clickWorld(in)
			f.clickWorld(in)
			f.clickWorld(in)
		}, 1},
		{"slow", func(f *fixture, clock *time.Time) {
			f.clickWorld(in)
			*clock = clock.Add(DoubleClick + time.Millisecond)
			f.clickWorld(in)
		}, 0},
		{"drag between", func(f *fixture, clock *time.Time) {
			f.clickWorld(in)
			f.dragWorld(in, in.Add(gfx.Vec2{X: 16}))
			f.clickWorld(in.Add(gfx.Vec2{X: 16}))
		}, 0},
		{"new room tool", func(f *fixture, clock *time.Time) {
			if err := f.s.SetRoomTool(RoomToolCreate); err != nil {
				f.t.Fatal(err)
			}
			f.clickWorld(in)
			f.clickWorld(in)
		}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := worldFixture(t, "w.world.json", worldText(startAt, "[0]"))
			f.update()
			f.unzoom()
			clock := time.Unix(100, 0)
			f.s.now = func() time.Time { return clock }
			tc.steps(f, &clock)
			got := eventsOf[RoomOpen](f)
			if len(got) != tc.want {
				t.Fatalf("RoomOpen events %v, want %d", got, tc.want)
			}
			if tc.want == 1 && got[0] != (RoomOpen{Room: "start"}) {
				t.Errorf("RoomOpen = %+v", got[0])
			}
		})
	}

}

// TestRoomViewDoubleClick: in a room view, a double click on empty space
// outside the open room opens the room under it, or the overview (Room "")
// on no room; inside the open room, slow clicks and clicks on two places
// it does nothing.
func TestRoomViewDoubleClick(t *testing.T) {
	var (
		inStart = gfx.Vec2{X: -40, Y: 48} // inside the open room, start
		inLoft  = gfx.Vec2{X: 16, Y: 16}  // inside loft, no object
		noRoom  = gfx.Vec2{X: -32, Y: 8}  // outside every room
	)
	cases := []struct {
		name  string
		steps func(f *fixture, clock *time.Time)
		want  []RoomOpen
	}{
		{"other room", func(f *fixture, clock *time.Time) {
			f.clickWorld(inLoft)
			*clock = clock.Add(DoubleClick)
			f.clickWorld(inLoft)
		}, []RoomOpen{{Room: "loft"}}},
		{"no room opens the overview", func(f *fixture, clock *time.Time) {
			f.clickWorld(noRoom)
			f.clickWorld(noRoom)
		}, []RoomOpen{{Room: ""}}},
		{"open room", func(f *fixture, clock *time.Time) {
			f.clickWorld(inStart)
			f.clickWorld(inStart)
		}, nil},
		{"slow", func(f *fixture, clock *time.Time) {
			f.clickWorld(inLoft)
			*clock = clock.Add(DoubleClick + time.Millisecond)
			f.clickWorld(inLoft)
		}, nil},
		{"two places", func(f *fixture, clock *time.Time) {
			f.clickWorld(noRoom)
			f.clickWorld(inLoft)
		}, nil},
		{"box between", func(f *fixture, clock *time.Time) {
			f.clickWorld(noRoom)
			f.dragWorld(noRoom, noRoom.Add(gfx.Vec2{X: -16, Y: -16}))
			f.clickWorld(noRoom)
		}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := worldFixture(t, "w.world.json#start", worldText(startAt, "[0]"))
			f.update()
			f.unzoom()
			clock := time.Unix(100, 0)
			f.s.now = func() time.Time { return clock }
			tc.steps(f, &clock)
			if got := eventsOf[RoomOpen](f); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("RoomOpen events %+v, want %+v", got, tc.want)
			}
		})
	}

	// The overview has no overview to go back to.
	f := worldFixture(t, "w.world.json", worldText(startAt, "[0]"))
	f.update()
	f.unzoom()
	f.clickWorld(gfx.Vec2{X: -32, Y: 8})
	f.clickWorld(gfx.Vec2{X: -32, Y: 8})
	if got := eventsOf[RoomOpen](f); len(got) != 0 {
		t.Errorf("the overview reported %v", got)
	}
}

// TestWorldLayerChunked: the editor draws a tile layer as the game does, in
// chunks unless the world's layer turns them off.
func TestWorldLayerChunked(t *testing.T) {
	for fields, want := range map[string]bool{"": true, `,"chunked":false`: false} {
		text := strings.Replace(worldText(startAt, "[0]"), `"tilesets":["t","u"]`, `"tilesets":["t","u"]`+fields, 1)
		f := worldFixture(t, "w.world.json#start", text)
		n := 0
		for _, tl := range ecs.NewView1[tilemap.TileLayer](f.e.World()).Each() {
			if tl.Layer == 200 {
				n++
				if tl.Chunked != want {
					t.Errorf("fields %q: chunked %v, want %v", fields, tl.Chunked, want)
				}
			}
		}
		if n == 0 {
			t.Errorf("fields %q: no ground layer", fields)
		}
	}
}
