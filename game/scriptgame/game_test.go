package scriptgame

import (
	"os"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/script"
)

// loadTestGame loads testdata/game/game.gs.
func loadTestGame(t *testing.T) *Game {
	t.Helper()
	src, err := os.ReadFile("testdata/game/game.gs")
	if err != nil {
		t.Fatal(err)
	}
	g, err := loadText(src)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestLoad(t *testing.T) {
	g := loadTestGame(t)
	if g.Title() != "Test game" {
		t.Errorf("Title = %q", g.Title())
	}
	if w, h := g.WindowSize(); w != 960 || h != 540 {
		t.Errorf("WindowSize = %dx%d", w, h)
	}
	if world, _ := g.FirstWorld(); world != "start/start.world.json" {
		t.Errorf("FirstWorld = %q", world)
	}
	if !g.UseStartup() {
		t.Error("the startup screen is on by default")
	}
}

func TestConfig(t *testing.T) {
	g := loadTestGame(t)
	cfg, err := g.Config(game.Config{Workers: 3}, os.DirFS("testdata/game/assets"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 160 || cfg.Height != 90 || !cfg.IntegerScale || cfg.TPS != 30 {
		t.Errorf("screen settings: %dx%d integer %v tps %d", cfg.Width, cfg.Height, cfg.IntegerScale, cfg.TPS)
	}
	if cfg.Camera.PixelSnap || !cfg.Camera.PixelSnapZoomed {
		t.Error("engine.PixelSnap(\"zoomed\") did not reach the camera")
	}
	if cfg.Workers != 3 {
		t.Errorf("Workers = %d: Config changed a field of the caller", cfg.Workers)
	}
	if cfg.Library == nil {
		t.Error("no asset library")
	}
	if cfg.Input.Bindings != "global/input/player.bindings.json" {
		t.Errorf("Bindings = %q", cfg.Input.Bindings)
	}
	a := cfg.Input.Actions
	if a == nil || !a.Frozen() || a.Len() != 2 {
		t.Fatalf("actions = %v", a)
	}
	for _, name := range []string{"move", "pause"} {
		if _, ok := a.Lookup(name); !ok {
			t.Errorf("no action %q", name)
		}
	}
	if r, g, b, _ := cfg.Background.RGBA(); r>>8 != 20 || g>>8 != 18 || b>>8 != 26 {
		t.Errorf("Background = %v", cfg.Background)
	}
	// A second call makes its own table, so two engines share nothing.
	cfg2, _ := g.Config(game.Config{}, os.DirFS("testdata/game/assets"))
	if cfg2.Input.Actions == a {
		t.Error("two Configs share one action table")
	}
}

func TestActionsFromBindingsFile(t *testing.T) {
	g, err := loadText([]byte(`package main

func main() {
	engine.Bindings("global/input/player.bindings.json")
	engine.StartWorld("start/start.world.json", "", "entry")
}
`))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := g.Config(game.Config{}, os.DirFS("testdata/game/assets"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ = gametest.Config(cfg)
	e := game.New(cfg)
	defer e.Close()
	actions := e.Input().Actions()
	if !actions.Frozen() || actions.Len() != 2 {
		t.Fatalf("actions = %#v", actions)
	}
	for _, name := range []string{"move", "pause"} {
		if _, ok := actions.Lookup(name); !ok {
			t.Errorf("no action %q", name)
		}
	}
}

// TestScriptGame runs the whole game: its physics, a system that walks the
// hero and pushes the pause scene, and the scene's own system.
func TestScriptGame(t *testing.T) {
	g := loadTestGame(t)
	var out strings.Builder
	var errs []error
	cfg, err := g.Config(game.Config{}, os.DirFS("testdata/game/assets"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ = gametest.Config(cfg)
	e := game.New(cfg)
	t.Cleanup(e.Close)
	g.Setup(e, script.Config{Output: &out, OnError: func(err error) { errs = append(errs, err) }})
	g.Start(e)

	gametest.StepUntil(t, e, 60, "the pause scene runs", func() bool { return strings.Contains(out.String(), "pause tick 2") })
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if !strings.Contains(out.String(), "pause opened") || strings.Count(out.String(), "pause opened") != 1 {
		t.Errorf("the pause system should start once:\n%s", out.String())
	}
	var x float32 = -1
	for _, tr := range ecs.NewView1[gfx.Transform](e.World()).Each() {
		x = tr.Pos.X
	}
	if x < 3 {
		t.Errorf("the hero walked to %v, want at least 3", x)
	}
}

// TestMapping checks that engine.Mapping puts the mapping on every player's
// stack when the engine is set up.
func TestMapping(t *testing.T) {
	g, err := loadText([]byte(`package main

func main() {
	engine.Players(2)
	engine.Mapping("gameplay")
	engine.Mapping("ui")
	engine.StartWorld("start/start.world.json", "", "entry")
}
`))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := g.Config(game.Config{}, os.DirFS("testdata/game/assets"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ = gametest.Config(cfg)
	e := game.New(cfg)
	defer e.Close()
	g.Setup(e, script.Config{})
	for i := range 2 {
		if m := e.Input().Player(i).Mappings(); len(m) != 2 || m[0] != "gameplay" || m[1] != "ui" {
			t.Errorf("player %d mappings = %v", i, m)
		}
	}
}
