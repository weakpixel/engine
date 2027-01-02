package scriptgame

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/support/gameconfig"
)

func loadBoth(text, config string) (*Game, error) {
	return Load(Source{Name: "game.gs", Text: []byte("package main\n\nfunc main() {\n" + text + "\n}\n"), ConfigName: "game.json", Config: []byte(config)})
}

// TestConfigIsTheSameGame: the settings give the same game in game.gs, in
// game.json, and split over both.
func TestConfigIsTheSameGame(t *testing.T) {
	calls := []string{
		`engine.Title("A")`,
		`engine.Window(960, 540)`,
		`engine.Resolution(160, 90)`,
		`engine.IntegerScale(true)`,
		`engine.Zoom(1.5)`,
		`engine.Background(rgba(20, 18, 26, 128))`,
		`engine.PixelSnap("zoomed")`,
		`engine.TPS(30)`,
		`engine.Startup(false)`,
		`engine.Bindings("global/b.json")`,
		`engine.Mapping("a"); engine.Mapping("b")`,
		`engine.Players(2)`,
		`engine.StartWorld("a.world.json", "r", "s")`,
	}
	members := []string{
		`"title": "A"`,
		`"window": {"width": 960, "height": 540}`,
		`"screen": {"width": 160, "height": 90, "integerScale": true, "zoom": 1.5, "background": "#14121a80", "pixelSnap": "zoomed"}`,
		`"tps": 30`,
		`"startupScreen": false`,
		`"input": {"bindings": "global/b.json", "mappings": ["a", "b"], "players": 2}`,
		`"start": {"world": "a.world.json", "room": "r", "spawn": "s"}`,
	}
	want, err := loadText([]byte("package main\n\nfunc main() {\n" + strings.Join(calls, "\n") + "\n}\n"))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, text, config string
	}{
		{"all in game.json", "", "{" + strings.Join(members, ",") + "}"},
		{"split", strings.Join(calls[7:], "\n"), "{" + strings.Join(members[:3], ",") + "}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := loadBoth(tt.text, tt.config)
			if err != nil {
				t.Fatal(err)
			}
			// Functions do not compare: the default rooms are the one step.
			w := *want
			got.steps, w.steps = nil, nil
			if !reflect.DeepEqual(*got, w) {
				t.Errorf("got  %+v\nwant %+v", *got, w)
			}
		})
	}
}

// TestConfigConflicts: every setting in both files is reported, with both
// positions.
func TestConfigConflicts(t *testing.T) {
	const config = `{
  "title": "A",
  "window": {"width": 1, "height": 1},
  "screen": {"width": 1, "height": 1, "integerScale": false, "zoom": 1, "background": "#000000", "pixelSnap": "off"},
  "tps": 1,
  "startupScreen": true,
  "input": {"bindings": "b", "mappings": ["m"], "players": 1},
  "start": {"world": "a.world.json"}
}`
	calls := []struct{ call, key, at string }{
		{`engine.Title("B")`, "title", "2:3"},
		{`ebiten.SetWindowTitle("B")`, "title", "2:3"},
		{`engine.Window(2, 2)`, "window", "3:3"},
		{`ebiten.SetWindowSize(2, 2)`, "window", "3:3"},
		{`engine.Resolution(2, 2)`, "screen.width", "4:14"},
		{`engine.IntegerScale(true)`, "screen.integerScale", "4:39"},
		{`engine.Zoom(2)`, "screen.zoom", "4:62"},
		{`engine.Background(rgb(1, 1, 1))`, "screen.background", "4:73"},
		{`engine.PixelSnap("always")`, "screen.pixelSnap", "4:98"},
		{`engine.TPS(2)`, "tps", "5:3"},
		{`engine.Startup(false)`, "startupScreen", "6:3"},
		{`engine.Bindings("c")`, "input.bindings", "7:13"},
		{`engine.Mapping("n")`, "input.mappings", "7:30"},
		{`engine.Players(2)`, "input.players", "7:49"},
		{`engine.StartWorld("b.world.json", "", "")`, "start", "8:3"},
	}
	var text []string
	for _, c := range calls {
		text = append(text, c.call)
	}
	_, err := loadBoth(strings.Join(text, "\n"), config)
	if err == nil {
		t.Fatal("no error")
	}
	lines := strings.Split(err.Error(), "\n")
	if len(lines) != len(calls) {
		t.Fatalf("%d problems, want %d:\n%v", len(lines), len(calls), err)
	}
	for i, c := range calls {
		name, _, _ := strings.Cut(c.call, "(")
		want := fmt.Sprintf("%s: game.json:%s sets %q too; keep one of them", name, c.at, c.key)
		if prefix := fmt.Sprintf("game.gs:%d:", i+4); !strings.HasPrefix(lines[i], prefix) || !strings.HasSuffix(lines[i], want) {
			t.Errorf("problem %q\nwant %s... %s", lines[i], prefix, want)
		}
	}
}

