//go:build editor

package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/editor/bridge"
	"github.com/weakpixel/engine/editor/host"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
)

// TestHostDoesNotStart checks that the editor host runs Setup but not Start:
// the open world is the editor's file, and the first room of game.gs does
// not spawn next to it.
func TestHostDoesNotStart(t *testing.T) {
	l, err := findLayout(copyGame(t))
	if err != nil {
		t.Fatal(err)
	}
	src, _, err := l.readGame()
	if err != nil {
		t.Fatal(err)
	}
	g, err := hostGame(src, func() (fs.FS, error) { return os.DirFS(l.Assets), nil }, headless)
	if err != nil {
		t.Fatal(err)
	}
	if g.World != "start/start.world.json#start" {
		t.Errorf("World = %q", g.World)
	}
	e, s, err := host.Build(g, host.Page{})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if s.Document() == nil {
		t.Fatal("the editor did not open the world")
	}
	gametest.Step(t, e, 5)
	s.Play()
	gametest.Step(t, e, 40)
	n := 0
	for range ecs.NewView1[gfx.Transform](e.World()).Each() {
		n++
	}
	hero, _ := s.Entity("hero")
	x := ecs.GetComp[gfx.Transform](e.World(), hero).Pos.X
	// The room has a hero and a spawn point. Setup ran (the mover system
	// walked the hero) and Start did not (the room director would spawn the
	// first room a second time).
	if n != 2 || x < 3 {
		t.Errorf("%d entities, hero at x=%v; want the room's 2 and a hero that walked", n, x)
	}
}

// recorder is a bridge transport that keeps the messages the game sends.
type recorder struct{ msgs []string }

func (r *recorder) Send(b []byte) { r.msgs = append(r.msgs, string(b)) }

// TestLoadHostGame checks the browser path: the game comes from text, and a
// text that does not load names the file and position of every problem.
func TestLoadHostGame(t *testing.T) {
	good, err := os.ReadFile(filepath.Join("..", "..", "game/scriptgame", "testdata", "game", "game.gs"))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name         string
		text, config string
		want         string // substring of the error; "" for none
	}{
		{"good", string(good), "", ""},
		{"good with game.json", string(good), `{"input": {"players": 2}}`, ""},
		{"empty", "", "", "passed no game.gs"},
		{"syntax", "package main\n\nfunc main() {\n\tx := \n}\n", "", "game.gs:"},
		{"no main", "package main\n", "", "needs a func main"},
		{"broken game.json", string(good), `{"titel": "A"}`, `game.json:1:2: unknown key "titel"`},
		{"set twice", string(good), `{"tps": 60}`, `game.json:1:2 sets "tps" too`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := loadHostGame(tt.text, tt.config)
			switch {
			case tt.want == "" && err != nil:
				t.Fatalf("error: %v", err)
			case tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)):
				t.Fatalf("error = %v, want one with %q", err, tt.want)
			}
		})
	}
}

