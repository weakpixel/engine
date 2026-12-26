package layercheck

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindings(t *testing.T) {
	prefab := `{"layer": "menus", "objects": [{"id": "a", "components": {}}]}`
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"listed", map[string]string{"game.gs": "", "game.json": `{"screenLayers": [{"id": "menus"}]}`}, ""},
		{"not listed", map[string]string{"game.gs": "", "game.json": `{"screenLayers": [{"id": "map"}]}`},
			`global/ui.prefab.json: error: layer: game.json has no screen layer "menus"`},
		{"transition shaders", map[string]string{"game.gs": "", "assets/global/a.kage": "",
			"game.json": `{"screenLayers": [{"id": "menus"}], "transitions": [{"name": "a", "shader": "global/a.kage"}, {"name": "b", "shader": "global/b.kage"}]}`},
			`game.json: error: transitions: "b": no shader "global/b.kage"`},
		{"post shaders", map[string]string{"game.gs": "", "assets/global/a.kage": "",
			"game.json": `{"screenLayers": [{"id": "menus"}], "post": [{"name": "a", "shader": "global/a.kage"}, {"name": "g", "bloom": {}}, {"name": "b", "shader": "global/b.kage"}]}`},
			`game.json: error: post: "b": no shader "global/b.kage"`},
		{"collision layers", map[string]string{"game.gs": "",
			"game.json":                  `{"screenLayers": [{"id": "menus"}], "collisionLayers": [{"name": "wall", "layer": 4}]}`,
			"assets/global/w.world.json": `{"format": "weakpixel.world", "version": 0, "defaultRoom": "a", "tileSize": {"x": 8, "y": 8}, "tilesets": [{"id": "t", "source": "t.tsj"}], "rooms": [{"id": "a", "position": {"x": 0, "y": 0}, "size": {"x": 8, "y": 8}, "objects": []}], "layers": [{"id": "a", "kind": "tiles", "tilesets": ["t"], "collisionLayer": "wall"}, {"id": "b", "kind": "tiles", "tilesets": ["t"], "collisionLayer": "walls"}]}`},
			`global/w.world.json: error: layers[b].collisionLayer: game.json has no collision layer "walls"`},
		{"no game.json", map[string]string{"game.gs": ""}, `global/ui.prefab.json: error: layer: game.json has no screen layer "menus"`},
		{"broken game.json", map[string]string{"game.gs": "", "game.json": `{`}, ""},
		{"Go game", map[string]string{"go.mod": "module x"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			tt.files[".weakpixel.json"] = `{"assets": {"root": "assets"}}`
			tt.files["assets/global/ui.prefab.json"] = prefab
			for name, text := range tt.files {
				p := filepath.Join(dir, name)
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			got, err := Findings(filepath.Join(dir, "assets"))
			if err != nil {
				t.Fatal(err)
			}
			text := ""
			for _, f := range got {
				text += f.String()
			}
			if text != tt.want {
				t.Errorf("findings %q, want %q", text, tt.want)
			}
		})
	}
}
