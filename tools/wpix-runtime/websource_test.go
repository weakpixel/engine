package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/weakpixel/engine/game/scriptgame"
	"github.com/weakpixel/engine/runtime/asset/library"
)

// packedGame writes the test game with its assets packed into dir/assets and
// returns dir: the layout `wpix export` writes.
func packedGame(t *testing.T) string {
	t.Helper()
	src := copyGame(t)
	dst := t.TempDir()
	data, err := os.ReadFile(filepath.Join(src, "game.gs"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "game.gs"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := library.WritePacks(os.DirFS(filepath.Join(src, "assets")), filepath.Join(dst, "assets")); err != nil {
		t.Fatal(err)
	}
	return dst
}

// TestExportedLayout runs the game from a packed folder: no hot reload, the
// library read from packs.
func TestExportedLayout(t *testing.T) {
	dir := packedGame(t)
	l, err := exportedLayout(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !l.Exported || l.watching() {
		t.Errorf("exported layout watches: %+v", l)
	}
	var out bytes.Buffer
	p, err := newPlayer(l, scriptgame.Start{}, &out, headless, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	update(t, p, 5)
	if p.game.Title() != "Test game" {
		t.Errorf("title = %q", p.game.Title())
	}
	// A changed game.gs does not restart an exported game.
	first := p.engine
	write(t, l.GameFile, "package main\n\nfunc main() {}\n", time.Minute)
	update(t, p, 3)
	if p.engine != first {
		t.Error("an exported game reloaded game.gs")
	}

	for _, rm := range []string{"game.gs", "assets"} {
		bad := t.TempDir()
		if err := os.CopyFS(bad, os.DirFS(dir)); err != nil {
			t.Fatal(err)
		}
		os.RemoveAll(filepath.Join(bad, rm))
		if _, err := exportedLayout(bad); err == nil || !strings.Contains(err.Error(), rm) {
			t.Errorf("without %s: err = %v", rm, err)
		}
	}
}

// TestWebSource runs the game over HTTP from a packed folder, and reloads it
// when the change stream names game.gs.
func TestWebSource(t *testing.T) {
	dir := packedGame(t)
	srv := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer srv.Close()

	stream := make(chan []string, 4)
	s, err := newWebSource(srv.URL+"/", func(url string) <-chan []string {
		if !strings.HasSuffix(url, "/_weakpixel/changes") {
			t.Errorf("change stream url %q", url)
		}
		return stream
	})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	p, err := newPlayer(s, scriptgame.Start{}, &out, headless, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	update(t, p, 5)
	if p.game.Title() != "Test game" {
		t.Fatalf("title = %q", p.game.Title())
	}
	first := p.engine
	update(t, p, 2)
	if p.engine != first {
		t.Fatal("the game reloaded without a change")
	}

	good, _ := os.ReadFile(filepath.Join(dir, "game.gs"))
	os.WriteFile(filepath.Join(dir, "game.gs"), []byte(strings.Replace(string(good), "Test game", "Second", 1)), 0o644)
	stream <- []string{"game.gs"}
	deadline := time.Now().Add(2 * time.Second)
	for p.game.Title() != "Second" && time.Now().Before(deadline) {
		update(t, p, 1)
		time.Sleep(5 * time.Millisecond)
	}
	if p.game.Title() != "Second" {
		t.Fatalf("title = %q after the change event", p.game.Title())
	}
	// game.json may appear later: until then the server answers 404.
	os.WriteFile(filepath.Join(dir, "game.gs"), []byte(strings.Replace(string(good), `engine.Title("Test game")`, "", 1)), 0o644)
	os.WriteFile(filepath.Join(dir, "game.json"), []byte(`{"title": "Third"}`), 0o644)
	stream <- []string{"game.json", "game.gs"}
	deadline = time.Now().Add(2 * time.Second)
	for p.game.Title() != "Third" && time.Now().Before(deadline) {
		update(t, p, 1)
		time.Sleep(5 * time.Millisecond)
	}
	if p.game.Title() != "Third" {
		t.Fatalf("title = %q after game.json appeared", p.game.Title())
	}
	// Asset keys go on to the engine's channel.
	stream <- []string{"game.gs", "hero/hero.png"}
	select {
	case got := <-s.assetChanges():
		if len(got) != 1 || got[0] != "hero/hero.png" {
			t.Errorf("asset batch = %v", got)
		}
	case <-time.After(time.Second):
		t.Error("the asset key was not forwarded")
	}
}

func TestWebSourceWithoutDev(t *testing.T) {
	s, err := newWebSource("http://example.invalid/", nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.watching() || s.assetChanges() != nil {
		t.Error("a static page must not watch")
	}
}