// TestLivePagePostEffects changes the post effects of a page that runs: the
// game takes the new list, a bad one is an error that changes nothing, and the
// world stays open.
func TestLivePagePostEffects(t *testing.T) {
	l, err := findLayout(copyGame(t))
	if err != nil {
		t.Fatal(err)
	}
	src, _, err := l.readGame()
	if err != nil {
		t.Fatal(err)
	}
	g, err := hostGame(src, func() (fs.FS, error) { return os.DirFS(l.Assets), nil }, headless)
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	var b *bridge.Bridge
	e, s, err := host.Build(g, livePage(scriptPage(host.Page{Connect: func(cfg editor.Config) (*bridge.Bridge, bool) {
		b = bridge.New(cfg, rec)
		return b, true
	}})))
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	gametest.Step(t, e, 5)
	if !strings.Contains(strings.Join(rec.msgs, "\n"), `"`+bridge.CapPostLive+`"`) {
		t.Fatalf("ready lacks %s", bridge.CapPostLive)
	}
	world, err := os.ReadFile(filepath.Join(l.Assets, "start", "start.world.json"))
	if err != nil {
		t.Fatal(err)
	}
	open, _ := json.Marshal(map[string]string{"type": "open", "path": "start/start.world.json#start", "text": string(world)})
	b.Receive(open)
	gametest.Step(t, e, 2)
	s.Play()
	gametest.Step(t, e, 5) // Play spawns the room again
	hero, ok := s.Entity("hero")
	if !ok {
		t.Fatalf("the world did not open: %q", rec.msgs)
	}

	send := func(list string) {
		t.Helper()
		rec.msgs = nil
		b.Receive([]byte(`{"type":"postEffects","effects":` + list + `}`))
		for i := 0; i < 200 && (i < 2 || e.PostPending()); i++ {
			gametest.Step(t, e, 1)
		}
	}
	errorsSent := func() (out []string) {
		for _, m := range rec.msgs {
			if strings.Contains(m, `"type":"error"`) {
				out = append(out, m)
			}
		}
		return out
	}
	send(`[{"name": "tint", "shader": "global/shaders/tint.kage"}, {"name": "glow", "bloom": {"strength": 2}}]`)
	if got := e.PostEffects(); len(got) != 2 || got[0].Name != "tint" || got[1].Bloom.Strength != 2 || !e.HasPost("glow") || e.PostPending() {
		t.Fatalf("effects %+v, pending %v; errors %v", got, e.PostPending(), errorsSent())
	}
	send(`[{"name": "tint", "shader": "tint.png"}, {"name": "tint", "bloom": {}}]`)
	if got := errorsSent(); len(got) != 1 || !strings.Contains(got[0], "bridge: postEffects: ") || !strings.Contains(got[0], "tint.png") || !strings.Contains(got[0], "listed twice") {
		t.Errorf("a bad list answered %v", got)
	}
	if got := e.PostEffects(); len(got) != 2 || got[1].Name != "glow" {
		t.Errorf("a bad list changed the effects: %+v", got)
	}
	send(`[]`)
	if got := e.PostEffects(); len(got) != 0 || len(errorsSent()) != 0 {
		t.Errorf("after [] %+v, errors %v", got, errorsSent())
	}
	if now, ok := s.Entity("hero"); !ok || now != hero || !e.World().IsAlive(hero) || !s.Playing() {
		t.Errorf("the world was spawned again: hero %v, was %v, found %v", now, hero, ok)
	}
}

// TestFailedPageReportsErrors checks that a game.gs that fails to load shows
// no game and sends each of its errors to the host after "ready".
func TestFailedPageReportsErrors(t *testing.T) {
	_, err := loadHostGame("package main\n\nfunc main() {\n\tx := \n\ty := +\n}\n", "")
	if err == nil {
		t.Fatal("a broken game.gs loaded")
	}
	rec := &recorder{}
	var b *bridge.Bridge
	g, page := failedPage(scriptPage(host.Page{Headless: true, Connect: func(cfg editor.Config) (*bridge.Bridge, bool) {
		b = bridge.New(cfg, rec)
		return b, true
	}}), err)
	e, s, buildErr := host.Build(g, page)
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	defer e.Close()
	if s.Document() != nil {
		t.Error("a failed game.gs opened a world")
	}
	gametest.Step(t, e, 3)
	ready, errs := -1, 0
	for i, m := range rec.msgs {
		switch {
		case strings.Contains(m, `"type":"ready"`):
			ready = i
		case strings.Contains(m, `"type":"error"`) && strings.Contains(m, "game.gs:"):
			errs++
			if ready < 0 {
				t.Errorf("error %q before ready", m)
			}
		}
	}
	for _, name := range []string{bridge.CapGameScript, bridge.CapGameConfig, bridge.CapGameRunWorld} {
		if !strings.Contains(strings.Join(rec.msgs, "\n"), `"`+name+`"`) {
			t.Errorf("ready lacks the %s capability", name)
		}
	}
	if strings.Contains(strings.Join(rec.msgs, "\n"), bridge.CapPostLive) {
		t.Errorf("a failed page has %s, but only a new page can repair it", bridge.CapPostLive)
	}
	// The host opens the user's world on every page: that must fail with a
	// message, not end the program.
	world := string(worldfile.New("A", worldfile.Point{X: 16, Y: 16}))
	open, _ := json.Marshal(map[string]string{"type": "open", "path": "a.world.json", "text": world})
	b.Receive(open)
	gametest.Step(t, e, 1)
	if last := rec.msgs[len(rec.msgs)-1]; !strings.Contains(last, "cannot open world a.world.json") {
		t.Errorf("opening a world answered %q", last)
	}
	if ready < 0 || errs == 0 {
		t.Errorf("ready at %d, %d errors in %q", ready, errs, rec.msgs)
	}
}
