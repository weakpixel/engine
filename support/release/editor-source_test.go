package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEditorFromSource builds the editor files of this checkout and checks
// that each folder has what the editor's page loads.
func TestEditorFromSource(t *testing.T) {
	if testing.Short() {
		t.Skip("builds two wasm modules")
	}
	level, tools, err := EditorFromSource("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{level, tools} {
		for _, name := range EditorFiles {
			if info, err := os.Stat(filepath.Join(dir, name)); err != nil || info.Size() == 0 {
				t.Errorf("%s/%s: %v", dir, name, err)
			}
		}
	}
	if !strings.HasSuffix(filepath.ToSlash(level), "build/editor-source/editor-level") {
		t.Errorf("level dir = %s", level)
	}
}

func TestEditorFromSourceNoCheckout(t *testing.T) {
	if _, _, err := EditorFromSource(t.TempDir()); err == nil || !strings.Contains(err.Error(), EnvEngineDir) {
		t.Fatalf("error = %v", err)
	}
}
