package scripttest

import (
	"log"
	"maps"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/game/scriptgame"
	"github.com/weakpixel/engine/goscript"
)

const gameText = `package main

func main() {
	engine.System(engine.Simulate, "walker", "global/lib/hero", "Walker")
	engine.Title("Game")
}
`

const configText = `{
  "screen": { "width": 320, "height": 180 },
  "input": { "bindings": "global/input/player.bindings.json", "mappings": ["gameplay"], "players": 2 },
  "start": { "world": "start/start.world.json", "room": "field" }
}`

const bindings = `{
  "version": 1,
  "actions": {
    "move": { "kind": "vec2" }, "steer": { "kind": "axis" },
    "use": { "kind": "button" }, "save": { "kind": "button" }, "dash": { "kind": "button" }, "lost": { "kind": "button" }
  },
  "mappings": { "gameplay": { "bindings": {
    "move": [{ "composite": "dpad", "up": "key:W", "down": "key:S", "left": "key:A", "right": "key:D" }, { "control": "pad:leftstick" }],
    "steer": [{ "control": "pad:rightstickX" }],
    "use": [{ "control": "key:E" }, { "control": "pad:south" }],
    "save": [{ "control": "key:S", "mods": ["mod:ctrl"] }],
    "dash": [{ "control": "pad:rt" }]
  } } }
}`

// world returns a world with one room that has the objects.
func world(room, objects string) string {
	return `{
  "format": "weakpixel.world", "version": 0, "defaultRoom": "` + room + `", "tileSize": { "x": 16, "y": 16 },
  "layers": [{ "id": "main", "kind": "objects" }], "tilesets": [],
  "rooms": [{ "id": "` + room + `", "position": { "x": 0, "y": 0 }, "size": { "x": 320, "y": 192 }, "objects": [` + objects + `] }]
}`
}

const hero = `{ "id": "hero", "layer": "main", "components": { "Transform": { "Pos": { "X": 10, "Y": 20 } }, "Health": { "Value": 10 } } }`

const heroLib = `package hero

// Health is the life of an object.
// +game:component
type Health struct {
	Value int
}

var armor = 4
var Steps = 0
var Broken = false
var Used = 0
var Missing = false

func Damage(e, n) {
	e.Health.Value -= max(n-armor, 0)
	return e.Health.Value <= 0
}

type Walker struct {}

func (w *Walker) Update(dt) {
	Steps++
	if Broken {
		x := nil
		x.Oops = 1
	}
	if input.Player(0).JustPressed("use") || input.Player(1).JustPressed("use") {
		Used++
	}
	for e := range world.Query(comp.Transform, comp.Health) {
		e.Transform.Pos += input.Player(0).Vec2("move") * 60 * dt
		e.Transform.Pos.Y += input.Player(0).Axis("steer")
	}
}
`

// gameFS returns the assets of the test game with files added.
func gameFS(files map[string]string) fstest.MapFS {
	all := map[string]string{
		"global/input/player.bindings.json": bindings,
		"global/lib/hero/hero.gs":           heroLib,
		"start/start.world.json":            world("field", hero),
	}
	maps.Copy(all, files)
	m := fstest.MapFS{}
	for name, text := range all {
		m[name] = &fstest.MapFile{Data: []byte(text)}
	}
	return m
}

func source() scriptgame.Source {
	return scriptgame.Source{Name: "game.gs", Text: []byte(gameText), ConfigName: "game.json", Config: []byte(configText)}
}

// runFiles runs the tests of the test game with files added.
func runFiles(t *testing.T, files map[string]string) []Result {
	t.Helper()
	results, err := Run(Options{Source: source(), Assets: gameFS(files)})
	if err != nil {
		t.Fatal(err)
	}
	return results
}

// body returns a test file of the package tests with one test of this body.
func body(code string) map[string]string {
	return map[string]string{"tests/a_test.gs": "package tests\n\nimport \"global/lib/hero\"\n\nvar _ = hero.Steps\n\nfunc TestA(t) {\n" + code + "\n}\n"}
}

// problems returns the problems of results as lines.
func problems(results []Result) string {
	var b strings.Builder
	for _, r := range results {
		for _, p := range r.Problems {
			b.WriteString(r.Test + ": " + p.String() + "\n")
		}
	}
	return b.String()
}