func TestConfigErrors(t *testing.T) {
	tests := []struct {
		name, text, config string
		want               []string
	}{
		{"both files broken", "x := ", `{"titel": 1}`, []string{`game.json:1:2: unknown key "titel"`, "game.gs:"}},
		{"pixel snap", `engine.PixelSnap("on")`, `{}`, []string{"game.gs:4:", `"on" is not one of off, zoomed, always`}},
		{"no first room", "", `{}`, []string{`engine.StartWorld(world, room, spawn)`, `set "start" in game.json`}},
		{"conflict and a bad call", "engine.TPS(1)\nengine.Players(\"a\")", `{"tps": 1}`, []string{`sets "tps" too`, "game.gs:5:"}},
		{"transition in both", "engine.Transition(\"a\", \"b.kage\")", "{\"transitions\": [\n{\"name\": \"a\", \"shader\": \"a.kage\"}]}", []string{`: engine.Transition: game.json:2:1 defines the transition "a" too; keep one of them`}},
		{"default in both", "engine.Rooms(engine.RoomConfig{Default: \"cut\"})", `{"defaultTransition": "fade"}`, []string{`: engine.Rooms: field Default: game.json:1:2 sets "defaultTransition" too; keep one of them`}},
		{"final pass in both", "engine.FinalPass(engine.Pass{Shader: \"a.kage\"})", `{"post": [{"name": "crt", "shader": "b.kage", "final": true}]}`, []string{`: engine.FinalPass: game.json:1:11 defines the final pass "crt" too; keep one of them`}},
		{"unknown default", "", `{"defaultTransition": "a"}`, []string{`game.json:1:2: defaultTransition: the game has no transition "a"`}},
		{"empty file", "", ``, []string{"game.json:1:1: "}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := loadBoth(tt.text, tt.config)
			for _, want := range tt.want {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Errorf("error = %v\nwant one with %q", err, want)
				}
			}
		})
	}
}

func TestReadSource(t *testing.T) {
	fsys := fstest.MapFS{"game.gs": {Data: []byte("package main\n")}}
	src, err := ReadSource(fsys)
	if err != nil || string(src.Text) != "package main\n" || src.Config != nil {
		t.Errorf("without game.json: %+v, %v", src, err)
	}
	fsys["game.json"] = &fstest.MapFile{Data: []byte("{}")}
	if src, err = ReadSource(fsys); err != nil || string(src.Config) != "{}" || src.ConfigName != "game.json" {
		t.Errorf("with game.json: %+v, %v", src, err)
	}
	if _, err := ReadSource(fstest.MapFS{}); !os.IsNotExist(err) {
		t.Errorf("without game.gs: %v", err)
	}
}

func TestApplyWindowTitleAndSize(t *testing.T) {
	first, err := loadBoth("", `{"title": "A", "window": {"width": 800, "height": 450}, "start": {"world": "a.world.json"}}`)
	if err != nil {
		t.Fatal(err)
	}
	second, err := loadBoth("", `{"title": "B", "window": {"width": 800, "height": 450}, "start": {"world": "a.world.json"}}`)
	if err != nil {
		t.Fatal(err)
	}
	win := game.NewMemoryWindow(1, 1)
	first.ApplyWindow(win, nil)
	win.SetSize(1000, 700) // the player resized it
	second.ApplyWindow(win, first)
	if win.Title != "B" || win.Width != 1000 || win.Height != 700 {
		t.Errorf("window = %q %dx%d, want the new title and the player's size", win.Title, win.Width, win.Height)
	}
}

// TestConfigLimits: gameconfig cannot import the packages that own these.
func TestConfigLimits(t *testing.T) {
	if gameconfig.MaxPlayers != input.MaxPlayers || gameconfig.WorldSuffix != worldfile.Suffix {
		t.Errorf("gameconfig has %d players and %q, want %d and %q", gameconfig.MaxPlayers, gameconfig.WorldSuffix, input.MaxPlayers, worldfile.Suffix)
	}
}

// TestConfigPost: the effects of game.json come before the passes of game.gs,
// whose targets count behind those of the blooms.
func TestConfigPost(t *testing.T) {
	g, err := loadBoth(`	engine.StartWorld("a.world.json", "", "")
	half := engine.PostTarget(2)
	engine.PostPass(engine.Pass{Shader: "own.kage", Out: half})`,
		`{"post": [{"name": "glow", "bloom": {"threshold": 0, "strength": 2}}, {"name": "grade", "shader": "grade.kage", "params": [1], "off": true}]}`)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := g.Config(game.Config{NoAudio: true, InlineAssets: true, OnAssetError: func(error) {}}, fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	e := game.New(cfg)
	t.Cleanup(e.Close)
	for _, step := range g.steps[:2] {
		step(e)
	}
	passes := e.Post().Passes
	if effects := e.Post().Before.Passes; len(effects) != 6 || len(passes) != 1 || e.PostOn("grade") || !e.PostOn("glow") || e.PostParam("grade", 0) != 1 || e.PostParam("glow", 1) != 2 {
		t.Fatalf("%d passes: %+v", len(passes), passes)
	}
	if v := e.PostParam("glow", 0); v <= 0 || v > 0.001 {
		t.Errorf("a threshold of 0 is %v", v)
	}
	if own := passes[0]; int(own.Out) != len(e.Post().Targets) || own.Out != 1 {
		t.Errorf("the pass of game.gs writes target %d of %d", own.Out, len(e.Post().Targets))
	}
}
