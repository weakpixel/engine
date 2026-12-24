package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/scriptgame"
)

// copyGame copies the scriptgame test game into a new folder.
func copyGame(t *testing.T) string {
	t.Helper()
	src := filepath.Join("..", "..", "scriptgame", "testdata", "game")
	dst := t.TempDir()
	err := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		if info.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func headless(cfg game.Config) game.Config {
	cfg, _ = gametest.Config(cfg)
	return cfg
}

// write replaces game.gs and moves its modification time forward, so the
// change shows even on a file system with coarse timestamps.
func write(t *testing.T, path, text string, offset time.Duration) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Now().Add(offset)
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
}

func update(t *testing.T, p *player, n int) {
	t.Helper()
	for range n {
		if err := p.Update(); err != nil {
			t.Fatal(err)
		}
	}
}

// TestPlayerRestart checks that a changed game.gs swaps the engine, that a
// broken one prints its errors and keeps the old game, and that the next good
// one restarts again.
func TestPlayerRestart(t *testing.T) {
	dir := copyGame(t)
	l, err := findLayout(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	p, err := newPlayer(l, scriptgame.Start{}, &out, headless, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	update(t, p, 5)
	first := p.engine
	if p.game.Title() != "Test game" {
		t.Fatalf("title = %q", p.game.Title())
	}

	good, _ := os.ReadFile(l.GameFile)
	write(t, l.GameFile, strings.Replace(string(good), "Test game", "Second", 1), time.Minute)
	update(t, p, 2)
	if p.engine == first || p.game.Title() != "Second" {
		t.Fatalf("no restart: title %q, same engine %v", p.game.Title(), p.engine == first)
	}
	second := p.engine

	write(t, l.GameFile, "package main\n\nfunc main() {\n\tengine.Nope()\n}\n", 2*time.Minute)
	update(t, p, 3)
	if p.engine != second || p.game.Title() != "Second" {
		t.Fatal("a broken game.gs replaced the running game")
	}
	if n := strings.Count(out.String(), "not reloaded"); n != 1 || !strings.Contains(out.String(), "game.gs:4:") {
		t.Errorf("output should report the error once with its position (%d):\n%s", n, out.String())
	}

	write(t, l.GameFile, strings.Replace(string(good), "Test game", "Third", 1), 3*time.Minute)
	update(t, p, 2)
	if p.game.Title() != "Third" {
		t.Errorf("title = %q after the fix", p.game.Title())
	}
}

func TestNewPlayerErrors(t *testing.T) {
	dir := copyGame(t)
	l, err := findLayout(dir)
	if err != nil {
		t.Fatal(err)
	}
	write(t, l.GameFile, "package main\n\nfunc main() {}\n", 0)
	if _, err := newPlayer(l, scriptgame.Start{}, &bytes.Buffer{}, headless, 0); err == nil || !strings.Contains(err.Error(), "engine.Start") {
		t.Errorf("err = %v, want a missing Start", err)
	}
}

func TestFindLayout(t *testing.T) {
	dir := copyGame(t)
	if _, err := findLayout(filepath.Join(dir, "assets")); err == nil {
		t.Error("a folder without game.gs should fail")
	}
	l, err := findLayout(dir)
	if err != nil || l.Assets != filepath.Join(dir, "assets") {
		t.Fatalf("layout = %+v, %v", l, err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".weakpixel.json"), []byte(`{"assets": {"root": "data"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := findLayout(dir); err == nil {
		t.Error("a missing asset root should fail")
	}
	if err := os.Rename(filepath.Join(dir, "assets"), filepath.Join(dir, "data")); err != nil {
		t.Fatal(err)
	}
	if l, err := findLayout(dir); err != nil || l.Assets != filepath.Join(dir, "data") {
		t.Errorf("layout = %+v, %v", l, err)
	}
}