func TestUnitAndGameTests(t *testing.T) {
	files := map[string]string{
		"global/lib/hero/damage_test.gs": `package hero

func TestArmor(t) {
	e := world.Spawn(comp.Health{Value: 10})
	t.Step(1)
	t.Equal(Damage(e, 6), false)
	t.Equal(e.Health.Value, 8)
	t.Equal(armor, 4)
}

func Testify() {}
`,
		"tests/hero_test.gs": `package tests

import "global/lib/hero"

func TestWalks(t) {
	t.Start()
	h := t.Object("hero")
	x := h.Transform.Pos.X
	t.Hold("move", vec2(1, 0))
	t.Step(30)
	walked(t, h.Transform.Pos.X-x, 30)
	t.Release("move")
	t.Step(30)
	walked(t, h.Transform.Pos.X-x, 30)
	hero.Steps = 1000
}

func TestFresh(t) {
	t.Step(2)
	t.Equal(hero.Steps, 2)
}
`,
		"tests/help_test.gs": `package tests

func walked(t, got, want) { t.Near(got, want, 0.01) }
`,
	}
	for range 2 { // the same again in one process
		results := runFiles(t, files)
		var got []string
		for _, r := range results {
			got = append(got, r.Package+"."+r.Test+" "+string(r.Status))
		}
		want := "global/lib/hero.TestArmor pass, tests.TestWalks pass, tests.TestFresh pass"
		if s := strings.Join(got, ", "); s != want {
			t.Fatalf("results: %s\nwant:    %s\n%s", s, want, problems(results))
		}
		if results[1].Ticks < 61 || results[1].Key != "tests/hero_test.gs" || results[1].Line != 5 {
			t.Errorf("result = %+v", results[1])
		}
	}
}

