package mcpserver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGameDir resolves the editor package of a document: editor.game, else
// the nearest package main at or above the document, never above the root.
func TestGameDir(t *testing.T) {
	root := t.TempDir()
	write := func(rel, text string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("main.go", "package main\n")
	write("tools/viewer/main.go", "package main\n")
	write("tools/viewer/levels/a.world.json", "{}")
	write("game/game.go", "package game\n")
	write("game/levels/b.world.json", "{}")
	write("lib/x_test.go", "package main\n")
	write("lib/x.go", "package lib\n")
	write("lib/c.world.json", "{}")

	at := func(rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }
	tests := []struct {
		name, game, doc, want string
	}{
		{"nearest wins", "", "tools/viewer/levels/a.world.json", "tools/viewer"},
		{"walks up to the root", "", "game/levels/b.world.json", "."},
		{"test files do not count", "", "lib/c.world.json", "."},
		{"editor.game wins", at("game"), "tools/viewer/levels/a.world.json", "game"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Project{Root: root, Game: tt.game}
			got, err := p.gameDir(at(tt.doc))
			if err != nil {
				t.Fatal(err)
			}
			if want := at(tt.want); got != want {
				t.Errorf("gameDir = %s, want %s", got, want)
			}
		})
	}

	t.Run("none in the project", func(t *testing.T) {
		sub := filepath.Join(root, "game")
		p := &Project{Root: sub}
		_, err := p.gameDir(filepath.Join(sub, "levels", "b.world.json"))
		if err == nil || !strings.Contains(err.Error(), "no package main") {
			t.Errorf("err = %v, want no package main", err)
		}
	})
}
