package bridge

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"maps"
	"math"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/support/worldedit"
)

// worldRecord is a room record: visual id at room-local (x, y) in layer.
func worldRecord(id, layer string, x, y float32) string {
	return strings.Replace(visual(id, x, y), `"components"`, fmt.Sprintf(`"layer":%q,"components"`, layer), 1)
}

// bridgeWorld is a world with rooms start (at start, holding objects) and
// loft (at 0,0).
func bridgeWorld(start string, objects ...string) string {
	return `{"format":"weakpixel.world","version":0,"name":"forest","defaultRoom":"start","tileSize":{"x":8,"y":8},
	"layers":[{"id":"ground","kind":"tiles","tilesets":["t"]},{"id":"back","kind":"objects","name":"Back"},{"id":"actors","kind":"objects","ySort":true},{"id":"fx","kind":"objects","effect":{"clear":"#00000000"}}],
	"tilesets":[{"id":"t","source":"t.tsj"}],
	"rooms":[
		{"id":"start","name":"Start","position":` + start + `,"size":{"x":64,"y":32},"layers":{
			"ground":{"width":2,"height":1,"tiles":[0,1]}
		},"objects":[` + strings.Join(objects, ",") + `]},
		{"id":"loft","position":{"x":0,"y":0},"size":{"x":32,"y":32},"objects":[]}
	]}`
}

func worldFixture(t *testing.T, path string) *fixture {
	t.Helper()
	return worldFixtureWith(t, path, nil)
}

// worldFixtureWith is worldFixture with more files on disk.
func worldFixtureWith(t *testing.T, path string, extra fstest.MapFS) *fixture {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{
		"w.world.json": {Data: []byte(bridgeWorld(`{"x":0,"y":0}`))},
		"t.tsj":        {Data: []byte(`{"name":"t","image":"t.png","tilewidth":8,"tileheight":8,"columns":2,"tilecount":4}`)},
		"t.png":        {Data: buf.Bytes()},
	}
	maps.Copy(files, extra)
	return newFixtureConfig(t, editor.Config{Path: path}, files)
}