// TestCalls runs one test for each call of t. want is a part of the
// problems, "" when the test passes.
func TestCalls(t *testing.T) {
	tests := []struct{ name, code, want string }{
		{"equal numbers", `t.Equal(1, 1.0)`, ""},
		{"equal lists", `t.Equal(list{1, "a", dict{"k": 2}}, list{1, "a", dict{"k": 2}})`, ""},
		{"equal fails", `t.Equal("a", "b")`, `TestA: tests/a_test.gs:8:`},
		{"equal shows both", `t.Equal("a", 2)`, `got "a", want 2`},
		{"equal stops", `t.Equal(1, 2); t.Error("went on")`, "got 1, want 2\n"},
		{"near", `t.Near(1.0, 1.05, 0.1); t.Near(vec2(1, 2), vec2(1, 2.05), 0.1)`, ""},
		{"near fails", `t.Near(vec2(1, 2), vec2(1, 3), 0.1)`, "with a tolerance of 0.1"},
		{"near other types", `t.Near("a", 1, 0.1)`, "want two numbers or two Vec2"},
		{"true", `t.True(1 < 2)`, ""},
		{"true fails", `t.True(1 > 2)`, "got false, want true"},
		{"true message", `t.True(false, "the door", 3, "is shut")`, "the door 3 is shut"},
		{"error goes on", `t.Error("one"); t.Error("two")`, "one\nTestA: tests/a_test.gs:8:"},
		{"fatal", `t.Fatal("no", 1); t.Error("went on")`, "no 1\n"},
		{"helper", `func(t) { t.True(false, "deep") }(t)`, "deep"},
		{"misspelled", `t.Stpe(1)`, "Stpe"},
		{"script error", `x := nil; x.A = 1`, "a_test.gs:8:"},
		{"endless", `for { }`, "budget"},

		{"step", `t.Step(3); t.Equal(hero.Steps, 3)`, ""},
		{"step negative", `t.Step(-1)`, "cannot run -1 ticks"},
		{"wait", `t.Wait(0.1); t.Equal(hero.Steps, 6)`, ""},
		{"wait part", `t.Wait(0.001); t.Equal(hero.Steps, 1)`, ""},
		{"until", `n := t.Until("five", 10, func() any { return hero.Steps == 5 }); t.Equal(n, 5)`, ""},
		{"until fails", `t.Until("the cave opens", 7, func() any { return false })`, "the cave opens: not after 7 ticks"},
		{"until not bool", `t.Until("x", 7, func() any { return 1 })`, "not true or false"},
		{"until script error", `t.Until("x", 7, func() any { x := nil; return x.A })`, "a_test.gs:8:"},
		{"stale reference", `t.Start(); tr := t.Object("hero").Transform; t.Step(1); t.Log(tr.Pos)`, "stale"},
		{"step in a loop", `t.Start(); for e := range world.Query(comp.Transform) { t.Step(1); t.Log(e) }`, "collect the entities in a list first"},

		{"start twice", `t.Start(); t.Start()`, "already started"},
		{"start after step", `t.Step(1); t.Start()`, "before t.Step"},
		{"start world", `t.StartWorld("tests/doors.world.json", "hall"); t.Equal(room.Room(), "hall"); t.Object("door")`, ""},
		{"start world missing", `t.StartWorld("tests/no.world.json")`, "no.world.json"},
		{"start room missing", `t.StartWorld("tests/doors.world.json", "attic")`, "attic"},
		{"object missing", `t.Start(); t.Object("villain")`, `room field has no object "villain"; it has hero`},
		{"object gone", `t.Start(); world.Despawn(t.Object("hero")); t.Step(1); t.Object("hero")`, "is gone"},
		{"object without a room", `t.Step(1); t.Object("hero")`, "no room is open"},

		{"press", `t.Step(1); t.Press("use"); t.Step(5); t.Equal(hero.Used, 1); t.Press("use"); t.Step(1); t.Equal(hero.Used, 2)`, ""},
		{"press unbound", `t.Step(1); t.Press("lost")`, `binds action "lost"`},
		{"press unknown", `t.Step(1); t.Press("fly")`, `no action "fly"`},
		{"press too early", `t.Press("use")`, "call t.Start or t.Step first"},
		{"press with modifier", `t.Step(1); t.Hold("save", true); t.Step(1); t.True(input.Player(0).Down("save"))`, ""},
		{"press trigger", `t.Step(1); t.Hold("dash", true); t.Step(1); t.True(input.Player(0).Down("dash"))`, ""},
		{"hold up", `t.Start(); t.Hold("move", vec2(-1, -1)); t.Step(1); v := input.Player(0).Vec2("move"); t.True(v.X < 0 && v.Y < 0)`, ""},
		{"hold half", `t.Step(1); t.Hold("move", vec2(0.5, 0)); t.Step(1); t.Near(input.Player(0).Vec2("move"), vec2(0.5, 0), 0.01)`, ""},
		{"hold axis", `t.Step(1); t.Hold("steer", -0.5); t.Step(1); t.Near(input.Player(0).Axis("steer"), -0.5, 0.01)`, ""},
		{"hold too far", `t.Step(1); t.Hold("steer", 2)`, "not in -1 to 1"},
		{"hold wrong value", `t.Step(1); t.Hold("steer", "left")`, "not true, false, a number or a Vec2"},
		{"hold again", `t.Step(1); t.Hold("move", vec2(1, 0)); t.Hold("move", vec2(0, 0)); t.Step(1); t.Equal(input.Player(0).Vec2("move"), vec2(0, 0))`, ""},
		{"second player", `t.Step(1); t.Player(1).Hold("use", true); t.Step(1); t.True(input.Player(1).Down("use")); t.True(!input.Player(0).Down("use"))`, ""},
		{"no such player", `t.Player(2)`, "no player 2: the game has 2"},
		{"key", `t.Key("Space", true); t.Step(1); t.True(ebiten.IsKeyPressed(ebiten.KeySpace)); t.Key("Space", false); t.Step(1); t.True(!ebiten.IsKeyPressed(ebiten.KeySpace))`, ""},
		{"no such key", `t.Key("Spcae", true)`, `no key "Spcae"`},

		{"system error", `hero.Broken = true; t.Step(5); t.Error("went on")`, "global/lib/hero/hero.gs:"},
		{"expected error", `hero.Broken = true; t.ExpectError("Oops"); t.Step(5)`, ""},
		{"expected error missing", `t.ExpectError("Oops"); t.Step(1)`, `a_test.gs:8:`},
		{"nothing expected after a failure", `t.ExpectError("Oops"); t.Fatal("no")`, "no\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := body(tt.code)
			files["tests/doors.world.json"] = world("hall", strings.ReplaceAll(hero, "hero", "door"))
			results := runFiles(t, files)
			got := problems(results)
			if (got == "") != (tt.want == "") || !strings.Contains(got, tt.want) || strings.Contains(got, "went on") {
				t.Errorf("problems:\n%s\nwant %q", got, tt.want)
			}
			if failed := results[0].Status == Failed; failed != (tt.want != "") {
				t.Errorf("status = %s", results[0].Status)
			}
		})
	}
}

