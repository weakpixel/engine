package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"

	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/editor/bridge"
	"github.com/weakpixel/engine/editor/host"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/script"
	"github.com/weakpixel/engine/runtime/script/decl"
	"github.com/weakpixel/engine/tools/wpix-editor/testdata/ext/spin"
	"github.com/weakpixel/engine/tools/wpix-editor/testdata/game/testgame"
)

// TestEditorTestGameOpens builds the editor test game natively the way an
// editor host does and checks that its world opens with every object.
func TestEditorTestGameOpens(t *testing.T) {
	g := testgame.Game(nil)
	g.Config = headless(g.Config)
	e, s, err := host.Build(g, host.Page{})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if s.Document() == nil {
		t.Fatal("the world is not open")
	}
	gametest.StepUntil(t, e, 60, "the world is applied", func() bool { return !s.Pending() })
	if got := s.IDs(); !slices.Equal(got, testgame.StartIDs) {
		t.Errorf("ids = %v, want %v", got, testgame.StartIDs)
	}
}

// headless wraps a host.Game Config so the test engine opens no audio
// device and loads assets inline.
func headless(config func(fs.FS) (game.Config, error)) func(fs.FS) (game.Config, error) {
	return func(fsys fs.FS) (game.Config, error) {
		cfg, err := config(fsys)
		cfg.NoAudio = true
		cfg.InlineAssets = true
		return cfg, err
	}
}

// TestEditorTestGameBuilds cross-builds the test game's editor build to
// WebAssembly, as a host's browser test does, and runs its
// native main, which writes the asset library to a folder.
func TestEditorTestGameBuilds(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a wasm binary")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go tool not found")
	}
	dir := t.TempDir()
	build := exec.Command("go", "build", "-tags", "editor", "-o", filepath.Join(dir, "game.wasm"), "./testdata/game")
	build.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("wasm editor build: %v\n%s", err, out)
	}
	assets := filepath.Join(dir, "assets")
	if out, err := exec.Command("go", "run", "./testdata/game", "-o", assets).CombinedOutput(); err != nil {
		t.Fatalf("go run: %v\n%s", err, out)
	}
	for _, key := range []string{testgame.World, testgame.Prefab, testgame.Script, testgame.BehaviorPrefab, "global/hero/hero.anim.json"} {
		if _, err := os.Stat(filepath.Join(assets, filepath.FromSlash(key))); err != nil {
			t.Error(err)
		}
	}
}

// TestExtensionBuilds cross-builds the test extension, a game's own
// wpix-editor (testdata/ext), to WebAssembly.
func TestExtensionBuilds(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a wasm binary")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go tool not found")
	}
	build := exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "ext.wasm"), "./testdata/ext")
	build.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("wasm build of the extension: %v\n%s", err, out)
	}
}

// spinPrefab is a prefab with the test extension's own component.
const spinPrefab = `{"name": "top", "objects": [{"id": "top", "components": {
  "Transform": {"Pos": {"X": 0, "Y": 0}, "Rot": 0, "Scale": {"X": 1, "Y": 1}},
  "Spin": {"Speed": 3}
}}]}`