func textMsg(typ, path, text string) string {
	m := map[string]string{"type": typ, "text": text}
	if path != "" {
		m["path"] = path
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// TestWorldOpenSendsRoomsAndLayers: opening a world, its overview or a room,
// answers "applied", then "rooms" and "layers".
func TestWorldOpenSendsRoomsAndLayers(t *testing.T) {
	f := worldFixture(t, "w.world.json")
	f.recv(textMsg("document", "", bridgeWorld(`{"x":-64,"y":32}`)))
	if a := f.host.take("applied"); len(a) != 1 || a[0]["error"] != "" {
		t.Fatalf("applied %v", a)
	}
	// The first document opens the world: the lists go out with the open
	// and again with "applied".
	rooms := f.host.take("rooms")
	if len(rooms) != 2 || rooms[1]["room"] != "" {
		t.Fatalf("rooms %v", rooms)
	}
	list := rooms[1]["rooms"].([]any)
	first := list[0].(map[string]any)
	if len(list) != 2 || first["id"] != "start" || first["name"] != "Start" ||
		first["position"].(map[string]any)["x"] != float64(-64) || first["size"].(map[string]any)["y"] != float64(32) {
		t.Fatalf("rooms %v", list)
	}
	layers := f.host.take("layers")
	if len(layers) != 2 {
		t.Fatalf("layers %v", layers)
	}
	ls := layers[1]["layers"].([]any)
	if len(ls) != 4 || ls[0].(map[string]any)["kind"] != "tiles" || ls[1].(map[string]any)["name"] != "Back" ||
		ls[2].(map[string]any)["ySort"] != true || ls[3].(map[string]any)["effect"] != true {
		t.Fatalf("layers %v", ls)
	}

	f.recv(textMsg("open", "w.world.json#start", bridgeWorld(`{"x":-64,"y":32}`, worldRecord("hero", "actors", 10, 0))))
	if a := f.host.take("applied"); len(a) != 1 || a[0]["error"] != "" {
		t.Fatalf("applied %v", a)
	}
	if r := f.host.take("rooms"); len(r) != 1 || r[0]["room"] != "start" {
		t.Fatalf("rooms %v", r)
	}
	if o := f.host.take("objects"); len(o) == 0 || len(o[len(o)-1]["objects"].([]any)) != 1 {
		t.Fatalf("objects %v", o)
	}
	f.recv(textMsg("open", "w.world.json#nope", bridgeWorld(`{"x":-64,"y":32}`)))
	if a := f.host.take("applied"); len(a) != 1 || !strings.Contains(a[0]["error"].(string), `unknown room "nope"`) {
		t.Fatalf("applied %v", a)
	}
}

// TestWorldEditCarriesRoom: an edit in a room view names the room, with
// the room-local Transform.
func TestWorldEditCarriesRoom(t *testing.T) {
	f := worldFixture(t, "w.world.json#start")
	f.recv(textMsg("document", "", bridgeWorld(`{"x":-64,"y":32}`, worldRecord("hero", "actors", 10, 0))))
	f.host.sent = nil
	// The drag itself is covered in package editor; here the session's
	// Edit event goes out as a message.
	f.b.event(editor.Edit{ID: "hero", Component: editor.TransformKey, JSON: json.RawMessage(`{"Pos":{"X":12,"Y":0}}`)})
	edits := f.host.take("edit")
	if len(edits) != 1 || edits[0]["room"] != "start" || edits[0]["id"] != "hero" {
		t.Fatalf("edits %v", edits)
	}
}

// TestWorldFieldCarriesRoom: the answer to "assetField" in a room view
// names the room, so the host writes the field in that room's record.
func TestWorldFieldCarriesRoom(t *testing.T) {
	f := worldFixture(t, "w.world.json#start")
	f.recv(textMsg("document", "", bridgeWorld(`{"x":0,"y":0}`, worldRecord("hero", "actors", 10, 0))))
	f.recv(`{"type":"assetField","id":"hero","field":["Sprite","ID"],"path":"t.png"}`)
	got := f.host.take("field")
	if len(got) != 1 || got[0]["room"] != "start" || got[0]["id"] != "hero" || got[0]["value"] != "t.png" {
		t.Fatalf("field %v", got)
	}
}

// TestWorldRoomMove: a room drag in the overview sends "roomMove"; the
// host's document with the new position is the echo, and the host's undo
// (the old text) moves the room back.
func TestWorldRoomMove(t *testing.T) {
	f := worldFixture(t, "w.world.json")
	old := bridgeWorld(`{"x":-64,"y":32}`)
	f.recv(textMsg("document", "", old))
	gametest.StepUntil(t, f.e, 60, "the rooms spawn", func() bool {
		for _, l := range f.e.Rooms() {
			if w := l.World(); w != "" && !l.Spawned() {
				return false
			}
		}
		return true
	})
	f.b.event(editor.RoomMove{Room: "start", X: -32, Y: 16})
	mv := f.host.take("roomMove")
	if len(mv) != 1 || mv[0]["room"] != "start" || mv[0]["x"] != float64(-32) || mv[0]["y"] != float64(16) {
		t.Fatalf("roomMove %v", mv)
	}
	f.recv(textMsg("document", "", bridgeWorld(`{"x":-32,"y":16}`)))
	if r := f.b.Rooms(); r[0].Position != (gfx.Vec2{X: -32, Y: 16}) {
		t.Fatalf("after the echo start is at %v", r[0].Position)
	}
	f.recv(textMsg("document", "", old)) // undo
	if a := f.host.take("applied"); len(a) != 3 || a[2]["error"] != "" {
		t.Fatalf("applied %v", a)
	}
	if r := f.b.Rooms(); r[0].Position != (gfx.Vec2{X: -64, Y: 32}) {
		t.Fatalf("after undo start is at %v", r[0].Position)
	}
	if r := f.host.take("rooms"); len(r) != 4 {
		t.Fatalf("%d rooms messages, want two for the open and one per document", len(r))
	}
}

// TestWorldRoomOpen: a double click on a room of the overview sends
// "roomOpen" with the room; the host opens the room view with "open". No
// room (the overview, from a room view) sends "room": "".
func TestWorldRoomOpen(t *testing.T) {
	f := worldFixture(t, "w.world.json")
	f.recv(textMsg("document", "", bridgeWorld(`{"x":-64,"y":32}`)))
	f.b.event(editor.RoomOpen{Room: "start"})
	got := f.host.take("roomOpen")
	if len(got) != 1 || got[0]["room"] != "start" || len(got[0]) != 2 {
		t.Fatalf("roomOpen %v, want {type, room}", got)
	}
	f.b.event(editor.RoomOpen{})
	got = f.host.take("roomOpen")
	if len(got) != 1 {
		t.Fatalf("roomOpen %v, want one", got)
	}
	if room, ok := got[0]["room"]; !ok || room != "" {
		t.Fatalf("roomOpen %v, want room \"\"", got)
	}
}

// TestWorldRoomSelection: the overview's selected room goes to the host as
// "roomSelection": "room" is "" for none and for several, which "rooms" lists.
func TestWorldRoomSelection(t *testing.T) {
	f := worldFixture(t, "w.world.json")
	f.recv(textMsg("document", "", bridgeWorld(`{"x":-64,"y":32}`)))
	for _, tc := range []struct {
		ev    editor.RoomSelection
		room  string
		rooms []any
	}{
		{editor.RoomSelection{Room: "start", Rooms: []string{"start"}}, "start", []any{"start"}},
		{editor.RoomSelection{Rooms: []string{"start", "loft"}}, "", []any{"start", "loft"}},
		{editor.RoomSelection{}, "", []any{}},
	} {
		f.b.event(tc.ev)
		got := f.host.take("roomSelection")
		if len(got) != 1 || got[0]["room"] != tc.room || !reflect.DeepEqual(got[0]["rooms"], tc.rooms) {
			t.Fatalf("roomSelection %v, want room %q and rooms %v", got, tc.room, tc.rooms)
		}
	}
}

// settleWorld ticks until every room map of the world has spawned.
func settleWorld(t *testing.T, f *fixture) {
	t.Helper()
	gametest.StepUntil(t, f.e, 60, "the rooms spawn", func() bool {
		for _, l := range f.e.Rooms() {
			if w := l.World(); w != "" && !l.Spawned() {
				return false
			}
		}
		return true
	})
}

// TestWorldRoomTool: settings.roomTool sets the tool of the overview, a bad
// name or a room view answers an error, and the session putting the tool
// back is sent as "roomTool".
func TestWorldRoomTool(t *testing.T) {
	f := worldFixture(t, "w.world.json")
	f.recv(`{"type":"settings","roomTool":"create"}`)
	if errs := f.host.take("error"); len(errs) != 1 || !strings.Contains(errs[0]["message"].(string), "bridge: settings: roomTool: editor: SetRoomTool: no world is open") {
		t.Errorf("tool before the document answered %v", errs)
	}
	f.recv(textMsg("document", "", bridgeWorld(`{"x":0,"y":0}`)))
	f.recv(`{"type":"settings","roomTool":"create"}`)
	if f.b.RoomTool() != editor.RoomToolCreate {
		t.Errorf("tool %v", f.b.RoomTool())
	}
	f.recv(`{"type":"settings","roomTool":"lasso"}`)
	if errs := f.host.take("error"); len(errs) != 1 || !strings.Contains(errs[0]["message"].(string), `unknown room tool "lasso"`) || f.b.RoomTool() != editor.RoomToolCreate {
		t.Errorf("a bad tool answered %v, tool %v", errs, f.b.RoomTool())
	}
	f.b.event(editor.RoomToolChange{Tool: editor.RoomToolSelect})
	if got := f.host.take("roomTool"); len(got) != 1 || got[0]["tool"] != "select" {
		t.Errorf("roomTool %v", got)
	}

	room := worldFixture(t, "w.world.json#start")
	room.recv(textMsg("document", "", bridgeWorld(`{"x":0,"y":0}`)))
	room.recv(`{"type":"settings","roomTool":"create"}`)
	if errs := room.host.take("error"); len(errs) != 1 || !strings.Contains(errs[0]["message"].(string), "for the overview") {
		t.Errorf("create in a room answered %v", errs)
	}
}

// TestWorldRoomCreate: a create sends "roomCreate"; the host's document with
// the room is the echo, and undo (the old text) removes the room again.
func TestWorldRoomCreate(t *testing.T) {
	f := worldFixture(t, "w.world.json")
	old := bridgeWorld(`{"x":-64,"y":32}`)
	f.recv(textMsg("document", "", old))
	settleWorld(t, f)
	f.b.event(editor.RoomCreate{Room: "room-1", Position: gfx.Vec2{X: 96, Y: 8}, Size: gfx.Vec2{X: 48, Y: 32}})
	got := f.host.take("roomCreate")
	want := `[{"position":{"x":96,"y":8},"room":"room-1","size":{"x":48,"y":32},"type":"roomCreate"}]`
	if raw, _ := json.Marshal(got); string(raw) != want {
		t.Fatalf("roomCreate %s\nwant %s", raw, want)
	}
	added := strings.Replace(old, `"rooms":[`, `"rooms":[{"id":"room-1","position":{"x":96,"y":8},"size":{"x":48,"y":32},"objects":[]},`, 1)
	f.recv(textMsg("document", "", added))
	settleWorld(t, f)
	if r := f.b.Rooms(); len(r) != 3 || r[0].ID != "room-1" {
		t.Fatalf("after the echo: %v", r)
	}
	f.recv(textMsg("document", "", old)) // undo
	settleWorld(t, f)
	if r := f.b.Rooms(); len(r) != 2 || r[0].ID != "start" {
		t.Fatalf("after undo: %v", r)
	}
	if a := f.host.take("applied"); len(a) != 3 || a[1]["error"] != "" || a[2]["error"] != "" {
		t.Errorf("applied %v", a)
	}
}

// TestWorldRoomResize: a resize sends "roomResize" with the shifts; the
// host's document is the echo and undo restores the room.
func TestWorldRoomResize(t *testing.T) {
	f := worldFixture(t, "w.world.json")
	old := bridgeWorld(`{"x":-64,"y":32}`)
	f.recv(textMsg("document", "", old))
	settleWorld(t, f)
	f.b.event(editor.RoomResize{Room: "start", Position: gfx.Vec2{X: -80, Y: 32}, Size: gfx.Vec2{X: 80, Y: 32},
		Layers: []worldedit.LayerShift{{Layer: "ground", CellOrigin: worldfile.Point{X: 2}}},
		Edits:  []editor.Edit{{ID: "hero", Component: "Transform", JSON: json.RawMessage(`{"Pos":{"X":26,"Y":4}}`), Override: true}}})
	got := f.host.take("roomResize")
	want := `[{"edits":[{"component":"Transform","id":"hero","json":{"Pos":{"X":26,"Y":4}},"override":true}],` +
		`"layers":[{"cellOrigin":{"x":2,"y":0},"layer":"ground"}],` +
		`"position":{"x":-80,"y":32},"room":"start","size":{"x":80,"y":32},"type":"roomResize"}]`
	if raw, _ := json.Marshal(got); string(raw) != want {
		t.Fatalf("roomResize %s\nwant %s", raw, want)
	}
	// A resize without shifts sends empty lists, not null.
	f.b.event(editor.RoomResize{Room: "start", Position: gfx.Vec2{X: -64, Y: 32}, Size: gfx.Vec2{X: 72, Y: 32}})
	if got := f.host.take("roomResize"); len(got) != 1 || len(got[0]["layers"].([]any)) != 0 || len(got[0]["edits"].([]any)) != 0 {
		t.Errorf("roomResize without shifts %v", got)
	}
	resized := strings.Replace(old, `"size":{"x":64,"y":32}`, `"size":{"x":72,"y":32}`, 1)
	f.recv(textMsg("document", "", resized))
	if r := f.b.Rooms(); r[0].Size != (gfx.Vec2{X: 72, Y: 32}) {
		t.Fatalf("after the echo: %v", r)
	}
	f.recv(textMsg("document", "", old)) // undo
	if r := f.b.Rooms(); r[0].Size != (gfx.Vec2{X: 64, Y: 32}) {
		t.Fatalf("after undo: %v", r)
	}
}

// TestWorldObjectLayer: a host that puts an object on another layer
// (worldedit.SetObjectLayer) sends the new text as a document; the object
// moves into the new band, and the old text moves it back. No message goes
// out: the layer is a panel edit.
func TestWorldObjectLayer(t *testing.T) {
	f := worldFixture(t, "w.world.json#start")
	old := bridgeWorld(`{"x":0,"y":0}`, worldRecord("hero", "actors", 0, 0))
	f.recv(textMsg("document", "", old))
	en, _ := f.b.Entity("hero")
	f.host.sent = nil
	next, err := worldedit.SetObjectLayer([]byte(old), "start", "hero", "fx")
	if err != nil {
		t.Fatal(err)
	}
	f.recv(textMsg("document", "", string(next)))
	en, _ = f.b.Entity("hero")
	if l := spriteLayerOf(f, en); l != 300 {
		t.Errorf("hero layer %d after the change, want fx + 0", l)
	}
	f.recv(textMsg("document", "", old)) // undo
	en, _ = f.b.Entity("hero")
	if l := spriteLayerOf(f, en); l != 200 {
		t.Errorf("hero layer %d after undo, want actors + 0", l)
	}
	for _, m := range f.host.sent {
		if editTypes[m["type"].(string)] {
			t.Errorf("sent %v", m)
		}
	}
}

// TestWorldCreate: create in a room names the room and places the object
// room-locally; the overview refuses it.
func TestWorldCreate(t *testing.T) {
	f := worldFixture(t, "w.world.json")
	f.recv(textMsg("document", "", bridgeWorld(`{"x":-64,"y":32}`)))
	f.recv(`{"type":"create"}`)
	if errs := f.host.take("error"); len(errs) != 1 || !strings.Contains(errs[0]["message"].(string), "open a room") {
		t.Fatalf("errors %v", errs)
	}
	f.recv(textMsg("open", "w.world.json#start", bridgeWorld(`{"x":-64,"y":32}`)))
	f.recv(`{"type":"camera","x":-60,"y":40,"zoom":1}`)
	f.recv(`{"type":"create"}`)
	c := f.host.take("create")
	if len(c) != 1 || c[0]["room"] != "start" {
		t.Fatalf("create %v", c)
	}
	pos := c[0]["object"].(map[string]any)["components"].(map[string]any)["Transform"].(map[string]any)["Pos"].(map[string]any)
	if pos["X"] != float64(4) || pos["Y"] != float64(8) {
		t.Errorf("created at %v, want room-local (4, 8)", pos)
	}

	// In the snap mode grid, new objects start on a grid corner.
	f.recv(`{"type":"settings","snap":"grid"}`)
	f.recv(`{"type":"camera","x":-58,"y":47,"zoom":1}`)
	f.recv(`{"type":"create"}`)
	if c = f.host.take("create"); len(c) != 1 {
		t.Fatalf("create %v", c)
	}
	pos = c[0]["object"].(map[string]any)["components"].(map[string]any)["Transform"].(map[string]any)["Pos"].(map[string]any)
	if x, y := pos["X"].(float64), pos["Y"].(float64); math.Mod(x, 8) != 0 || math.Mod(y, 8) != 0 {
		t.Errorf("created at %v, want a corner of the 8 pixel grid", pos)
	}
}

func spriteLayerOf(f *fixture, en ecs.Entity) int16 {
	return ecs.GetComp[gfx.Sprite](f.e.World(), en).Layer
}

// TestSettingsGridAndBand: grid takes {cellSize, origin}; band sets the
// world's current band, and an unknown one answers an error.
func TestSettingsGridAndBand(t *testing.T) {
	f := worldFixture(t, "w.world.json#start")
	f.recv(`{"type":"settings","grid":{"cellSize":{"x":8,"y":4},"origin":{"x":1,"y":2}}}`)
	if g := f.b.Grid(); g != (editor.Grid{CellSize: gfx.Vec2{X: 8, Y: 4}, Origin: gfx.Vec2{X: 1, Y: 2}}) {
		t.Errorf("grid %v", g)
	}
	for _, bad := range []string{`{"cellSize":{"x":0,"y":4}}`, `{"origin":{"x":1}}`, `"x"`} {
		f.recv(`{"type":"settings","grid":` + bad + `}`)
		if errs := f.host.take("error"); len(errs) != 1 || !strings.Contains(errs[0]["message"].(string), "bridge: settings: grid") {
			t.Errorf("grid %s answered %v", bad, errs)
		}
	}
	f.recv(`{"type":"settings","band":"actors"}`)
	if errs := f.host.take("error"); len(errs) != 1 || !strings.Contains(errs[0]["message"].(string), "no world is open") {
		t.Errorf("band before the document answered %v", errs)
	}
	f.recv(textMsg("document", "", bridgeWorld(`{"x":0,"y":0}`)))
	f.recv(`{"type":"settings","band":"actors"}`)
	if f.b.Band() != "actors" {
		t.Errorf("band %q", f.b.Band())
	}
	f.recv(`{"type":"settings","band":"nope"}`)
	if errs := f.host.take("error"); len(errs) != 1 || !strings.Contains(errs[0]["message"].(string), `no layer "nope"`) || f.b.Band() != "actors" {
		t.Errorf("unknown band answered %v, band %q", errs, f.b.Band())
	}
}

// TestWorldCreateBandAndWarnings: a new object gets the default band as its
// "layer"; warnings go out as "error" once while they last.
func TestWorldCreateBandAndWarnings(t *testing.T) {
	f := worldFixture(t, "w.world.json#start")
	text := strings.Replace(bridgeWorld(`{"x":0,"y":0}`, visual("bare", 0, 0)), `"tileSize"`, `"editor":{"defaultLayer":"actors"},"tileSize"`, 1)
	f.recv(textMsg("document", "", text))
	warn := func() []string {
		var out []string
		for _, m := range f.host.take("error") {
			out = append(out, m["message"].(string))
		}
		return out
	}
	if w := warn(); len(w) != 1 || !strings.Contains(w[0], "world: rooms[start].objects[bare]: draws (Sprite) but has no layer") {
		t.Fatalf("warnings %v", w)
	}
	f.recv(textMsg("document", "", text+" "))
	if w := warn(); len(w) != 0 {
		t.Errorf("a lasting warning was sent again: %v", w)
	}
	f.recv(`{"type":"create"}`)
	c := f.host.take("create")
	if len(c) != 1 || c[0]["object"].(map[string]any)["layer"] != "actors" {
		t.Fatalf("create %v", c)
	}
	f.recv(`{"type":"settings","band":"fx"}`)
	f.recv(`{"type":"drop","path":"box.png","x":160,"y":90,"option":"Sprite"}`)
	if c := f.host.take("create"); len(c) != 1 || c[0]["object"].(map[string]any)["layer"] != "fx" {
		t.Fatalf("drop %v", c)
	}
}

// TestWorldTileMessages: the paint events go out in the document's cell
// form; "brush" sets the session's brush and rejects bad parts.
func TestWorldTileMessages(t *testing.T) {
	f := worldFixture(t, "w.world.json#start")
	f.recv(textMsg("document", "", bridgeWorld(`{"x":0,"y":0}`)))
	f.recv(`{"type":"settings","brush":{"tool":"paint","layer":"ground","tile":2,"flip":["vertical","diagonal"]}}`)
	if b := f.b.Brush(); !b.Equal(editor.Brush{Tool: editor.PaintTiles, Layer: "ground", Stamp: editor.TileStamp(worldfile.Tile{ID: 2, Flip: worldfile.FlipVertical | worldfile.FlipDiagonal})}) {
		t.Errorf("brush %+v", b)
	}
	for _, bad := range []string{
		`{"tool":"spray"}`, `{"tool":"paint","layer":"ground","flip":["up"]}`, `{"tool":"paint","layer":"nope"}`,
		`{"tool":"fill","layer":"ground","stamp":{"width":2,"height":1,"tiles":[1]}}`, `{"tool":"paint","layer":"ground","stamp":{"width":0,"height":0,"tiles":[]}}`,
	} {
		f.recv(`{"type":"settings","brush":` + bad + `}`)
		if errs := f.host.take("error"); len(errs) != 1 || !strings.Contains(errs[0]["message"].(string), "bridge: settings: brush: ") {
			t.Errorf("brush %s answered %v", bad, errs)
		}
	}
	if f.b.Brush().Stamp.Cells[0].ID != 2 {
		t.Error("a bad brush changed the brush")
	}

	f.recv(`{"type":"settings","brush":{"tool":"fill","layer":"ground","stamp":{"width":2,"height":1,"tiles":[1,null]}}}`)
	if b := f.b.Brush(); b.Tool != editor.PaintFill || !b.Stamp.Equal(editor.Stamp{Width: 2, Height: 1, Cells: []worldfile.Tile{{ID: 1}, {Empty: true}}}) {
		t.Errorf("stamp brush %+v", b)
	}
	f.b.event(editor.BrushChange{Brush: f.b.Brush()})
	msg, _ := json.Marshal(f.host.take("brush"))
	if want := `[{"layer":"ground","random":false,"stamp":{"height":1,"tiles":[1,null],"width":2},"tool":"fill","type":"brush"}]`; string(msg) != want {
		t.Errorf("brush %s\nwant %s", msg, want)
	}

	f.b.event(editor.Tiles{Room: "start", Layer: "ground", Cells: []editor.TileCell{
		{Index: 0, Tile: worldfile.Tile{ID: 3}},
		{Index: 1, Tile: worldfile.Tile{Empty: true}},
		{Index: 2, Tile: worldfile.Tile{ID: 1, Flip: worldfile.FlipHorizontal}},
	}})
	raw, _ := json.Marshal(f.host.take("tiles"))
	if want := `[{"cells":[[0,3],[1,null],[2,{"flip":["horizontal"],"id":1}]],"layer":"ground","room":"start","type":"tiles"}]`; string(raw) != want {
		t.Errorf("tiles %s\nwant %s", raw, want)
	}
	f.b.event(editor.TileLayerResize{Room: "start", Layer: "ground", CellOrigin: image.Pt(-1, 0), Width: 2, Height: 1,
		Tiles: []worldfile.Tile{{ID: 1}, {Empty: true}}})
	raw, _ = json.Marshal(f.host.take("tileLayerResize"))
	if want := `[{"cellOrigin":{"x":-1,"y":0},"height":1,"layer":"ground","room":"start","tiles":[1,null],"type":"tileLayerResize","width":2}]`; string(raw) != want {
		t.Errorf("tileLayerResize %s\nwant %s", raw, want)
	}
}

// TestWorldTileUndo: the host's undo after a stroke is the old text, and
// the map's cells come back from it.
func TestWorldTileUndo(t *testing.T) {
	f := worldFixture(t, "w.world.json#start")
	old := bridgeWorld(`{"x":0,"y":0}`)
	f.recv(textMsg("document", "", old))
	cell := func() uint32 {
		for _, l := range f.e.Rooms() {
			if w := l.World(); w != "" && len(l.Map().Layers) > 0 {
				return f.e.Stores().Maps().Get(l.Map().Handle).Layers[0].Cells[0].Tile()
			}
		}
		return 0
	}
	gametest.StepUntil(t, f.e, 60, "the room spawns", func() bool { return cell() != 0 })
	before := cell()
	f.recv(textMsg("document", "", strings.Replace(old, `"tiles":[0,1]`, `"tiles":[3,1]`, 1)))
	gametest.StepUntil(t, f.e, 60, "the painted cell", func() bool { return cell() == before+3 })
	f.recv(textMsg("document", "", old))
	gametest.StepUntil(t, f.e, 60, "the undone cell", func() bool { return cell() == before })
	if a := f.host.take("applied"); len(a) != 3 || a[2]["error"] != "" {
		t.Errorf("applied %v", a)
	}
}

// TestWorldLayerHidden: "worldLayerHidden" hides a layer's band in the
// editor's view only, the "layers" list reports it, it lasts across rooms
// of the same world and ends with another file; an unknown layer is an
// error.
func TestWorldLayerHidden(t *testing.T) {
	f := worldFixture(t, "w.world.json")
	f.recv(textMsg("document", "", bridgeWorld(`{"x":0,"y":0}`)))
	f.host.take("layers")
	backBand := int16(1 * 100)
	hidden := func(layer int16) bool { return f.e.Layers().HiddenBy(layer, render.HideEditor) }

	f.recv(`{"type":"worldLayerHidden","layer":"back","hidden":true}`)
	if !hidden(backBand) || !hidden(backBand+99) || hidden(0) || hidden(200) {
		t.Fatal("back's band is not the only hidden one")
	}
	if f.e.Layers().HiddenBy(backBand, render.HideGame) {
		t.Fatal("the editor toggle set the game's flag")
	}
	layers := f.host.take("layers")
	if len(layers) != 1 || layers[0]["layers"].([]any)[1].(map[string]any)["hidden"] != true {
		t.Fatalf("layers %v", layers)
	}

	f.recv(textMsg("open", "w.world.json#start", bridgeWorld(`{"x":0,"y":0}`)))
	if !hidden(backBand) {
		t.Fatal("opening a room of the same world showed the layer")
	}

	f.recv(`{"type":"worldLayerHidden","layer":"nope","hidden":true}`)
	if e := f.host.take("error"); len(e) != 1 || !strings.Contains(e[0]["message"].(string), `the world has no layer "nope"`) {
		t.Fatalf("error %v", e)
	}

	f.recv(`{"type":"worldLayerHidden","layer":"back","hidden":false}`)
	if hidden(backBand) {
		t.Fatal("back stayed hidden")
	}
	f.recv(`{"type":"worldLayerHidden","layer":"back","hidden":true}`)
	f.recv(textMsg("open", "test.prefab.json", `{"objects":[]}`))
	if a := f.host.take("applied"); len(a) == 0 || a[len(a)-1]["error"] != "" {
		t.Fatalf("applied %v", a)
	}
	if hidden(backBand) {
		t.Fatal("another file kept the editor's hidden layer")
	}
}

// TestWorldLayerPerTile: "layers" goes out again with the reason why a layer
// of the open room draws tile by tile, once the room's map has loaded, and
// once more when an edit takes the reason away. The overview has none.
func TestWorldLayerPerTile(t *testing.T) {
	const cells, layer = `"tiles":[0,1]`, `"tilesets":["t"]}`
	world := strings.Replace(bridgeWorld(`{"x":0,"y":0}`), layer, `"tilesets":["t","fit"]}`, 1)
	world = strings.Replace(world, `{"id":"t","source":"t.tsj"}`, `{"id":"t","source":"t.tsj"},{"id":"fit","source":"fit.tsj"}`, 1)
	scaled := strings.Replace(world, cells, `"tiles":[0,{"set":"fit","id":0}]`, 1)
	f := worldFixtureWith(t, "w.world.json#start", fstest.MapFS{
		"fit.tsj": {Data: []byte(`{"name":"fit","image":"t.png","tilewidth":16,"tileheight":16,"columns":1,"tilecount":1,"tilerendersize":"grid"}`)},
	})
	settle := func() (sent int, last any) {
		t.Helper()
		for range 30 {
			if err := f.e.Update(); err != nil {
				t.Fatal(err)
			}
		}
		msgs := f.host.take("layers")
		if len(msgs) > 0 {
			last = msgs[len(msgs)-1]["layers"].([]any)[0].(map[string]any)["perTile"]
		}
		return len(msgs), last
	}

	f.recv(textMsg("document", "", scaled))
	if _, why := settle(); why != "scaled" {
		t.Fatalf("perTile %v, want scaled", why)
	}
	if n, _ := settle(); n != 0 {
		t.Errorf("layers sent %d times without a change", n)
	}
	f.recv(textMsg("document", "", world))
	if _, why := settle(); why != nil {
		t.Errorf("perTile %v after the scaled tile went, want none", why)
	}
	f.recv(textMsg("document", "", scaled))
	settle()
	f.recv(textMsg("open", "w.world.json", scaled))
	if _, why := settle(); why != nil {
		t.Errorf("perTile %v in the overview, want none", why)
	}
}
