//go:build editor

package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/editor/bridge"
	"github.com/weakpixel/engine/editor/host"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/game/scriptgame"
)

// TestScriptErrorsReachHost: an object script that fails in every tick of
// Play sends its error to the host, once per Play.
func TestScriptErrorsReachHost(t *testing.T) {
	l, err := findLayout(copyGame(t))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"start/broken.gs": "package behavior\n\nfunc Update(self, dt) {\n\tself.Label.Text = \"x\"\n}\n",
		"start/start.world.json": `{"format":"weakpixel.world","version":0,"defaultRoom":"start","tileSize":{"x":16,"y":16},
			"tilesets":[],"layers":[{"id":"actors","kind":"objects"}],
			"rooms":[{"id":"start","position":{"x":0,"y":0},"size":{"x":160,"y":96},"objects":[
				{"id":"box","layer":"actors","components":{"Transform":{},"Script":{"File":"start/broken.gs"}}}]}]}`,
	}
	for key, text := range files {
		if err := os.WriteFile(filepath.Join(l.Assets, key), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	src := scriptgame.Source{Name: scriptgame.GameFile, Text: []byte("package main\n\nfunc main() {\n\tengine.StartWorld(\"start/start.world.json\", \"start\", \"\")\n}\n")}
	g, err := hostGame(src, func() (fs.FS, error) { return os.DirFS(l.Assets), nil }, headless)
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	var b *bridge.Bridge
	e, s, err := host.Build(g, host.Page{Connect: func(cfg editor.Config) (*bridge.Bridge, bool) {
		b = bridge.New(cfg, rec)
		return b, true
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	open, _ := json.Marshal(map[string]string{"type": "open", "path": "start/start.world.json#start", "text": files["start/start.world.json"]})
	b.Receive(open)
	gametest.Step(t, e, 5)
	for play := 1; play <= 2; play++ {
		s.Play()
		gametest.Step(t, e, 20)
		s.Stop()
		gametest.Step(t, e, 5)
		n := 0
		for _, m := range rec.msgs {
			if strings.Contains(m, `"type":"error"`) && strings.Contains(m, "start/broken.gs:4:") {
				n++
			}
		}
		if n != play {
			t.Errorf("%d error messages after %d Plays, want one for each:\n%s", n, play, strings.Join(rec.msgs, "\n"))
		}
	}
}
