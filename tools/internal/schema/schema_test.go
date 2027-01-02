package schema

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/support/gameconfig"
	"github.com/weakpixel/engine/support/project"
	testassets "github.com/weakpixel/engine/testdata/assets"
	"github.com/weakpixel/engine/tools/internal/goddoc"
)

// fixtureGOD holds two hand-kept GOD files (a game package and a level
// package): the GOD of a project is build output, not in git.
const fixtureGOD = "testdata/god"

func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestToJSONSchema(t *testing.T) {
	in := &god.TypeSchema{
		Type: "object",
		Properties: map[string]*god.TypeSchema{
			"Kind":  {Type: "integer", Nullable: true, XEnum: []god.EnumValue{{Value: 0, Name: "Point", Doc: "one"}, {Value: 1, Name: "Ring"}}},
			"Mood":  {Type: "string", XValues: []god.StringValue{{Value: "happy", Doc: "smiles"}, {Value: "angry"}}},
			"Tmp":   {Type: "number", XRuntime: true},
			"Image": {Type: "string", Format: "asset", XAsset: "sprite"},
			"Any":   {PreserveUnknownFields: true},
			"Tint":  {Type: "string", Format: god.FormatColor},
			"Inner": {Type: "object", Properties: map[string]*god.TypeSchema{"X": {Type: "number"}}, Required: []string{"X"}},
		},
		Required: []string{"Kind", "Tmp", "Inner"},
	}
	got := asMap(t, toJSONSchema(in, false))
	want := `{
	"type": "object", "additionalProperties": false, "required": ["Inner", "Kind"],
	"properties": {
		"Kind": {"type": ["integer", "null"], "enum": [0, 1, null], "enumDescriptions": ["Point: one", "Ring", "null"]},
		"Mood": {"type": "string", "enum": ["", "happy", "angry"], "enumDescriptions": ["empty", "smiles", ""]},
		"Image": {"type": "string", "x-asset": "sprite"},
		"Any": {},
		"Tint": {"type": "string", "format": "color-hex", "pattern": "^#([0-9a-fA-F]{6}|[0-9a-fA-F]{8})$"},
		"Inner": {"type": "object", "additionalProperties": false, "required": ["X"], "properties": {"X": {"type": "number"}}}
	}}`
	var wantM map[string]any
	if err := json.Unmarshal([]byte(want), &wantM); err != nil {
		t.Fatal(err)
	}
	if g, w := marshal(t, got), marshal(t, wantM); g != w {
		t.Errorf("got\n%s\nwant\n%s", g, w)
	}
	patch := marshal(t, asMap(t, toJSONSchema(in, true)))
	if strings.Contains(patch, `"required"`) {
		t.Errorf("patch form keeps required:\n%s", patch)
	}
}

