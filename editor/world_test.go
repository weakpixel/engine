package editor

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
)

// worldObject is a room record: a visual at room-local (x, y) with sprite
// sublayer offset sub, in the world layer layer.
func worldObject(id, layer string, x, y float32, sub int) string {
	return strings.Replace(visual(id, x, y, sub), `"components"`, fmt.Sprintf(`"layer":%q,"components"`, layer), 1)
}

// worldText is a world of two rooms, start (at -64,32) with the objects
// and loft (at 0,0) with a lamp. loftTiles are loft's floor tiles.
func worldText(start, loftTiles string, objects ...string) string {
	return `{"format":"weakpixel.world","version":0,"defaultRoom":"start","tileSize":{"x":8,"y":8},
	"layers":[{"id":"back"},{"id":"actors"}],
	"tilesets":[{"id":"t","source":"t.tsj"}],
	"rooms":[
		{"id":"start","name":"Start","position":` + start + `,"size":{"x":64,"y":32},"mapLayers":[
			{"kind":"tiles","id":"ground","layer":"back","tileset":"t","width":2,"height":1,"tiles":[0,1]}
		],"objects":[` + strings.Join(objects, ",") + `]},
		{"id":"loft","position":{"x":0,"y":0},"size":{"x":32,"y":32},"mapLayers":[
			{"kind":"tiles","id":"floor","layer":"actors","tileset":"t","width":1,"height":1,"tiles":` + loftTiles + `}
		],"objects":[` + worldObject("lamp", "back", 4, 4, 0) + `]}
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
	f := newFixtureFS(t, Config{Path: path}, worldFiles(t, worldText(startAt, "[0]")))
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
			if !m.level.Spawned() && m.level.Err() == nil {
				return false
			}
		}
		return true
	})
	for id, m := range f.s.world.maps {
		if err := m.level.Err(); err != nil {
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
		{"a/w.level.json", "a/w.level.json", "", false},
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

// TestWorldRoomView: a room fragment opens that room alone, its objects in
// world coordinates and in their bands.
func TestWorldRoomView(t *testing.T) {
	text := worldText(startAt, "[0]", worldObject("hero", "actors", 10, 0, 2), worldObject("rock", "back", 0, 8, 0))
	f := worldFixture(t, "w.world.json#start", text)
	if f.s.OpenRoom() != "start" || len(f.s.world.maps) != 1 || f.s.world.maps["start"] == nil {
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
	hero, l := f.entity("hero"), f.s.world.maps["start"].level
	layer := l.Maps()[0].Layers[0]
	ecs.GetComp[gfx.Transform](f.e.World(), hero).Rot = 1 // a runtime-only mark
	f.apply(worldText(startAt, "[2]", worldObject("hero", "actors", 10, 0, 2)))
	f.settle()
	if f.entity("hero") != hero || ecs.GetComp[gfx.Transform](f.e.World(), hero).Rot != 1 {
		t.Error("the open room's object was applied again")
	}
	if f.s.world.maps["start"].level != l || !f.e.World().IsAlive(layer) {
		t.Error("the open room's map spawned again")
	}
}

// TestWorldOverviewFollowsRooms: in the overview a moved room's map spawns
// again at its new position, a new room spawns and a removed one goes.
func TestWorldOverviewFollowsRooms(t *testing.T) {
	f := worldFixture(t, "w.world.json", worldText(startAt, "[0]"))
	loft := f.s.world.maps["loft"].level
	f.apply(worldText(`{"x":-32,"y":0}`, "[1]"))
	f.settleRooms()
	if f.s.world.maps["loft"].level != loft {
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
	if f.s.OpenRoom() != "loft" || len(f.s.world.maps) != 1 || f.s.IDs()[0] != "lamp" {
		t.Fatalf("room %q, maps %d, ids %v", f.s.OpenRoom(), len(f.s.world.maps), f.s.IDs())
	}
	if err := f.s.OpenAt("w.world.json#nope", []byte(text)); err == nil || !strings.Contains(err.Error(), `unknown room "nope"`) {
		t.Errorf("OpenAt an unknown room = %v", err)
	}
	if err := f.s.OpenAt("a.level.json", []byte(doc(visual("a", 0, 0, 0)))); err != nil {
		t.Fatal(err)
	}
	if f.s.InWorld() || len(f.e.Levels()) != 1 {
		t.Errorf("a level after a world: InWorld %v, %d levels", f.s.InWorld(), len(f.e.Levels()))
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
	return ecs.GetComp[gfx.Transform](f.e.World(), f.s.world.maps[room].level.Maps()[0].Layers[0]).Pos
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

// TestWorldDragRoom: in the overview a drag moves a room's map and reports
// only its new position; the echo spawns nothing.
func TestWorldDragRoom(t *testing.T) {
	f := worldFixture(t, "w.world.json", worldText(startAt, "[0]"))
	f.update()
	f.unzoom()
	l := f.s.world.maps["start"].level
	f.dragWorld(gfx.Vec2{X: -60, Y: 40}, gfx.Vec2{X: -50, Y: 30})
	moves := eventsOf[RoomMove](f)
	if len(moves) != 1 || moves[0] != (RoomMove{Room: "start", X: -54, Y: 22}) {
		t.Fatalf("moves %v, want start to (-54, 22)", moves)
	}
	if len(eventsOf[Edit](f)) != 0 {
		t.Error("a room drag emitted object edits")
	}
	if p := f.mapPos("start"); p != (gfx.Vec2{X: -54, Y: 22}) {
		t.Errorf("start's map at %v while the host has not answered", p)
	}
	f.apply(worldText(`{"x":-54,"y":22}`, "[0]"))
	if f.s.world.maps["start"].level != l || f.mapPos("start") != (gfx.Vec2{X: -54, Y: 22}) {
		t.Error("the echo of the room move spawned the map again or moved it")
	}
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
	over.s.SetSnap(SnapGrid)
	over.update()
	over.unzoom()
	// (-64, 32) + (20, -10) = (-44, 22) rounds to (-32, 16) on 32 by 16.
	over.dragWorld(gfx.Vec2{X: -60, Y: 40}, gfx.Vec2{X: -40, Y: 30})
	if m := eventsOf[RoomMove](over); len(m) != 1 || m[0] != (RoomMove{Room: "start", X: -32, Y: 16}) {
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
	text = strings.Replace(text, `"layer":"back","tileset"`, `"layer":"actors","tileset"`, 1) // ground in a Y-sorted band
	text = strings.Replace(text, `{"id":"actors"}`, `{"id":"actors","ySort":true}`, 1)
	f := worldFixture(t, "w.world.json#start", text)
	var got []string
	for _, w := range f.s.Warnings() {
		got = append(got, w.Error())
	}
	want := []string{
		`world: rooms[start].mapLayers[ground]: a tile layer in the Y-sorted layer "actors" draws tile by tile and is not chunked`,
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
