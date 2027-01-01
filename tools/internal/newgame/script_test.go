package newgame

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/game/scriptgame"
	"github.com/weakpixel/engine/game/scriptgame/scripttest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/runtime/script"
	"github.com/weakpixel/engine/support/gameconfig"
	"github.com/weakpixel/engine/support/project"
)

// newScript writes a script project into a new folder and returns it.
func newScript(t *testing.T, o Options) string {
	t.Helper()
	o.Dir = filepath.Join(t.TempDir(), "mygame")
	o.NoGit = true
	var stdout, stderr bytes.Buffer
	if err := Run(o, &stdout, &stderr); err != nil {
		t.Fatalf("%v\n%s%s", err, stdout.String(), stderr.String())
	}
	return o.Dir
}

// TestScriptProject writes the script scaffold and plays it: game.gs loads,
// the project file pins the engine, and the player walks when a key is held.
func TestScriptProject(t *testing.T) {
	dir := newScript(t, Options{version: "v0.3.0"})
	for _, name := range []string{
		"game.gs", "game.json", ".weakpixel.json", ".gitignore", "README.md",
		"assets/global/lib/walker/walker.gs", "assets/global/input/player.bindings.json",
		"assets/start/start.world.json", "assets/global/sprites/player.png", "assets/tests/player_test.gs",
	} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("missing %s", name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
		t.Error("a script project has no go.mod")
	}
	s, _, err := project.Load(dir)
	if err != nil || s == nil || s.Engine != "v0.3.0" || s.AssetsRoot != filepath.Join(dir, "assets") {
		t.Fatalf("settings = %+v, %v", s, err)
	}

	src, err := scriptgame.ReadSource(os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	g, err := scriptgame.Load(src)
	if err != nil {
		t.Fatal(err)
	}
	if g.Title() != "mygame" {
		t.Errorf("title = %q", g.Title())
	}
	cfg, keys := gametest.Config(game.Config{})
	cfg, err = g.Config(cfg, os.DirFS(filepath.Join(dir, "assets")))
	if err != nil {
		t.Fatal(err)
	}
	e := game.New(cfg)
	defer e.Close()
	g.Setup(e, script.Config{OnError: func(err error) { t.Error(err) }})
	g.Start(e)
	gametest.Step(t, e, 10)

	x := func() float32 {
		var x float32
		for _, tr := range ecs.NewView1[gfx.Transform](e.World()).Each() {
			x = tr.Pos.X
		}
		return x
	}
	before := x()
	keys.Frame.Keys.Set(input.KeyD)
	gametest.Step(t, e, 30)
	if moved := x() - before; moved < 10 {
		t.Errorf("the player moved %v after 30 ticks of D", moved)
	}
}

// TestScriptProjectTests runs the test that the scaffold comes with.
func TestScriptProjectTests(t *testing.T) {
	dir := newScript(t, Options{})
	src, err := scriptgame.ReadSource(os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	results, err := scripttest.Run(scripttest.Options{Source: src, Assets: os.DirFS(filepath.Join(dir, "assets"))})
	if err != nil || len(results) != 1 || results[0].Status != scripttest.Passed {
		t.Errorf("results = %+v, %v", results, err)
	}
}

// TestScriptProjectTitle: a folder name with quotes gives a valid game.json.
func TestScriptProjectTitle(t *testing.T) {
	const title = `it's "mine"`
	files, err := render(Options{title: title})
	if err != nil {
		t.Fatal(err)
	}
	c, err := gameconfig.Parse("game.json", files["game.json"])
	if err != nil || *c.Title != title {
		t.Errorf("%s: %v", files["game.json"], err)
	}
}

// TestScriptProjectWithoutVersion: a wpix built from a checkout writes no
// engine key, and the project still loads.
func TestScriptProjectWithoutVersion(t *testing.T) {
	dir := newScript(t, Options{})
	s, _, err := project.Load(dir)
	if err != nil || s == nil || s.Engine != "" {
		t.Fatalf("settings = %+v, %v", s, err)
	}
}

func TestScriptFlags(t *testing.T) {
	for _, o := range []Options{{Module: "x"}, {Replace: "."}, {NoRun: true}} {
		if _, err := resolve(o); err == nil || !strings.Contains(err.Error(), "needs --go") {
			t.Errorf("%+v: err = %v", o, err)
		}
	}
}

// TestScriptGitInit: the one post-step of a script project is git init.
func TestScriptGitInit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found")
	}
	dir := filepath.Join(t.TempDir(), "mygame")
	if err := Run(Options{Dir: dir}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		t.Error(err)
	}
}
