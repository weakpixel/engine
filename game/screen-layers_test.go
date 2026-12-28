package game

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/hierarchy"
	"github.com/weakpixel/engine/runtime/prefab"
	"github.com/weakpixel/engine/runtime/worldmap"
	"github.com/weakpixel/engine/formats/worldfile"
)

const menuPrefab = `{"layer": "menus", "objects": [
	{"id": "panel", "components": {"Transform": {}, "Sprite": {"Layer": 2}}},
	{"id": "text", "components": {"Transform": {}, "Label": {"Text": "a"}, "Parent": {"Entity": "panel", "Local": {"LayerOffset": 1}}}},
	{"id": "free", "components": {"Transform": {}, "Sprite": {"Layer": 5}, "Parent": {"Entity": "panel", "Local": {"LayerMode": 1}}}}]}`

func screenLayerEngine(t *testing.T, change func(*Config)) *Engine {
	t.Helper()
	cfg := Config{
		NoAudio: true, InlineAssets: true, OnAssetError: func(error) {},
		FS: fstest.MapFS{
			"menu.prefab.json":    {Data: []byte(menuPrefab)},
			"variant.prefab.json": {Data: []byte(`{"objects": [{"runtime/prefab": "menu.prefab.json"}]}`)},
			"moved.prefab.json":   {Data: []byte(`{"layer": "map", "objects": [{"runtime/prefab": "menu.prefab.json"}]}`)},
			"nested.prefab.json": {Data: []byte(`{"objects": [{"id": "root", "components": {"Transform": {}, "Sprite": {"Layer": 3}}},
				{"id": "m", "runtime/prefab": "menu.prefab.json", "components": {"Parent": {"Entity": "root", "Local": {"LayerMode": 1}}}}]}`)},
			"unknown.prefab.json": {Data: []byte(`{"layer": "nope", "objects": [{"components": {"Sprite": {}}}]}`)},
			"high.prefab.json":    {Data: []byte(`{"layer": "menus", "objects": [{"components": {"Sprite": {"Layer": 100}}}]}`)},
		},
		ScreenLayers: []worldmap.ScreenLayer{{ID: "map"}, {ID: "menus", Effect: &worldfile.Effect{Params: [4]float32{1}}}},
	}
	if change != nil {
		change(&cfg)
	}
	e := New(cfg)
	t.Cleanup(e.Close)
	return e
}

func mustPrefab(t *testing.T, e *Engine, key string) *prefab.Prefab {
	t.Helper()
	h, err := prefab.LoadSync(e.Assets().Global(), key)
	if err != nil {
		t.Fatal(err)
	}
	return prefab.StoreOf(e.Assets()).Get(h)
}

// TestPrefabLayer: every way to spawn a prefab puts it on its screen layer;
// children that follow their parent do so there too.
func TestPrefabLayer(t *testing.T) {
	tests := []struct {
		name, key string
		overrides []any
		panel     int16
	}{
		{"own", "menu.prefab.json", nil, 10102},
		{"override is moved too", "menu.prefab.json", []any{gfx.Sprite{Layer: 9}}, 10109},
		{"override outside the band stays", "menu.prefab.json", []any{gfx.Sprite{Layer: -4}}, -4},
		{"the base's", "variant.prefab.json", nil, 10102},
		{"own over the base's", "moved.prefab.json", nil, 10002},
		{"a nested one's is ignored", "nested.prefab.json", nil, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := screenLayerEngine(t, nil)
			p := mustPrefab(t, e, tt.key)
			reserved := e.World().ReserveEntity()
			p.SpawnReserved(reserved, tt.overrides...)
			for _, en := range []ecs.Entity{p.Spawn(tt.overrides...), p.SpawnAll(nil, tt.overrides...)[0], reserved} {
				if got := spriteLayer(e, en); got != tt.panel {
					t.Errorf("root on layer %d, want %d", got, tt.panel)
				}
			}
		})
	}
	e := screenLayerEngine(t, nil)
	all := mustPrefab(t, e, "menu.prefab.json").SpawnAll(nil)
	e.Update()
	if got := ecs.GetComp[gfx.Label](e.World(), all[1]).Layer; got != 10103 {
		t.Errorf("the child is on layer %d, want its parent's + 1 = 10103", got)
	}
	if got := spriteLayer(e, all[2]); got != 10105 || !ecs.HasComp[hierarchy.Parent](e.World(), all[2]) {
		t.Errorf("the absolute child is on layer %d, want 10105", got)
	}
}

func TestPrefabLayerErrors(t *testing.T) {
	tests := []struct{ key, want string }{
		{"unknown.prefab.json", `the game has no screen layer "nope"`},
		{"high.prefab.json", "Sprite.Layer 100 is outside 0..99"},
	}
	for _, tt := range tests {
		e := screenLayerEngine(t, nil)
		if _, err := prefab.LoadSync(e.Assets().Global(), tt.key); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: error %v, want %q", tt.key, err, tt.want)
		}
		e = screenLayerEngine(t, func(c *Config) { c.UnknownScreenLayers = true })
		if _, err := prefab.LoadSync(e.Assets().Global(), tt.key); err != nil {
			t.Errorf("%s with UnknownScreenLayers: %v", tt.key, err)
		}
	}
}

func TestScreenLayerCalls(t *testing.T) {
	e := screenLayerEngine(t, nil)
	if got := e.ScreenLayers().Base("menus"); got != 10100 {
		t.Errorf("Base(menus) = %d", got)
	}
	g, ok := e.ScreenLayerGroup("menus")
	if !ok {
		t.Fatal("menus has no group")
	}
	o := e.Groups().Options(g)
	o.Params[0] = 7
	if n := testing.AllocsPerRun(50, func() { e.Groups().Set(g, o) }); n != 0 {
		t.Errorf("changing an effect: %v allocs", n)
	}
	e.SetScreenLayerVisible("map", false)
	if e.ScreenLayerVisible("map") || !e.ScreenLayerVisible("menus") || e.ScreenLayerVisible("nope") {
		t.Error("visibility is wrong")
	}
	e.ResetScreenLayers()
	if !e.ScreenLayerVisible("map") || e.Groups().Options(g).Params[0] != 1 {
		t.Error("the reset did not take the changes back")
	}
	mustPanic(t, `game: SetScreenLayerVisible: unknown layer "nope"`, func() { e.SetScreenLayerVisible("nope", true) })
	mustPanic(t, "game: Config.ScreenLayers: screen layer 0: the id is missing", func() { New(Config{NoAudio: true, ScreenLayers: []worldmap.ScreenLayer{{}}}) })
}
