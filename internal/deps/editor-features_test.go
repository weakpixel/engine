package deps

import (
	"os/exec"
	"strings"
	"testing"
)

// TestEditorFeaturesOnlyInEditorBuilds checks that only the editor host
// and the body of wpix-editor (editor/app) import editor/feature, the engine's editor
// features and presets: they are editor data, so a game's own build (which
// links game, not editor/host) carries none of them.
func TestEditorFeaturesOnlyInEditorBuilds(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go tool not found")
	}
	const feature = root + "editor/feature"
	allowed := map[string]bool{root + "editor/host": true, root + "editor/app": true}
	for _, env := range [][]string{nil, {"GOOS=js", "GOARCH=wasm"}} {
		cmd := exec.Command("go", "list", "-f", "{{.ImportPath}} {{join .Imports \" \"}}", "../../...")
		cmd.Env = append(cmd.Environ(), env...)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list: %v", err)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			fields := strings.Fields(line)
			if len(fields) == 0 || allowed[fields[0]] {
				continue
			}
			for _, imp := range fields[1:] {
				if imp == feature {
					t.Errorf("%s imports %s: only editor/host and editor/app may", fields[0], feature)
				}
			}
		}
	}
	for _, pkg := range []string{root + "game", root + "render", root + "runtime/god"} {
		for _, dep := range listDeps(t, pkg) {
			if dep == feature {
				t.Errorf("%s links %s", pkg, feature)
			}
		}
	}
	host := listDeps(t, root+"editor/host")
	if !contains(host, feature) {
		t.Errorf("editor/host does not link %s: a game's editor build would know no feature", feature)
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
