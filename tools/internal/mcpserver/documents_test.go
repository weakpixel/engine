package mcpserver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadDocument(t *testing.T) {
	s := newServer(t, fixture)

	t.Run("valid world", func(t *testing.T) {
		out := mustCall(t, s, "read_document", `{"path":"a/a.world.json"}`)
		data, _ := os.ReadFile(filepath.Join(fixture, "assets/a/a.world.json"))
		if out["text"] != string(data) || out["sha"] != sha(data) || out["name"] != "World A" || out["kind"] != "world" {
			t.Errorf("text, sha, name or kind wrong: %v", out)
		}
		if out["valid"] != true {
			t.Errorf("problems = %v", out["problems"])
		}
		got, _ := json.Marshal(out["rooms"])
		want := `[{"id":"start","objects":[{"components":["Transform","demo.Health"],"id":"left","index":0,"runtime/prefab":"global/prefabs/metal-crate.prefab.json"},` +
			`{"components":["Transform"],"id":"bare","index":1,"runtime/prefab":"global/prefabs/crate.prefab.json"},{"components":["Transform"],"index":2}]}]`
		if string(got) != want {
			t.Errorf("rooms = %s", got)
		}
		out = mustCall(t, s, "read_document", `{"path":"a/a.world.json","include_text":false}`)
		if _, ok := out["text"]; ok {
			t.Error("include_text false still returns the text")
		}
	})

	t.Run("problems", func(t *testing.T) {
		out := mustCall(t, s, "read_document", `{"path":"a/bad.world.json"}`)
		problems := out["problems"].([]any)
		var all []string
		for _, p := range problems {
			all = append(all, p.(string))
		}
		text := strings.Join(all, "\n")
		for _, want := range []string{
			`object "x": component demo.Health: $.HP: -1 is less than the minimum 0`,
			`$.Kind: 7 is not a value of the enum (0 Wood, 1 Metal)`,
			`object "x": component demo.Nope is not in the GOD`,
			`object "y": prefab "global/prefabs/missing.prefab.json" does not exist`,
		} {
			mustContain(t, text, want)
		}
		if out["valid"] != false {
			t.Error("valid = true")
		}
	})

	t.Run("refused paths", func(t *testing.T) {
		for _, tc := range []struct{ path, want string }{
			{"global/dot.png", "not a document"},
			{"../god/demo.god.json", "outside the asset root"},
			{"levels/none.world.json", "does not exist"},
		} {
			_, errText := callTool(t, s, "read_document", `{"path":"`+tc.path+`"}`)
			mustContain(t, errText, tc.want)
		}
	})
}

func TestReadDocumentChecks(t *testing.T) {
	dir := copyFixture(t)
	write := func(key, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "assets", filepath.FromSlash(key)), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("global/prefabs/loop-a.prefab.json", `{"objects":[{"runtime/prefab":"global/prefabs/loop-b.prefab.json"}]}`)
	write("global/prefabs/loop-b.prefab.json", `{"objects":[{"runtime/prefab":"global/prefabs/loop-a.prefab.json"}]}`)
	write("global/prefabs/two.prefab.json", `{"objects":[{"components":{}},{"components":{}}]}`)
	write("a/c.prefab.json", `{"objects":[{"id":"l","runtime/prefab":"global/prefabs/loop-a.prefab.json"},`+
		`{"id":"w","class":"Visual","runtime/prefab":"global/prefabs/crate.prefab.json"},{"id":"n"}]}`)
	write("a/d.prefab.json", `{"objects":[], "extra": 1}`)
	write("a/e.prefab.json", `{"objects":[]} {}`)
	s := newServer(t, dir)
	tests := []struct{ path, want string }{
		{"a/c.prefab.json", "global/prefabs/loop-a.prefab.json -> global/prefabs/loop-b.prefab.json -> global/prefabs/loop-a.prefab.json"},
		{"a/c.prefab.json", `object "w": object classes were removed: delete "class" and "group" from the object`},
		{"global/prefabs/two.prefab.json", "a prefab holds exactly one object, this one has 2"},
		{"a/d.prefab.json", `unknown field "extra"`},
		{"a/e.prefab.json", "data after the JSON document"},
	}
	for _, tc := range tests {
		out := mustCall(t, s, "read_document", `{"path":"`+tc.path+`"}`)
		var problems []string
		for _, p := range out["problems"].([]any) {
			problems = append(problems, p.(string))
		}
		mustContain(t, strings.Join(problems, "\n"), tc.want)
	}
}

