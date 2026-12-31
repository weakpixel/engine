package mcpserver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/weakpixel/engine/formats/worldfile"
)

// editWorld is a two-room world whose attic must never change when the
// hall is edited.
const (
	editAttic = `{"id":"attic","position":{"x":8,"y":0},"size":{"x":8,"y":8},"objects":[
			{"id":"n","layer":"back","components":{"Transform":{"Pos":{"X":3,"Y":3}}}}]}`
	editWorld = `{"format":"weakpixel.world","version":0,"defaultRoom":"hall","tileSize":{"x":8,"y":8},
	"editor":{"defaultLayer":"main"},
	"layers":[{"id":"back","kind":"objects"},{"id":"main","kind":"objects"}],"tilesets":[],"rooms":[
		{"id":"hall","position":{"x":0,"y":0},"size":{"x":8,"y":8},"objects":[
			{"id":"c","layer":"main","components":{"Transform":{"Pos":{"X":1,"Y":2}}}}]},
		` + editAttic + `]}`
)

func worldServer(t *testing.T) (dir string, read func() string, call func(name, args string) map[string]any, fail func(name, args string) string) {
	t.Helper()
	dir = copyFixture(t)
	file := filepath.Join(dir, "assets", "w", "w.world.json")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(editWorld), 0o644); err != nil {
		t.Fatal(err)
	}
	s := newServer(t, dir)
	read = func() string {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	call = func(name, args string) map[string]any { t.Helper(); return mustCall(t, s, name, args) }
	fail = func(name, args string) string { t.Helper(); return mustFail(t, s, name, args) }
	return dir, read, call, fail
}