func TestCallers(t *testing.T) {
	results := runFiles(t, map[string]string{"tests/a_test.gs": `package tests

func check(t) { t.True(false, "deep") }

func TestA(t) {
	check(t)
}
`})
	p := results[0].Problems[0]
	if p.Line != 3 || len(p.Callers) != 1 || p.Callers[0].Line != 6 || p.Callers[0].Func != "TestA" {
		t.Errorf("problem = %+v", p)
	}
}

func TestSubtests(t *testing.T) {
	results := runFiles(t, body(`
	for _, n := range (list{1, 2, 3}) {
		t.Run("n"+string(n), func(t) {
			t.Run("in", func(t) { t.Step(1) })
			t.True(n != 2)
		})
	}
	t.Run("later", func(t) { t.Skip("not", "today") })`))
	var got []string
	for _, r := range results {
		got = append(got, r.Test+" "+string(r.Status))
	}
	want := "TestA fail, TestA/n1 pass, TestA/n1/in pass, TestA/n2 fail, TestA/n2/in pass, TestA/n3 pass, TestA/n3/in pass, TestA/later skip"
	if s := strings.Join(got, ", "); s != want {
		t.Errorf("got  %s\nwant %s\n%s", s, want, problems(results))
	}
	if r := results[len(results)-1]; r.SkipReason != "not today" {
		t.Errorf("SkipReason = %q", r.SkipReason)
	}
}

func TestDirectRun(t *testing.T) {
	src := source()
	src.Text = []byte(strings.Replace(gameText, `engine.Title("Game")`, `if engine.DirectRun() { engine.Behaviors(engine.Simulate) } else { engine.Title("Game"); engine.System(engine.Simulate, "second", "global/lib/hero", "Walker") }`, 1))
	files := body(`
	log.Print("once")
	t.Run("sub", func(t) { t.StartWorld("start/start.world.json"); n := hero.Steps; t.Step(1); t.Equal(hero.Steps, n+1) })`)
	files["tests/b_test.gs"] = "package tests\nimport \"global/lib/hero\"\nfunc TestB(t) { t.Start(); n := hero.Steps; t.Step(1); t.Equal(hero.Steps, n+2) }\n"
	results, err := Run(Options{Source: src, Assets: gameFS(files)})
	if err != nil {
		t.Fatal(err)
	}
	if p := problems(results); p != "" || len(results) != 3 {
		t.Fatalf("%d results, problems:\n%s", len(results), p)
	}
	if got := strings.Count(results[0].Log, "once"); got != 1 {
		t.Errorf("the log has the output of %d starts:\n%s", got, results[0].Log)
	}
}

func TestBrokenPackages(t *testing.T) {
	good := "package tests\n\nfunc TestA(t) {}\n"
	tests := []struct {
		name  string
		files map[string]string
		want  string
		n     int
	}{
		{"does not compile", map[string]string{"tests/a_test.gs": good, "tests/b_test.gs": "package tests\n\nfunc TestB(t) { nope() }\n"}, "tests/b_test.gs:3:", 1},
		{"syntax", map[string]string{"tests/b_test.gs": "package tests\n\nfunc TestB(t) {\n"}, "tests/b_test.gs:", 1},
		{"library", map[string]string{"global/lib/hero/x_test.gs": "package hero\n\nfunc TestB(t) { nope() }\n"}, "global/lib/hero/x_test.gs:3:", 1},
		{"wrong package", map[string]string{"tests/a_test.gs": "package other\n\nfunc TestA(t) {}\n"}, "tests/a_test.gs", 1},
		{"wrong place", map[string]string{"global/a_test.gs": good}, "a test file (*_test.gs) goes in", 1},
		{"no parameter", map[string]string{"tests/a_test.gs": "package tests\n\nfunc TestA() {}\n"}, "func TestA(t)", 1},
		{"component", map[string]string{"tests/a_test.gs": good + "\n// +game:component\ntype C struct { N int }\n"}, "cannot declare components", 1},
		{"missing import", map[string]string{"tests/a_test.gs": "package tests\n\nimport \"global/lib/nope\"\n\nfunc TestA(t) { nope.X() }\n"}, "nope", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := runFiles(t, tt.files)
			if got := problems(results); len(results) != tt.n || results[0].Status != Failed || !strings.Contains(got, tt.want) {
				t.Errorf("%d results, problems:\n%s\nwant %q", len(results), got, tt.want)
			}
		})
	}
}

