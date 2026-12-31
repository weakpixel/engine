package layercheck

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindings(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"transition shaders", map[string]string{"game.gs": "", "assets/global/a.kage": "",
			"game.json": `{"transitions": [{"name": "a", "shader": "global/a.kage"}, {"name": "b", "shader": "global/b.kage"}]}`},
			`game.json: error: transitions: "b": no shader "global/b.kage"`},
		{"post shaders", map[string]string{"game.gs": "", "assets/global/a.kage": "",
			"game.json": `{"post": [{"name": "a", "shader": "global/a.kage"}, {"name": "g", "bloom": {}}, {"name": "b", "shader": "global/b.kage"}]}`},
			`game.json: error: post: "b": no shader "global/b.kage"`},
		{"categories in use", map[string]string{"game.gs": "package main\nfunc main() { x := collision.Category(\"gem\") }",
			"assets/global/w.world.json":  `{"format": "weakpixel.world", "version": 0, "defaultRoom": "a", "tileSize": {"x": 8, "y": 8}, "tilesets": [{"id": "t", "source": "t.tsj"}], "rooms": [{"id": "a", "position": {"x": 0, "y": 0}, "size": {"x": 8, "y": 8}, "objects": []}], "layers": [{"id": "a", "kind": "tiles", "tilesets": ["t"], "collisionCategory": "wall"}]}`,
			"assets/global/a.prefab.json": `{"objects": [{"id": "a", "components": {"Collider": {"Category": ["player"], "ReactsTo": ["wall", "gem", "default", "enemy"]}}}]}`,
			"assets/global/b.prefab.json": `{"objects": [{"id": "a", "prefab": "global/a.prefab.json", "children": {"x": {"Collider": {"Category": ["enemy"]}}}}]}`}, ""},
		{"a category nothing has", map[string]string{"game.gs": "",
			"assets/global/a.prefab.json": `{"objects": [{"id": "a", "components": {"Collider": {"Category": ["player"], "ReactsTo": ["plaier", "player"]}}}]}`},
			`global/a.prefab.json: warn: Collider.ReactsTo: no collider, tile layer, tile or script uses the collision category "plaier"`},
		{"a category of a tile", map[string]string{"game.gs": "",
			"assets/global/t.tsj": tileset(`{"name":"collisionCategory","type":"string","value":"hazard"}`), "assets/global/t.png": "",
			"assets/global/a.prefab.json": `{"objects": [{"id": "a", "components": {"Collider": {"ReactsTo": ["hazard"]}}}]}`}, ""},
		{"a wrong category of a tile", map[string]string{"game.gs": "",
			"assets/global/t.tsj": tileset(`{"name":"collisionCategory","type":"int","value":3}`), "assets/global/t.png": ""},
			`global/t.tsj: error: tile 0: property collisionCategory: want type string, not int`},
		{"a Go game may have it in code", map[string]string{"go.mod": "module x",
			"assets/global/a.prefab.json": `{"objects": [{"id": "a", "components": {"Collider": {"ReactsTo": ["enemy"]}}}]}`}, ""},
		{"old collider", map[string]string{"go.mod": "module x",
			"assets/global/a.prefab.json": `{"objects": [{"id": "a", "components": {"Collider": {"Mask": 2}}}]}`},
			`global/a.prefab.json: error: Collider.Mask is a list of names in ReactsTo now`},
		{"a number", map[string]string{"game.gs": "",
			"assets/global/a.prefab.json": `{"objects": [{"id": "a", "components": {"Collider": {"Category": 2}}}]}`},
			`global/a.prefab.json: error: Collider.Category: want a list of category names, such as ["player"]`},
		{"old tile layer", map[string]string{"go.mod": "module x",
			"assets/global/w.world.json": `{"format": "weakpixel.world", "version": 0, "defaultRoom": "a", "tileSize": {"x": 8, "y": 8}, "tilesets": [{"id": "t", "source": "t.tsj"}], "rooms": [{"id": "a", "position": {"x": 0, "y": 0}, "size": {"x": 8, "y": 8}, "objects": []}], "layers": [{"id": "a", "kind": "tiles", "tilesets": ["t"], "collisionLayer": "wall"}]}`},
			`global/w.world.json: error: layers[a].collisionLayer: the key is "collisionCategory" now`},
		{"no game.json", map[string]string{"game.gs": ""}, ""},
		{"broken game.json", map[string]string{"game.gs": "", "game.json": `{`}, ""},
		{"Go game", map[string]string{"go.mod": "module x"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			tt.files[".weakpixel.json"] = `{"assets": {"root": "assets"}}`
			tt.files["assets/global/ui.prefab.json"] = `{"objects": [{"id": "a", "components": {}}]}`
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

// tileset is a tileset whose tile 0 has the property prop.
func tileset(prop string) string {
	return `{"type":"tileset","name":"t","image":"t.png","imagewidth":8,"imageheight":8,"tilewidth":8,"tileheight":8,"columns":1,"tilecount":1,"tiles":[{"id":0,"properties":[` + prop + `]}]}`
}
