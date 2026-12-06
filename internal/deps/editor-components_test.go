package deps

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

// TestPrefabEditorLinksEngineComponents checks that the js/wasm build of
// wpix-editor, which runs the prefab stage without the game's code, links
// every engine package that has Game Object components or objects: each
// package a file in godspecs/ names. A package left out would make its
// components unknown in the prefab editor unless a game's GOD file repeats
// them (doc/design/editor.md).
func TestPrefabEditorLinksEngineComponents(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go tool not found")
	}
	files, err := filepath.Glob("../../godspecs/*.god.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no GOD files in godspecs: %v", err)
	}
	deps := listDepsEnv(t, root+"tools/wpix-editor", "GOOS=js", "GOARCH=wasm")
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var spec struct {
			Package string `json:"package"`
		}
		if err := json.Unmarshal(data, &spec); err != nil || spec.Package == "" {
			t.Fatalf("%s: no package: %v", file, err)
		}
		if !slices.Contains(deps, spec.Package) {
			t.Errorf("the js/wasm wpix-editor does not link %s (%s): add a blank import to tools/wpix-editor/main_js.go", spec.Package, filepath.Base(file))
		}
	}
}