func TestMissingAsset(t *testing.T) {
	results := runFiles(t, map[string]string{
		"start/start.world.json": world("field", strings.Replace(hero, `"Health"`, `"Sprite": { "ID": "start/no.png" }, "Health"`, 1)),
		"tests/a_test.gs":        "package tests\n\nfunc TestA(t) { t.Start(); t.Step(5) }\n",
	})
	if got := problems(results); !strings.Contains(got, "no.png") {
		t.Errorf("problems:\n%s", got)
	}
}

func TestRunOption(t *testing.T) {
	var started, finished []string
	results, err := Run(Options{
		Source: source(),
		Assets: gameFS(map[string]string{"tests/a_test.gs": "package tests\n\nfunc TestA(t) {}\n\nfunc TestB(t) {}\n"}),
		Run:    regexp.MustCompile("B$"),
		Started: func(r Result) {
			started = append(started, r.Test)
		},
		Finished: func(r Result) { finished = append(finished, r.Test) },
	})
	if err != nil || len(results) != 1 || len(started) != 1 || len(finished) != 1 || results[0].Test != "TestB" || started[0] != "TestB" {
		t.Errorf("results %v, started %v, finished %v, err %v", results, started, finished, err)
	}
}

func TestRunErrors(t *testing.T) {
	src := source()
	src.Text = []byte("package main\n\nfunc main() { nope() }\n")
	if _, err := Run(Options{Source: src, Assets: gameFS(nil)}); err == nil || !strings.Contains(err.Error(), "game.gs:3:") {
		t.Errorf("err = %v", err)
	}
	if results, err := Run(Options{Source: source(), Assets: gameFS(nil)}); err != nil || len(results) != 0 {
		t.Errorf("a game without tests: %v, %v", results, err)
	}
}

func TestLog(t *testing.T) {
	before := log.Writer()
	results := runFiles(t, body(`t.Log("a", 1); print("b"); log.Print("c")`))
	if got := results[0].Log; got != "a 1\nb\nscript: c\n" {
		t.Errorf("Log = %q", got)
	}
	if log.Writer() != before || before != os.Stderr {
		t.Error("Run did not give the log its output back")
	}
}

// TestCloseReleasesTypes: the process has room for a limited number of host
// types, so a game of one test must not keep its own.
func TestCloseReleasesTypes(t *testing.T) {
	g, err := scriptgame.Load(source())
	if err != nil {
		t.Fatal(err)
	}
	m, err := newMatch(&Runner{o: Options{Assets: gameFS(nil)}}, g, "tests", scriptgame.Start{})
	if err != nil {
		t.Fatal(err)
	}
	h := &hand{}
	goscript.HostValue(m.tType, h) // works until close
	m.close()
	for _, typ := range []*goscript.Type{m.tType, m.playerType} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("type %s is still registered", typ.Name)
				}
			}()
			goscript.HostValue(typ, h)
		}()
	}
}

// TestShotWithoutPictures: the calls are checked in a run without pictures
// too, which writes none.
func TestShotWithoutPictures(t *testing.T) {
	tests := []struct{ name, code, problem string }{
		{"two names", `t.Start(); t.Shot("shop open"); t.Shot("shop closed")`, ""},
		{"one name in two parts", `
	for _, n := range (list{"a", "b"}) {
		t.RunNew(n, func(t) { t.Start(); t.Shot("x") })
	}
	t.Start()
	t.Run("c", func(t) { t.Shot("x") })
	t.Shot("x")`, ""},
		{"twice", `t.Start(); t.Shot("shop open"); t.Shot("shop: open")`, `has taken a picture "shop: open" already`},
		{"no name", `t.Start(); t.Shot("?!")`, "no letter or digit"},
		{"before the start", `t.Shot("x")`, "no tick has run yet"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := runFiles(t, body(tt.code))
			got := problems(results)
			if tt.problem == "" && got != "" || !strings.Contains(got, tt.problem) {
				t.Errorf("problems %q, want %q", got, tt.problem)
			}
			for _, r := range results {
				if len(r.Shots) > 0 {
					t.Errorf("%s has pictures %v", r.Test, r.Shots)
				}
			}
		})
	}
}

func TestShotPath(t *testing.T) {
	got, err := shotPath("global/lib/hero", "TestA/3 gems", "../Shop open!")
	if want := "global/lib/hero/TestA/3-gems/Shop-open.png"; err != nil || got != want {
		t.Errorf("shotPath = %q, %v, want %q", got, err, want)
	}
}
