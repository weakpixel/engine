package mcpserver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// editWorld is a two-room world whose attic must never change when the
// hall is edited.
const (
	editAttic = `{"id":"attic","position":{"x":8,"y":0},"size":{"x":8,"y":8},"mapLayers":[],"objects":[
			{"id":"n","layer":"back","components":{"Transform":{"Pos":{"X":3,"Y":3}}}}]}`
	editWorld = `{"format":"weakpixel.world","version":0,"defaultRoom":"hall","tileSize":{"x":8,"y":8},
	"editor":{"defaultLayer":"main"},
	"layers":[{"id":"back"},{"id":"main"}],"tilesets":[],"rooms":[
		{"id":"hall","position":{"x":0,"y":0},"size":{"x":8,"y":8},"mapLayers":[],"objects":[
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

	call("add_world_layer", `{`+path+`,"id":"fx","name":"Effects","ySort":true,"effect":{"blend":"additive"}}`)
	f, _ := worldfile.Decode([]byte(read()))
	if ids := worldLayerIDs(t, read()); strings.Join(ids, ",") != "back,main,fx" || f.Layers[2].Name != "Effects" || !f.Layers[2].YSort || f.Layers[2].Effect == nil || f.Layers[2].Effect.Blend != "additive" {
		t.Errorf("add: layers %v %+v", ids, f.Layers[2])
	}
	call("add_world_layer", `{`+path+`,"id":"sky","index":0}`)
	if ids := worldLayerIDs(t, read()); strings.Join(ids, ",") != "sky,back,main,fx" {
		t.Errorf("add at 0: %v", ids)
	}

	call("move_world_layer", `{`+path+`,"id":"sky","index":3}`)
	if ids := worldLayerIDs(t, read()); strings.Join(ids, ",") != "back,main,fx,sky" {
		t.Errorf("move: %v", ids)
	}

	// Omitted fields keep their value; null removes the effect.
	call("set_world_layer", `{`+path+`,"id":"fx","ySort":false}`)
	f, _ = worldfile.Decode([]byte(read()))
	if l := f.Layers[2]; l.YSort || l.Name != "Effects" || l.Effect == nil {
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
	out := call("delete_world_layer", `{`+path+`,"id":"actors"}`)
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
	mustContain(t, fail("add_world_layer", `{`+path+`,"id":"back"}`), "already has a layer")
	mustContain(t, fail("delete_world_layer", `{`+path+`,"id":"nope"}`), "no layer")
	mustContain(t, fail("rename_world_layer", `{`+path+`,"id":"back","newId":"sky"}`), "already has")
	mustContain(t, fail("move_world_layer", `{`+path+`,"id":"back"}`), "index")
	mustContain(t, fail("move_world_layer", `{`+path+`,"id":"back","index":9}`), "out of range")
	mustContain(t, fail("set_world_layer", `{`+path+`,"id":"back","effect":{"blend":"bogus"}}`), "unknown blend")
	mustContain(t, fail("set_world_layer", `{`+path+`,"id":"back","ySort":true,"expect":"0000"}`), "changed since")
	mustContain(t, fail("add_world_layer", `{"path":"w/other.level.json","id":"x"}`), "other.level.json")
	if read() != before {
		t.Error("a refused edit changed the file")
	}
}