func TestReadGetObject(t *testing.T) {
	s := newServer(t, fixture)

	out := mustCall(t, s, "get_object", `{"path":"a/a.world.json#start","id":"left"}`)
	if got, _ := json.Marshal(out["components"]); string(got) != `{"Transform":{"Pos":{"X":10,"Y":20}}}` {
		t.Errorf("components as written = %s", got)
	}

	out = mustCall(t, s, "get_object", `{"path":"a/a.world.json#start","id":"left","merged":true}`)
	comps := out["components"].(map[string]any)
	tr := comps["Transform"].(map[string]any)
	if pos, _ := json.Marshal(tr["Pos"]); string(pos) != `{"X":10,"Y":20}` || tr["Rot"] != 0.0 {
		t.Errorf("merged transform = %v", tr)
	}
	if h, _ := json.Marshal(comps["demo.Health"]); string(h) != `{"HP":3,"Kind":1}` {
		t.Errorf("health through the variant = %s", h)
	}
	if got, _ := json.Marshal(out["overridden"]); string(got) != `["Transform.Pos.X","Transform.Pos.Y"]` {
		t.Errorf("overridden = %s", got)
	}

	out = mustCall(t, s, "get_object", `{"path":"a/a.world.json#start","id":"bare","merged":true}`)
	if _, ok := out["components"].(map[string]any)["demo.Health"]; ok {
		t.Error("a null override did not remove the component")
	}
	if got, _ := json.Marshal(out["overridden"]); string(got) != `["demo.Health (removed)"]` {
		t.Errorf("overridden = %s", got)
	}

	out = mustCall(t, s, "get_object", `{"path":"a/a.world.json#start","index":2}`)
	if out["id"] != "" || out["components"].(map[string]any)["Transform"] == nil {
		t.Errorf("by index = %v", out)
	}

	for _, tc := range []struct{ args, want string }{
		{`{"path":"a/a.world.json#start","id":"nope"}`, `no object with id "nope"`},
		{`{"path":"a/a.world.json#start","index":9}`, "index 9 is out of range: the document has 3 objects"},
		{`{"path":"a/a.world.json#start"}`, "give the object's id or index"},
		{`{"path":"a/a.world.json#start","id":"left","index":0}`, "not both"},
	} {
		_, errText := callTool(t, s, "get_object", tc.args)
		mustContain(t, errText, tc.want)
	}
}

// TestMergePatchFixture checks mergePatch against the cases of god's
// shared fixture.
func TestMergePatchFixture(t *testing.T) {
	data, err := os.ReadFile("../../../god/testdata/merge-patch.json")
	if err != nil {
		t.Fatal(err)
	}
	var fx struct {
		Cases []struct {
			Name              string
			Base, Patch, Want json.RawMessage
		}
	}
	if err := json.Unmarshal(data, &fx); err != nil {
		t.Fatal(err)
	}
	for _, c := range fx.Cases {
		got, err := mergeJSON(c.Base, c.Patch)
		if err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		g, _ := decodeJSON(got)
		w, _ := decodeJSON(c.Want)
		gs, _ := json.Marshal(g)
		ws, _ := json.Marshal(w)
		if string(gs) != string(ws) {
			t.Errorf("%s: got %s, want %s", c.Name, gs, ws)
		}
	}
}

// TestReadWorld checks read_document and list_documents on a native world:
// layers, rooms with their objects and layers, and the world's problems.
func TestReadWorld(t *testing.T) {
	dir := copyFixture(t)
	world := `{"format":"weakpixel.world","version":0,"name":"W","defaultRoom":"hall","tileSize":{"x":8,"y":8},
	"layers":[{"id":"back","kind":"objects"},{"id":"main","kind":"objects"}],"tilesets":[],"rooms":[
		{"id":"hall","name":"Hall","position":{"x":0,"y":0},"size":{"x":8,"y":8},"objects":[
			{"id":"c","layer":"main","runtime/prefab":"global/prefabs/metal-crate.prefab.json","components":{}},
			{"components":{"Transform":{"Pos":{"X":1,"Y":2}}}}]},
		{"id":"attic","position":{"x":8,"y":0},"size":{"x":8,"y":8},"objects":[
			{"id":"n","layer":"back","components":{"demo.Nope":{}}}]}]}`
	if err := os.MkdirAll(filepath.Join(dir, "assets", "w"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "w", "w.world.json"), []byte(world), 0o644); err != nil {
		t.Fatal(err)
	}
	s := newServer(t, dir)

	out := mustCall(t, s, "read_document", `{"path":"w/w.world.json","include_text":false}`)
	if out["kind"] != "world" || out["name"] != "W" || out["defaultRoom"] != "hall" || out["sha"] != sha([]byte(world)) || out["valid"] != false {
		t.Errorf("world = %v", out)
	}
	if _, ok := out["text"]; ok {
		t.Error("include_text false still returns the text")
	}
	if got, _ := json.Marshal(out["layers"]); string(got) != `["back","main"]` {
		t.Errorf("layers = %s", got)
	}
	got, _ := json.Marshal(out["rooms"])
	want := `[{"id":"hall","name":"Hall","objects":[{"components":["Transform","demo.Health"],"id":"c","index":0,"layer":"main","runtime/prefab":"global/prefabs/metal-crate.prefab.json"},` +
		`{"components":["Transform"],"index":1}]},` +
		`{"id":"attic","objects":[{"components":["demo.Nope"],"id":"n","index":0,"layer":"back"}]}]`
	if string(got) != want {
		t.Errorf("rooms = %s\nwant    %s", got, want)
	}
	problems, _ := json.Marshal(out["problems"])
	mustContain(t, string(problems), `rooms[attic]: object \"n\": component demo.Nope is not in the GOD`)

	list := mustCall(t, s, "list_documents", `{"kind":"world"}`)
	if got, _ := json.Marshal(list["documents"]); !strings.HasSuffix(string(got), `{"kind":"world","name":"W","objects":3,"path":"w/w.world.json","rooms":2}]`) {
		t.Errorf("list_documents = %s", got)
	}
	if got := mustCall(t, s, "get_object", `{"path":"w/w.world.json","runtime/room":"hall","id":"c"}`); got["path"] != "w/w.world.json#hall" || got["index"] != 0.0 {
		t.Errorf("get_object = %v", got)
	}
	_, errText := callTool(t, s, "get_object", `{"path":"w/w.world.json","id":"c"}`)
	mustContain(t, errText, `give "runtime/room"`)
}
