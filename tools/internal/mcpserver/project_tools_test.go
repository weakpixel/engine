package mcpserver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectTools(t *testing.T) {
	s := newServer(t, fixture)

	t.Run("project_info", func(t *testing.T) {
		out := mustCall(t, s, "project_info", `{}`)
		if out["gameRunning"] != false || out["godError"] != nil || out["presets"].(float64) < 2 {
			t.Errorf("project_info = %v", out)
		}
		if ed := out["editor"].(map[string]any); ed["snap"] != "grid" || ed["grid"] != 8.0 || ed["prefabGrid"] != 16.0 {
			t.Errorf("editor = %v", out["editor"])
		}
	})

	t.Run("list_components", func(t *testing.T) {
		out := mustCall(t, s, "list_components", `{"group":"demo"}`)
		got, _ := json.Marshal(out["components"])
		if string(got) != `[{"doc":"Health is what a crate can take.","goType":"example.com/demo.Health","key":"demo.Health"}]` {
			t.Errorf("components = %s", got)
		}
		all := mustCall(t, s, "list_components", `{}`)["components"].([]any)
		if len(all) < 5 {
			t.Errorf("only %d components without a filter", len(all))
		}
	})

	t.Run("describe_component", func(t *testing.T) {
		out := mustCall(t, s, "describe_component", `{"key":"demo.Health"}`)
		if init, _ := json.Marshal(out["initialValue"]); string(init) != `{"HP":3,"Kind":0}` {
			t.Errorf("initialValue = %s", init)
		}
		if used, _ := json.Marshal(out["features"]); string(used) != `["demo.Breakable"]` {
			t.Errorf("features = %s", used)
		}
		enum := out["schema"].(map[string]any)["properties"].(map[string]any)["Kind"].(map[string]any)["x-enum"]
		if enum == nil {
			t.Error("schema lacks the x-enum")
		}
		_, errText := callTool(t, s, "describe_component", `{"key":"health"}`)
		mustContain(t, errText, "did you mean demo.Health")
		_, errText = callTool(t, s, "describe_component", `{"key":"demo.Nope"}`)
		mustContain(t, errText, `unknown component "demo.Nope"`)
	})

	t.Run("presets", func(t *testing.T) {
		list := mustCall(t, s, "list_presets", `{"group":"demo"}`)
		if got, _ := json.Marshal(list["presets"]); !strings.Contains(string(got), `"key":"demo.Crate"`) || !strings.Contains(string(got), `"components":["Sprite","Transform","demo.Health"]`) {
			t.Errorf("presets = %s", got)
		}
		if got, _ := json.Marshal(list["features"]); !strings.Contains(string(got), `{"components":["demo.Health"],"doc":"Breakable takes damage.","key":"demo.Breakable","label":"Breakable"}`) {
			t.Errorf("features = %s", got)
		}
	})

	t.Run("list_assets", func(t *testing.T) {
		out := mustCall(t, s, "list_assets", `{}`)
		got, _ := json.Marshal(out["assets"])
		want := `[{"key":"a/a.world.json","kind":"world"},{"key":"a/bad.world.json","kind":"world"},` +
			`{"key":"global/dot.png","kind":"texture"},{"key":"global/prefabs/crate.prefab.json","kind":"runtime/prefab"},` +
			`{"key":"global/prefabs/metal-crate.prefab.json","kind":"runtime/prefab"}]`
		if string(got) != want {
			t.Errorf("assets = %s", got)
		}
		out = mustCall(t, s, "list_assets", `{"kind":"runtime/prefab","limit":1}`)
		if out["total"] != 2.0 || out["truncated"] != true || len(out["assets"].([]any)) != 1 {
			t.Errorf("filtered = %v", out)
		}
		out = mustCall(t, s, "list_assets", `{"prefix":"a/"}`)
		if out["total"] != 2.0 {
			t.Errorf("prefix = %v", out)
		}
		_, errText := callTool(t, s, "list_assets", `{"kind":"image"}`)
		mustContain(t, errText, `"image" is not one of`)
	})

	t.Run("check_assets", func(t *testing.T) {
		out := mustCall(t, s, "check_assets", `{}`)
		if _, ok := out["findings"].([]any); !ok || out["errors"] == nil {
			t.Errorf("check_assets = %v", out)
		}
	})

	t.Run("list_documents", func(t *testing.T) {
		out := mustCall(t, s, "list_documents", `{"kind":"world"}`)
		got, _ := json.Marshal(out["documents"])
		want := `[{"kind":"world","name":"World A","objects":3,"path":"a/a.world.json","rooms":1},{"kind":"world","objects":2,"path":"a/bad.world.json","rooms":1}]`
		if string(got) != want {
			t.Errorf("documents = %s", got)
		}
	})
}

func TestProjectToolsWithoutAssetRoot(t *testing.T) {
	dir := t.TempDir()
	s := newServer(t, dir)
	for _, name := range []string{"list_assets", "check_assets", "list_documents"} {
		_, errText := callTool(t, s, name, `{}`)
		mustContain(t, errText, "set assets.root")
	}
	_, errText := callTool(t, s, "read_document", `{"path":"a.world.json"}`)
	mustContain(t, errText, "set assets.root")
}

func TestStarterVoice(t *testing.T) {
	for _, c := range []struct {
		want, key string
		starter   bool
	}{
		{"voice", "chirpy", true},
		{"voice", "talk/kip.voice.json", false},
		{"voice", "kip.voice.json", false},
		{"voice", "talk/chirpy", false},
		{"runtime/sound", "chirpy", false},
		{"dialogue", "village", false},
	} {
		if got := starterVoice(c.want, c.key); got != c.starter {
			t.Errorf("starterVoice(%q, %q) = %v, want %v", c.want, c.key, got, c.starter)
		}
	}
}

func TestListAssetsSkipsIgnored(t *testing.T) {
	dir := copyFixture(t)
	if err := os.WriteFile(filepath.Join(dir, "assets", ".assetignore"), []byte("bad.world.json\nglobal/prefabs/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := newServer(t, dir)
	out := mustCall(t, s, "list_assets", `{}`)
	got, _ := json.Marshal(out["assets"])
	want := `[{"key":"a/a.world.json","kind":"world"},{"key":"global/dot.png","kind":"texture"}]`
	if string(got) != want {
		t.Errorf("assets = %s", got)
	}
	if _, ok := scanAssets(filepath.Join(dir, "assets"))["a/bad.world.json"]; ok {
		t.Error("the change scan reports an ignored file")
	}
}