// hallObjects decodes the hall's objects of the world text.
func hallObjects(t *testing.T, text string) []worldfile.Object {
	t.Helper()
	f, err := worldfile.Decode([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	r, err := f.Room("hall")
	if err != nil {
		t.Fatal(err)
	}
	return r.Objects
}

// TestWorldEditTools: the object edit tools edit one room of a world in
// place, and the offline check guards the result.
func TestWorldEditTools(t *testing.T) {
	_, read, call, fail := worldServer(t)

	mustContain(t, fail("place_object", `{"path":"w/w.world.json","x":1,"y":1}`), `is a world: give "room"`)
	mustContain(t, fail("place_object", `{"path":"w/w.world.json","room":"cellar","x":1,"y":1}`), `has no room "cellar"`)
	mustContain(t, fail("place_object", `{"path":"w/w.world.json","room":"hall","band":"nope","x":1,"y":1}`), `has no layer "nope"`)

	out := call("place_object", `{"path":"w/w.world.json","room":"hall","x":4,"y":5}`)
	if out["id"] != "object-1" || out["changed"] != true {
		t.Fatalf("place_object = %v", out)
	}
	text := read()
	if !strings.Contains(text, editAttic) {
		t.Error("placing in the hall changed the attic")
	}
	objs := hallObjects(t, text)
	if len(objs) != 2 || objs[1].ID != "object-1" || objs[1].Layer != "main" || !strings.Contains(string(objs[1].Record), `"X":4`) {
		t.Fatalf("hall objects %+v", objs)
	}
	call("place_object", `{"path":"w/w.world.json","room":"hall","band":"back","x":0,"y":0,"id":"b"}`)
	if objs := hallObjects(t, read()); objs[2].Layer != "back" {
		t.Errorf("band back placed in %q", objs[2].Layer)
	}

	call("set_field", `{"path":"w/w.world.json","room":"hall","id":"c","component":"Transform","field":["Pos","X"],"value":7}`)
	text = read()
	if objs := hallObjects(t, text); !strings.Contains(string(objs[0].Record), `"X": 7`) && !strings.Contains(string(objs[0].Record), `"X":7`) {
		t.Errorf("set_field: %s", objs[0].Record)
	}
	if !strings.Contains(text, editAttic) {
		t.Error("set_field in the hall changed the attic")
	}

	call("set_object_layer", `{"path":"w/w.world.json","room":"hall","id":"c","layer":"back"}`)
	if objs := hallObjects(t, read()); objs[0].Layer != "back" {
		t.Errorf("set_object_layer left %q", objs[0].Layer)
	}
	mustContain(t, fail("set_object_layer", `{"path":"w/w.world.json","room":"hall","id":"c","layer":"sky"}`), `has no layer "sky"`)
	mustContain(t, fail("set_object_layer", `{"path":"w/w.world.json","room":"hall","id":"zz","layer":"back"}`), `zz`)

	// The offline check refuses what would break the world.
	before := read()
	mustContain(t, fail("add_component", `{"path":"w/w.world.json","room":"hall","id":"c","component":"demo.Nope"}`), "demo.Nope")
	if read() != before {
		t.Error("a refused edit changed the file")
	}

	call("remove_object", `{"path":"w/w.world.json","room":"attic","id":"n"}`)
	if strings.Contains(read(), `"id":"n"`) {
		t.Error("remove_object left the attic's object")
	}
}

func worldLayerIDs(t *testing.T, text string) []string {
	t.Helper()
	f, err := worldfile.Decode([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, l := range f.Layers {
		ids = append(ids, l.ID)
	}
	return ids
}

// TestWorldLayerTools: each layer tool writes through worldedit, a wrong
// expect refuses, and an invalid request writes nothing.
func TestWorldLayerTools(t *testing.T) {
	_, read, call, fail := worldServer(t)
	const path = `"path":"w/w.world.json"`

	out := call("add_world_layer", `{`+path+`,"id":"fx","kind":"objects","name":"Effects","ySort":true,"effect":{"blend":"additive"}}`)
	if change, ok := out["change"].(map[string]any); !ok || change["kind"].(float64) == 0 {
		t.Errorf("add: missing change summary: %v", out["change"])
	}
	f, _ := worldfile.Decode([]byte(read()))
	if ids := worldLayerIDs(t, read()); strings.Join(ids, ",") != "back,main,fx" || f.Layers[2].Name != "Effects" || !f.Layers[2].YSort || f.Layers[2].Effect == nil || f.Layers[2].Effect.Blend != "additive" {
		t.Errorf("add: layers %v %+v", ids, f.Layers[2])
	}
	call("add_world_layer", `{`+path+`,"id":"sky","kind":"objects","index":0}`)
	if ids := worldLayerIDs(t, read()); strings.Join(ids, ",") != "sky,back,main,fx" {
		t.Errorf("add at 0: %v", ids)
	}

	call("move_world_layer", `{`+path+`,"id":"sky","index":3}`)
	if ids := worldLayerIDs(t, read()); strings.Join(ids, ",") != "back,main,fx,sky" {
		t.Errorf("move: %v", ids)
	}

	// Omitted fields keep their value; null removes the effect.
	call("set_world_layer", `{`+path+`,"id":"fx","ySort":false,"fields":{"screen":true}}`)
	f, _ = worldfile.Decode([]byte(read()))
	if l := f.Layers[2]; l.YSort || !l.Screen || l.Name != "Effects" || l.Effect == nil {
		t.Errorf("set: %+v", l)
	}
	call("set_world_layer", `{`+path+`,"id":"fx","effect":null,"name":""}`)
	f, _ = worldfile.Decode([]byte(read()))
	if l := f.Layers[2]; l.Effect != nil || l.Name != "" {
		t.Errorf("set null: %+v", l)
	}

	// Rename rewrites the references, delete reports what it removed.
	call("rename_world_layer", `{`+path+`,"id":"main","newId":"actors"}`)
	text := read()
	if objs := hallObjects(t, text); objs[0].Layer != "actors" || !strings.Contains(text, `"defaultLayer":"actors"`) {
		t.Errorf("rename: %s", text)
	}
	out = call("delete_world_layer", `{`+path+`,"id":"actors"}`)
	removed := out["removed"].([]any)
	if len(removed) != 1 || removed[0].(map[string]any)["room"] != "hall" || removed[0].(map[string]any)["objects"].([]any)[0] != "c" {
		t.Errorf("removed %v", out["removed"])
	}
	text = read()
	if objs := hallObjects(t, text); len(objs) != 0 || strings.Contains(text, "defaultLayer") || !strings.Contains(text, editAttic) {
		t.Errorf("delete: %s", text)
	}

	// Refusals write nothing.
	before := read()
	mustContain(t, fail("add_world_layer", `{`+path+`,"id":"back","kind":"objects"}`), "already has a layer")
	mustContain(t, fail("delete_world_layer", `{`+path+`,"id":"nope"}`), "no layer")
	mustContain(t, fail("rename_world_layer", `{`+path+`,"id":"back","newId":"sky"}`), "already has")
	mustContain(t, fail("move_world_layer", `{`+path+`,"id":"back"}`), "index")
	mustContain(t, fail("move_world_layer", `{`+path+`,"id":"back","index":9}`), "out of range")
	mustContain(t, fail("set_world_layer", `{`+path+`,"id":"back","effect":{"blend":"bogus"}}`), "unknown blend")
	mustContain(t, fail("set_world_layer", `{`+path+`,"id":"back","ySort":true,"expect":"0000"}`), "changed since")
	mustContain(t, fail("add_world_layer", `{"path":"w/other.prefab.json","id":"x","kind":"objects"}`), "other.prefab.json")
	if read() != before {
		t.Error("a refused edit changed the file")
	}
}

// TestWorldPropertyTool: set_world_property edits the world's, a room's and a
// layer's properties.
func TestWorldPropertyTool(t *testing.T) {
	_, read, call, fail := worldServer(t)
	const path = `"path":"w/w.world.json"`
	original := read()
	call("set_world_property", `{`+path+`,"name":"music","value":"forest.ogg"}`)
	call("set_world_property", `{`+path+`,"room":"hall","name":"dark","value":true}`)
	call("set_world_property", `{`+path+`,"room":"hall","name":"dark","newName":"night"}`)
	call("set_world_property", `{`+path+`,"layer":"back","name":"wind","value":2.0}`)
	f, err := worldfile.Decode([]byte(read()))
	if err != nil {
		t.Fatal(err)
	}
	hall, err := f.Room("hall")
	if err != nil {
		t.Fatal(err)
	}
	music, _ := f.Props.String("music")
	night, _ := hall.Props.Bool("night")
	wind, _ := f.Layers[0].Props.Get("wind")
	if music != "forest.ogg" || !night || len(hall.Props) != 1 || wind != 2.0 {
		t.Errorf("props %v %v %v", f.Props, hall.Props, f.Layers[0].Props)
	}
	before := read()
	mustContain(t, fail("set_world_property", `{`+path+`,"name":"x"}`), "value")
	mustContain(t, fail("set_world_property", `{`+path+`,"name":"x","value":[1]}`), "want a string, a number or a bool")
	mustContain(t, fail("set_world_property", `{`+path+`,"room":"nope","name":"x","value":1}`), "no room")
	mustContain(t, fail("set_world_layer", `{`+path+`,"id":"back","fields":{"props":{"a":1}}}`), "set_world_property")
	if read() != before {
		t.Error("a refused edit changed the file")
	}
	call("set_world_property", `{`+path+`,"name":"music","value":null}`)
	call("set_world_property", `{`+path+`,"room":"hall","name":"night","value":null}`)
	call("set_world_property", `{`+path+`,"layer":"back","name":"wind","value":null}`)
	if read() != original {
		t.Errorf("removing the properties left %s", read())
	}
}

// TestWorldRoomTools: the room, room content, tileset and editor tools write
// through worldedit, and a refused request writes nothing.
func TestWorldRoomTools(t *testing.T) {
	_, read, call, fail := worldServer(t)
	const path = `"path":"w/w.world.json"`
	decode := func() *worldfile.File {
		t.Helper()
		f, err := worldfile.Decode([]byte(read()))
		if err != nil {
			t.Fatal(err)
		}
		return f
	}

	call("set_room_name", `{`+path+`,"room":"attic","name":"Attic"}`)
	if r, _ := decode().RoomRef("attic"); r.Name != "Attic" {
		t.Errorf("name %q", r.Name)
	}
	call("duplicate_room", `{`+path+`,"room":"attic","newId":"loft","x":16,"y":0}`)
	if r, ok := decode().RoomRef("loft"); !ok || r.Position.X != 16 || r.Name != "Attic" {
		t.Errorf("duplicate: %+v", r)
	}
	call("set_borders", `{`+path+`,"borders":"open"}`)
	call("set_borders", `{`+path+`,"room":"loft","borders":"closed"}`)
	if f := decode(); f.Borders != "open" {
		t.Errorf("world borders %q", f.Borders)
	} else if r, _ := f.RoomRef("loft"); r.Borders != "closed" {
		t.Errorf("room borders %q", r.Borders)
	}
	call("set_world_script", `{`+path+`,"script":"w/lib/setup"}`)
	if f := decode(); f.Script != "w/lib/setup" {
		t.Errorf("script %q", f.Script)
	}
	call("set_world_script", `{`+path+`,"script":""}`)
	call("set_default_room", `{`+path+`,"room":"loft"}`)
	call("rename_room", `{`+path+`,"room":"loft","newId":"roof"}`)
	if f := decode(); f.DefaultRoom != "roof" {
		t.Errorf("default room %q after the rename", f.DefaultRoom)
	}
	out := call("delete_room", `{`+path+`,"room":"roof"}`)
	if d, ok := out["danglingExits"].([]any); !ok || len(d) != 0 {
		t.Errorf("danglingExits %v", out["danglingExits"])
	}
	if f := decode(); len(f.Rooms) != 2 || f.DefaultRoom != "hall" {
		t.Errorf("after delete: %d rooms, default %q", len(f.Rooms), f.DefaultRoom)
	}

	call("add_tileset", `{`+path+`,"id":"t","source":"tiles/t.tsj"}`)
	call("add_world_layer", `{`+path+`,"id":"ground","kind":"tiles","fields":{"tilesets":["t"],"collisionCategory":"solid","opacity":0.5}}`)
	call("add_world_layer", `{`+path+`,"id":"sky","kind":"image","index":0}`)
	call("set_room_image", `{`+path+`,"room":"hall","layer":"sky","image":"sky.png"}`)
	call("rename_tileset", `{`+path+`,"id":"t","newId":"terrain"}`)
	f, r, err := worldfile.DecodeRoom([]byte(read()), "hall")
	if err != nil {
		t.Fatal(err)
	}
	ground, _ := f.Layer("ground")
	if ground == nil || ground.Kind != worldfile.KindTiles || ground.OpacityOr1() != 0.5 || ground.CollisionCategory != "solid" ||
		len(ground.Tilesets) != 1 || ground.Tilesets[0] != "terrain" || r.Layers["sky"].Image != "sky.png" {
		t.Errorf("ground %+v, hall layers %+v", ground, r.Layers)
	}
	call("set_world_layer", `{`+path+`,"id":"ground","fields":{"opacity":null}}`)
	if strings.Contains(read(), "opacity") {
		t.Error("a null field is still written")
	}
	call("duplicate_world_layer", `{`+path+`,"id":"sky","newId":"clouds","content":true}`)
	if _, r, err := worldfile.DecodeRoom([]byte(read()), "hall"); err != nil || r.Layers["clouds"].Image != "sky.png" {
		t.Errorf("duplicate_world_layer: %+v, %v", r, err)
	}
	call("delete_world_layer", `{`+path+`,"id":"clouds"}`)
	call("clear_room_layer", `{`+path+`,"room":"hall","layer":"sky"}`)
	if strings.Contains(read(), "sky.png") {
		t.Error("clear_room_layer left the picture")
	}

	call("set_world_editor", `{`+path+`,"worldGrid":{"cellSize":{"x":8,"y":8}},"defaultLayer":"back","layerGrids":{"main":{"cellSize":{"x":4,"y":4}}}}`)
	e, err := worldfile.DecodeEditor(decode().Editor)
	if err != nil || e.WorldGrid == nil || e.DefaultLayer != "back" || e.LayerGrids["main"].CellSize.X != 4 {
		t.Errorf("editor %+v, %v", e, err)
	}
	call("set_world_editor", `{`+path+`,"worldGrid":null,"defaultLayer":"","layerGrids":{"main":null}}`)
	if strings.Contains(read(), `"editor"`) {
		t.Errorf("an empty editor block is still written: %s", read())
	}

	call("set_world_layer", `{`+path+`,"id":"main","effect":{"clear":"#ffffff"}}`)
	call("set_room_effect", `{`+path+`,"room":"hall","layer":"main","effect":{"clear":"#101030"}}`)
	if _, r, _ := worldfile.DecodeRoom([]byte(read()), "hall"); r.Effects["main"].Clear != "#101030" {
		t.Errorf("room effects %+v", r.Effects)
	}
	mustContain(t, fail("set_world_layer", `{`+path+`,"id":"main","effect":null}`), "hall")
	mustContain(t, fail("set_room_effect", `{`+path+`,"room":"hall","layer":"back","effect":{"off":true,"clear":"#101030"}}`), "off with other fields")
	call("set_room_effect", `{`+path+`,"room":"hall","layer":"back","effect":{"shader":"fog.kage","sampleBelow":true}}`)
	if _, r, _ := worldfile.DecodeRoom([]byte(read()), "hall"); r.Effects["back"].Shader == nil || *r.Effects["back"].Shader != "fog.kage" {
		t.Errorf("room effects %+v", r.Effects)
	}
	call("set_room_effect", `{`+path+`,"room":"hall","layer":"back","effect":null}`)
	call("set_room_effect", `{`+path+`,"room":"hall","layer":"main","effect":null}`)
	if strings.Contains(read(), `"effects"`) {
		t.Error("null left the room's effects")
	}

	before := read()
	mustContain(t, fail("remove_tileset", `{`+path+`,"id":"terrain"}`), "ground")
	mustContain(t, fail("set_room_image", `{`+path+`,"room":"hall","layer":"main","image":"a.png"}`), "objects layer")
	mustContain(t, fail("clear_room_layer", `{`+path+`,"room":"hall","layer":"main"}`), "objects layer")
	mustContain(t, fail("set_world_layer", `{`+path+`,"id":"ground","fields":{"kind":"image"}}`), "kind never changes")
	mustContain(t, fail("add_world_layer", `{`+path+`,"id":"x"}`), "kind")
	mustContain(t, fail("rename_room", `{`+path+`,"room":"hall","newId":"attic"}`), "already has a room")
	mustContain(t, fail("set_world_editor", `{`+path+`,"worldGrid":{"cellSize":{"x":0,"y":8}}}`), "must be positive")
	mustContain(t, fail("set_world_editor", `{`+path+`}`), "at least one")
	if read() != before {
		t.Error("a refused edit changed the file")
	}
	call("delete_world_layer", `{`+path+`,"id":"ground"}`)
	call("remove_tileset", `{`+path+`,"id":"terrain"}`)
	if f := decode(); len(f.Tilesets) != 0 {
		t.Errorf("tilesets %+v", f.Tilesets)
	}
}