// TestExtensionPrefabStage opens a prefab with the extension's component
// in the prefab stage with the extension's Prefab hook: the component is
// the game's Go type, and its edit mode system runs.
func TestExtensionPrefabStage(t *testing.T) {
	g := testgame.Game(nil)
	g.Config = headless(g.Config)
	g.Prefab = spin.Install
	var br *bridge.Bridge
	e, s, err := host.Build(g, host.Page{Stage: host.StagePrefab, Path: "global/prefabs/top.prefab.json", Connect: func(cfg editor.Config) (*bridge.Bridge, bool) {
		br = bridge.New(cfg, &recorder{})
		return br, true
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	doc, _ := json.Marshal(map[string]string{"type": "document", "text": spinPrefab})
	br.Receive(doc)
	gametest.StepUntil(t, e, 60, "the prefab is applied", func() bool { return s.Document() != nil && !s.Pending() })
	if err := s.Document().Err(); err != nil {
		t.Fatalf("prefab: %v", err)
	}
	spins := ecs.NewView1[spin.Spin](e.World())
	gametest.StepUntil(t, e, 60, "the spin system runs", func() bool {
		for _, sp := range spins.Each() {
			return sp.Turns() > 1
		}
		return false
	})
	for _, sp := range spins.Each() {
		if sp.Speed != 3 {
			t.Errorf("Speed = %v, want 3", sp.Speed)
		}
	}
}

// recorder is a bridge transport that keeps the messages of one type.
type recorder struct {
	typ  string
	msgs []map[string]any
}

func (r *recorder) Send(msg []byte) {
	var m map[string]any
	if err := json.Unmarshal(msg, &m); err == nil && m["type"] == r.typ {
		r.msgs = append(r.msgs, m)
	}
}

// TestEditorTestGameBehaviorPrefab opens the behavior prefab in a prefab
// stage, which runs no game setup, and reads its script's parameters
// through the bridge.
func TestEditorTestGameBehaviorPrefab(t *testing.T) {
	g := testgame.Game(nil)
	g.Config = headless(g.Config)
	rec := &recorder{typ: "scriptParams"}
	var br *bridge.Bridge
	e, s, err := host.Build(g, host.Page{Stage: host.StagePrefab, Path: testgame.BehaviorPrefab, Connect: func(cfg editor.Config) (*bridge.Bridge, bool) {
		br = bridge.New(cfg, rec)
		return br, true
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	text, err := fs.ReadFile(testgame.Files(), testgame.BehaviorPrefab)
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := json.Marshal(map[string]string{"type": "document", "text": string(text)})
	br.Receive(doc)
	gametest.StepUntil(t, e, 60, "the prefab is applied", func() bool { return s.Document() != nil && !s.Pending() })
	if err := s.Document().Err(); err != nil {
		t.Fatalf("prefab: %v", err)
	}
	br.Receive([]byte(`{"type":"scriptParams","path":"` + testgame.Script + `"}`))
	gametest.StepUntil(t, e, 60, "the parameters arrive", func() bool { return len(rec.msgs) > 0 })
	m := rec.msgs[0]
	if m["error"] != nil {
		t.Fatalf("scriptParams error: %v", m["error"])
	}
	props := m["schema"].(map[string]any)["properties"].(map[string]any)
	var names []string
	for n := range props {
		names = append(names, n)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"Badge", "Home", "Loop", "Mood", "Name", "Speed", "Tint"}) {
		t.Fatalf("parameters %v", names)
	}
	if refs := m["refs"].(map[string]any)["properties"].(map[string]any); refs["Leader"] == nil || len(refs) != 1 {
		t.Fatalf("entity parameters %v", refs)
	}
}

// boltGOD is the GOD file of a game whose code this build does not link:
// its component Bolt is known only by its schema.
const boltGOD = `{"version":0,"components":[{"name":"Bolt","schema":{"type":"object","properties":{
"Charge":{"type":"number","format":"float"},
"Aim":{"type":"object","properties":{"X":{"type":"number","format":"float"},"Y":{"type":"number","format":"float"}},"x-order":["X","Y"]}},
"x-order":["Charge","Aim"]}}]}`

// boltPrefab is a prefab with that component.
const boltPrefab = `{"name": "bolt", "objects": [{"id": "bolt", "components": {
  "Transform": {"Pos": {"X": 0, "Y": 0}, "Rot": 0, "Scale": {"X": 1, "Y": 1}},
  "Bolt": {"Charge": 2.5, "Aim": {"X": 1, "Y": 0}}
}}]}`

// TestPrefabStageSchemaComponent opens a prefab with a component that only
// a GOD file of the page names: by default the stage builds it from its
// schema and puts it into the world.
func TestPrefabStageSchemaComponent(t *testing.T) {
	g := testgame.Game(nil)
	g.Config = headless(g.Config)
	var br *bridge.Bridge
	page := host.Page{Stage: host.StagePrefab, Path: "global/prefabs/bolt.prefab.json", GOD: []string{boltGOD}, Connect: func(cfg editor.Config) (*bridge.Bridge, bool) {
		br = bridge.New(cfg, &recorder{})
		return br, true
	}}
	e, s, err := host.Build(g, page)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	doc, _ := json.Marshal(map[string]string{"type": "document", "text": boltPrefab})
	br.Receive(doc)
	gametest.StepUntil(t, e, 60, "the prefab is applied", func() bool { return s.Document() != nil && !s.Pending() })
	if err := s.Document().Err(); err != nil {
		t.Fatalf("prefab: %v", err)
	}
	c, ok := god.LookupComponent("", "Bolt")
	if !ok {
		t.Fatal("Bolt is not registered")
	}
	ent, ok := s.Entity("bolt")
	if !ok {
		t.Fatal("no entity bolt")
	}
	v := e.World().GetCompOrNil(ent, c.RuntimeID)
	if v == nil {
		t.Fatal("bolt has no Bolt in the world")
	}
	bolt := reflect.ValueOf(v).Elem()
	if got := bolt.FieldByName("Charge").Interface(); got != float32(2.5) {
		t.Errorf("Charge = %v, want 2.5", got)
	}
	if got := bolt.FieldByName("Aim").Interface(); got != (gfx.Vec2{X: 1}) {
		t.Errorf("Aim = %v, want a gfx.Vec2 (1, 0)", got)
	}
}

// statsGOD is the GOD file wpix gen --scripts writes for the test game's
// library.
func statsGOD(t *testing.T) string {
	t.Helper()
	f, err := decl.Parse(testgame.Library, testgame.Files()[testgame.Library].Data)
	if err != nil {
		t.Fatal(err)
	}
	var comps []god.ComponentSchema
	for _, c := range f.Components {
		comps = append(comps, c.Schema)
	}
	data, err := json.Marshal(map[string]any{"version": 0, "package": "scripts", "components": comps})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// stamina returns the Stamina of entity id of the open document, as its
// fields by name.
func stamina(t *testing.T, e *game.Engine, s *editor.Session, id string) reflect.Value {
	t.Helper()
	c, ok := god.LookupComponent("", "Stamina")
	if !ok {
		t.Fatal("Stamina is not registered")
	}
	ent, ok := s.Entity(id)
	if !ok {
		t.Fatalf("no entity %s", id)
	}
	v := e.World().GetCompOrNil(ent, c.RuntimeID)
	if v == nil {
		t.Fatalf("%s has no Stamina in the world", id)
	}
	return reflect.ValueOf(v).Elem()
}

// TestEditorTestGameLibrary opens the test game's library component in
// both stages. In the world stage the GOD file and the library both
// register Stamina and get one type: the world places it and scripts
// import the library. The prefab stage builds it from the GOD file alone,
// with its asset field a handle.
func TestEditorTestGameLibrary(t *testing.T) {
	gods := []string{statsGOD(t)}
	open := func(t *testing.T, page host.Page) (*game.Engine, *editor.Session, *recorder) {
		g := testgame.Game(nil)
		g.Config = headless(g.Config)
		rec := &recorder{typ: "error"}
		var br *bridge.Bridge
		page.GOD = gods
		page.Connect = func(cfg editor.Config) (*bridge.Bridge, bool) {
			br = bridge.New(cfg, rec)
			return br, true
		}
		e, s, err := host.Build(g, page)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { e.Close() })
		text, err := fs.ReadFile(testgame.Files(), strings.TrimSuffix(page.Path, "#track"))
		if err != nil {
			t.Fatal(err)
		}
		doc, _ := json.Marshal(map[string]string{"type": "document", "text": string(text)})
		br.Receive(doc)
		gametest.StepUntil(t, e, 60, "the document is applied", func() bool { return s.Document() != nil && !s.Pending() })
		if err := s.Document().Err(); err != nil {
			t.Fatal(err)
		}
		return e, s, rec
	}

	t.Run("world", func(t *testing.T) {
		e, s, rec := open(t, host.Page{Path: testgame.World + "#track"})
		if got := stamina(t, e, s, "runner").FieldByName("Value").Interface(); got != float32(7) {
			t.Errorf("Stamina.Value = %v, want 7 (the room's override)", got)
		}
		rt := script.Of(e.World())
		if rt == nil {
			t.Fatal("no script runtime")
		}
		prog, err := goscript.Compile("probe.gs", []byte("package probe\nimport \"global/lib/stats\"\nfunc F(e) any { return stats.Tired(e) }\n"), rt.Env())
		if err != nil {
			t.Fatalf("a script cannot import the library: %v", err)
		}
		if _, err := rt.VM().Load(prog); err != nil {
			t.Fatal(err)
		}
		if len(rec.msgs) > 0 {
			t.Fatalf("errors: %v", rec.msgs)
		}
	})

	t.Run("runtime/prefab", func(t *testing.T) {
		e, s, rec := open(t, host.Page{Stage: host.StagePrefab, Path: testgame.LibraryPrefab})
		st := stamina(t, e, s, "runner")
		if got := st.FieldByName("Value").Interface(); got != float32(3) {
			t.Errorf("Stamina.Value = %v, want 3", got)
		}
		badge := st.FieldByName("Badge")
		if badge.Kind() == reflect.String || badge.IsZero() {
			t.Errorf("Stamina.Badge = %v (%s), want a loaded sprite handle", badge, badge.Type())
		}
		if len(rec.msgs) > 0 {
			t.Fatalf("errors: %v", rec.msgs)
		}
	})
}