func marshal(t *testing.T, v any) string {
	t.Helper()
	data, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestKindsAcceptSamples checks the fixed shapes against complete files of
// the test library and rejects typical mistakes.
func TestKindsAcceptSamples(t *testing.T) {
	shape := map[string]*god.TypeSchema{}
	for _, k := range kinds() {
		if k.build == nil {
			continue
		}
		s, err := k.build()
		if err != nil {
			t.Fatalf("%s: %v", k.name, err)
		}
		shape[k.name] = s
	}
	lib := testassets.Lib()
	for name, file := range map[string]string{
		"anim":     "global/hero/hero.anim.json",
		"bindings": "global/input/hero.bindings.json",
	} {
		if err := shape[name].Validate(lib[file].Data); err != nil {
			t.Errorf("%s: %v", file, err)
		}
	}
	for _, tc := range []struct{ kind, doc string }{
		{"library", `{"entries": {"global": ["global/fonts/ui.ttf#16"]}}`},
		{"game", `{"title": "A", "window": {"width": 2, "height": 1}, "screen": {"width": 2, "height": 1, "integerScale": true, "pixelSnap": "zoomed", "zoom": 1.5, "background": "#14121a"}, "tps": 60, "startupScreen": false, "input": {"bindings": "b", "mappings": ["m"], "players": 2}, "start": {"world": "a.world.json", "room": "r", "spawn": "s"}}`},
		{"weakpixel", `{"god": {"specs": "god", "out": "o.json"}, "schema": {"out": "s"}, "assets": {"root": "assets"}, "editor": {"tags": ["editor"], "snap": "grid", "grid": 8, "screenshots": "shots", "prefab": {"grid": 16}, "rate": {"idle": 5, "active": 60, "hidden": 0}}}`},
	} {
		if err := shape[tc.kind].Validate([]byte(tc.doc)); err != nil {
			t.Errorf("%s: %v", tc.kind, err)
		}
	}
	for _, tc := range []struct{ kind, doc string }{
		{"anim", `{"version": 1}`},
		{"anim", `{"version": 2, "sheet": "a.json"}`},
		{"game", `{"window": {"width": 2}}`},
		{"game", `{"input": {"players": 9}}`},
		{"game", `{"start": {"room": "r"}}`},
		{"weakpixel", `{"god": {"spec": "god"}}`},
		{"weakpixel", `{"editor": {"snap": 8}}`},
	} {
		if err := shape[tc.kind].Validate([]byte(tc.doc)); err == nil {
			t.Errorf("%s accepts %s", tc.kind, tc.doc)
		}
	}
}

// TestProjectShapeCoversKeys keeps the .weakpixel.json schema in step with
// the keys package project accepts.
func TestProjectShapeCoversKeys(t *testing.T) {
	s, err := projectShape()
	if err != nil {
		t.Fatal(err)
	}
	var walk func(path string, s *god.TypeSchema)
	seen := map[string]bool{}
	walk = func(path string, s *god.TypeSchema) {
		seen[path] = true
		var got []string
		for k, p := range s.Properties {
			got = append(got, k)
			if p.Type == "object" {
				sub := k
				if path != "" {
					sub = path + "." + k
				}
				walk(sub, p)
			}
		}
		slices.Sort(got)
		want := slices.Clone(project.Keys()[path])
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("keys at %q: schema %v, project %v", path, got, want)
		}
	}
	walk("", s)
	for path := range project.Keys() {
		if !seen[path] {
			t.Errorf("project object %q is not in the schema", path)
		}
	}
}

// TestGameShapeCoversKeys keeps the game.json schema in step with the keys
// package gameconfig accepts.
func TestGameShapeCoversKeys(t *testing.T) {
	s, err := gameShape()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for k, p := range s.Properties {
		if p.Type != "object" {
			got = append(got, k)
		}
		for sub := range p.Properties {
			got = append(got, k+"."+sub)
		}
	}
	slices.Sort(got)
	if want := gameconfig.Keys(); !slices.Equal(got, want) {
		t.Errorf("schema keys %v, want %v", got, want)
	}
}

func TestPrefabSchema(t *testing.T) {
	loaded, err := goddoc.Load([]string{fixtureGOD})
	comps := loaded.Components
	if err != nil {
		t.Fatal(err)
	}
	prefab := asMap(t, prefabSchema(comps))

	defs := prefab["definitions"].(map[string]any)
	for _, c := range comps {
		for _, prefix := range []string{"component.", "override."} {
			if _, ok := defs[prefix+c.Key()]; !ok {
				t.Errorf("no definition %s%s", prefix, c.Key())
			}
		}
	}
	if strings.Contains(marshal(t, defs["override.game.Weapon"]), `"required"`) {
		t.Error("override definition keeps required")
	}
	if !strings.Contains(marshal(t, defs["component.game.Weapon"]), `"required"`) {
		t.Error("component definition lost required")
	}

	objectsOf := func(doc map[string]any) map[string]any {
		return doc["properties"].(map[string]any)["objects"].(map[string]any)
	}
	if objectsOf(prefab)["maxItems"] != float64(1) {
		t.Error("a prefab holds exactly one object")
	}
	entry := objectsOf(prefab)["items"].(map[string]any)
	props := entry["properties"].(map[string]any)
	for _, gone := range []string{"group", "class"} {
		if _, ok := props[gone]; ok {
			t.Errorf("objects still have %q", gone)
		}
	}
	comp := props["components"].(map[string]any)
	if comp["additionalProperties"] != false || len(comp["properties"].(map[string]any)) != len(comps) {
		t.Errorf("components: %v keys, additionalProperties %v", len(comp["properties"].(map[string]any)), comp["additionalProperties"])
	}
	// No component is required: an object is the set of components it has.
	if strings.Contains(marshal(t, entry["allOf"]), `"game.Hero"`) {
		t.Error("a class rule is left")
	}
}

func TestRunWritesFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	var stdout bytes.Buffer
	if err := Run(Options{Out: dir, Inputs: []string{fixtureGOD}}, &stdout); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"anim", "atlas", "bindings", "game", "library", "weakpixel", "prefab", "world"} {
		data, err := os.ReadFile(filepath.Join(dir, name+".schema.json"))
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if doc["$schema"] != jsonSchemaURL || doc["title"] == "" {
			t.Errorf("%s: $schema %v, title %v", name, doc["$schema"], doc["title"])
		}
	}

	// Without GOD files the fixed kinds are still written.
	empty := t.TempDir()
	dir2 := filepath.Join(t.TempDir(), "out")
	stdout.Reset()
	if err := Run(Options{Out: dir2, Inputs: []string{empty}}, &stdout); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir2, "prefab.schema.json")); err == nil {
		t.Error("prefab schema written without GOD files")
	}
	if !strings.Contains(stdout.String(), "prefab, world: skipped") {
		t.Errorf("no skip note:\n%s", stdout.String())
	}
	if _, err := os.Stat(filepath.Join(dir2, "anim.schema.json")); err != nil {
		t.Error(err)
	}
}

func TestRunUsesSchemaOut(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, project.FileName), []byte(`{"schema": {"out": "gen/schemas"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if err := Run(Options{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "gen", "schemas", "anim.schema.json")); err != nil {
		t.Error(err)
	}
}

// TestWorldSchema checks the native world schema: the document's fixed
// fields, layers with a kind, room content keyed by layer, and room objects
// that are a document's objects plus "layer".
func TestWorldSchema(t *testing.T) {
	loaded, err := goddoc.Load([]string{fixtureGOD})
	if err != nil {
		t.Fatal(err)
	}
	world := asMap(t, worldSchema(loaded.Components))
	prefab := asMap(t, prefabSchema(loaded.Components))
	if marshal(t, world["definitions"]) != marshal(t, prefab["definitions"]) {
		t.Error("world and prefab schemas define components differently")
	}
	props := world["properties"].(map[string]any)
	if props["format"].(map[string]any)["const"] != "weakpixel.world" {
		t.Errorf("format = %v", props["format"])
	}
	room := props["rooms"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
	object := room["objects"].(map[string]any)["items"].(map[string]any)
	objProps := object["properties"].(map[string]any)
	if _, ok := objProps["layer"]; !ok {
		t.Error("room objects have no layer")
	}
	prefabObj := prefab["properties"].(map[string]any)["objects"].(map[string]any)["items"].(map[string]any)
	if _, ok := prefabObj["properties"].(map[string]any)["layer"]; ok {
		t.Error("the prefab schema's objects got a layer")
	}
	for _, k := range []string{"id", "prefab", "components"} {
		if marshal(t, objProps[k]) != marshal(t, prefabObj["properties"].(map[string]any)[k]) {
			t.Errorf("object %s differs from the prefab's", k)
		}
	}
	if _, ok := room["mapLayers"]; ok {
		t.Error("rooms still have mapLayers")
	}
	if _, ok := room["layers"].(map[string]any)["additionalProperties"]; !ok {
		t.Error("room layers are not keyed by layer id")
	}
	layer := props["layers"].(map[string]any)["items"].(map[string]any)
	if got := strings.Join(strings.Fields(marshal(t, layer["properties"].(map[string]any)["kind"].(map[string]any)["enum"])), ""); got != `["tiles","image","objects"]` {
		t.Errorf("layer kind = %s", got)
	}
}
