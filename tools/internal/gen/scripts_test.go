package gen

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/weakpixel/engine/runtime/god"
)

// scriptProject writes a project with god.specs "specs", asset root
// "assets" and the given files under the root, and returns its directory.
func scriptProject(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, content string) {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".weakpixel.json", `{"assets": {"root": "assets"}, "god": {"specs": "specs"}}`)
	for rel, content := range files {
		write("assets/"+rel, content)
	}
	return dir
}

func TestRunScripts(t *testing.T) {
	dir := scriptProject(t, map[string]string{
		"global/lib/combat/combat.gs":   "package combat\n\n// Health is health.\n// +game:component\ntype Health struct { Current int }\n\nfunc Damage(e) {}\n",
		"global/lib/combat/armor.gs":    "package combat\n\n// +game:component:group=gear\ntype Armor struct { Value float32 }\n",
		"forest/lib/loot/loot.gs":       "package loot\n\n// +game:component\ntype Loot struct { Drop Prefab }\n",
		"global/lib/session/session.gs": "package session\n\n// Session is one play-through.\n// +game:resource\ntype Session struct {\n// +game:default=3\nLives int }\n",
		"lib/util/util.gs":              "package util\n\nfunc Clamp(x) { return x }\n",
		"global/lib/combat/x_test.gs":   "package combat\n\n// +game:component\ntype InTest struct { X int }\n",
		"forest/golem.gs":               "package behavior\n\n// +game:component\ntype NotRead struct { X int }\n",
	})
	if err := RunScripts(dir); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "specs", "scripts.god.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Generator, Package string
		Components         []god.ComponentSchema
		Resources          []god.ComponentSchema
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, c := range f.Components {
		keys = append(keys, c.Key())
	}
	if got := strings.Join(keys, " "); f.Package != "scripts" || f.Generator != godGenerator || got != "Health Loot gear.Armor" {
		t.Fatalf("package %q generator %q components %q", f.Package, f.Generator, got)
	}

	if len(f.Resources) != 1 || f.Resources[0].Key() != "Session" || f.Resources[0].Doc != "Session is one play-through." {
		t.Fatalf("resources %+v, want Session", f.Resources)
	}

	// Without components and resources the file goes away.
	for _, rel := range []string{"global/lib/combat/combat.gs", "global/lib/combat/armor.gs", "forest/lib/loot/loot.gs", "global/lib/session/session.gs"} {
		if err := os.WriteFile(filepath.Join(dir, "assets", filepath.FromSlash(rel)), []byte("package "+filepath.Base(filepath.Dir(rel))+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := RunScripts(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("scripts.god.json still exists: %v", err)
	}
}

func TestRunScriptsErrors(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"wrong package", map[string]string{"global/lib/combat/a.gs": "package fight\n"},
			[]string{"global/lib/combat/a.gs: package fight: a file of library combat starts with package combat"}},
		{"duplicate key", map[string]string{
			"global/lib/a/a.gs": "package a\n// +game:component\ntype Health struct{}\n",
			"forest/lib/b/b.gs": "package b\n// +game:component\ntype Health struct{}\n",
		}, []string{"global/lib/a/a.gs: component Health is also declared in forest/lib/b/b.gs"}},
		{"duplicate resource", map[string]string{
			"global/lib/a/a.gs": "package a\n// +game:resource\ntype Score struct{}\n// +game:component\ntype Hero struct{}\n",
			"forest/lib/b/b.gs": "package b\n// +game:resource\ntype Score struct{}\n// +game:resource\ntype Hero struct{}\n",
		}, []string{"global/lib/a/a.gs: resource Score is also declared in forest/lib/b/b.gs"}},
		{"every file", map[string]string{
			"global/lib/a/a.gs": "package a\n// +game:component\ntype A struct { X any }\n",
			"global/lib/b/b.gs": "package b\n// +game:component\ntype B struct { Y list }\n",
		}, []string{"global/lib/a/a.gs:3:", "A.X: any", "global/lib/b/b.gs:3:", "B.Y: list"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := RunScripts(scriptProject(t, tt.files))
			for _, want := range tt.want {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("error = %v, want %q", err, want)
				}
			}
		})
	}
	t.Run("no asset root", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ".weakpixel.json"), []byte(`{}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := RunScripts(dir); err == nil || !strings.Contains(err.Error(), "set assets.root") {
			t.Fatalf("error = %v", err)
		}
	})
}

// TestRunScriptsOnlyResources: a project whose libraries declare resources
// but no component still gets the file, with an empty component list.
func TestRunScriptsOnlyResources(t *testing.T) {
	dir := scriptProject(t, map[string]string{"lib/a/a.gs": "package a\n// +game:resource\ntype Score struct { N int }\n"})
	if err := RunScripts(dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "specs", "scripts.god.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"components": []`, `"resources": [`, `"name": "Score"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("the file lacks %s:\n%s", want, data)
		}
	}
}
