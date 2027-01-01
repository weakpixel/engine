package scripttest

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
)

// summary lists the results as "name status", in their order.
func summary(results []Result) string {
	var got []string
	for _, r := range results {
		got = append(got, r.Test+" "+string(r.Status))
	}
	return strings.Join(got, ", ")
}

func TestRunNew(t *testing.T) {
	tests := []struct {
		name, code string
		want       string // the summary
		problem    string // in the problems; "" for none
	}{
		{"every part starts fresh", `
	for _, n := range (list{1, 2, 3}) {
		t.RunNew("n"+string(n), func(t) {
			t.Start()
			t.Equal(t.Object("hero").Health.Value, 10)
			t.Object("hero").Health.Value = n
			t.Step(1)
		})
	}`, "TestA pass, TestA/n1 pass, TestA/n2 pass, TestA/n3 pass", ""},
		{"code before is setup, code after runs once", `
	t.Start()
	hero.Steps = 100
	t.RunNew("a", func(t) { t.Equal(hero.Steps, 100); t.Step(1) })
	t.RunNew("b", func(t) { t.Equal(hero.Steps, 100); t.Step(1) })
	t.Equal(hero.Steps, 100)
	t.Fatal("after")`, "TestA fail, TestA/a pass, TestA/b pass", "TestA: tests/a_test.gs:14:"},
		{"a failed part does not stop the next", `
	t.RunNew("a", func(t) { t.Fatal("no") })
	t.RunNew("b", func(t) { t.Skip("later") })
	t.RunNew("c", func(t) { t.Run("in", func(t) { t.Fatal("deep") }) })
	t.RunNew("d", func(t) {})`, "TestA fail, TestA/a fail, TestA/b skip, TestA/c fail, TestA/c/in fail, TestA/d pass", "TestA/a: "},
		{"between t.Run", `
	t.Run("x", func(t) {})
	t.RunNew("a", func(t) {})
	t.Run("y", func(t) {})`, "TestA pass, TestA/x pass, TestA/a pass, TestA/y pass", ""},
		{"setup fails", `
	t.Fatal("setup")
	t.RunNew("a", func(t) {})`, "TestA fail", "setup"},
		{"an error is expected in the part", `
	t.RunNew("a", func(t) { t.ExpectError("nil"); t.Start(); hero.Broken = true; t.Step(1) })`, "TestA pass, TestA/a pass", ""},
		{"inside t.Run", `t.Run("x", func(t) { t.RunNew("a", func(t) {}) })`, "TestA fail, TestA/x fail", "a part cannot start a new game"},
		{"inside t.RunNew", `t.RunNew("x", func(t) { t.RunNew("a", func(t) {}) })`, "TestA fail, TestA/x fail", "a part cannot start a new game"},
		{"the outer t inside a part", `t.Run("x", func(u) { t.RunNew("a", func(t) {}) })`, "TestA fail, TestA/x fail", "a part cannot start a new game"},
		{"no function", `t.RunNew("x", 1)`, "TestA fail", "not a function"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := runFiles(t, body(tt.code))
			if got := summary(results); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
			if got := problems(results); !strings.Contains(got, tt.problem) || tt.problem == "" && got != "" {
				t.Errorf("problems:\n%s\nwant %q", got, tt.problem)
			}
		})
	}
}

// TestRunNewReport checks what a part reports about its own game.
func TestRunNewReport(t *testing.T) {
	results := runFiles(t, body(`
	t.RunNew("a", func(t) { t.Log("in a"); t.Step(3) })
	t.RunNew("b", func(t) { t.Log("in b"); t.Step(4) })
	t.Log("end")`))
	for i, want := range []Result{{Log: "end\n", Ticks: 7}, {Log: "in a\n", Ticks: 3}, {Log: "in b\n", Ticks: 4}} {
		if r := results[i]; r.Log != want.Log || r.Ticks != want.Ticks {
			t.Errorf("%s: log %q, %d ticks; want %q, %d", r.Test, r.Log, r.Ticks, want.Log, want.Ticks)
		}
	}
}

// TestRunNewDirectRun: a main that asks engine.DirectRun makes the game of a
// part again, also when the next part starts in another way.
func TestRunNewDirectRun(t *testing.T) {
	src := source()
	src.Text = []byte(strings.Replace(gameText, `engine.Title("Game")`, `if !engine.DirectRun() { engine.System(engine.Simulate, "second", "global/lib/hero", "Walker") }`, 1))
	results, err := Run(Options{Source: src, Assets: gameFS(body(`
	for i, direct := range (list{true, false, true}) {
		t.RunNew(string(i), func(t) {
			if direct { t.StartWorld("start/start.world.json") } else { t.Start() }
			n := hero.Steps
			t.Step(1)
			t.Equal(hero.Steps-n == 1, direct)
		})
	}`))})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := summary(results), "TestA pass, TestA/0 pass, TestA/1 pass, TestA/2 pass"; got != want {
		t.Errorf("got  %s\nwant %s\n%s", got, want, problems(results))
	}
}

// twoRooms is a world whose hero is placed in hall. Both rooms have a spawn
// point door and an object box.
const twoRooms = `{
  "format": "weakpixel.world", "version": 0, "defaultRoom": "hall", "tileSize": { "x": 16, "y": 16 },
  "layers": [{ "id": "main", "kind": "objects" }], "tilesets": [],
  "rooms": [
    { "id": "hall", "position": { "x": 0, "y": 0 }, "size": { "x": 320, "y": 192 }, "objects": [
      { "id": "hero", "layer": "main", "components": { "Transform": {}, "RoomTraveler": {} } },
      { "id": "lamp", "layer": "main", "components": { "Transform": {}, "Parent": { "Entity": "hero" } } },
      { "id": "box", "layer": "main", "components": { "Transform": { "Pos": { "X": 1, "Y": 1 } } } },
      { "id": "chair", "layer": "main", "components": { "Transform": {} } },
      { "id": "door", "components": { "Transform": { "Pos": { "X": 30, "Y": 40 } }, "SpawnPoint": { "Name": "door" } } }] },
    { "id": "yard", "position": { "x": 320, "y": 0 }, "size": { "x": 320, "y": 192 }, "objects": [
      { "id": "box", "layer": "main", "components": { "Transform": { "Pos": { "X": 2, "Y": 2 } } } },
      { "id": "door", "components": { "Transform": { "Pos": { "X": 30, "Y": 60 } }, "SpawnPoint": { "Name": "door" } } }] }
  ]
}`

func TestObjectFromAnotherRoom(t *testing.T) {
	const start = `t.StartWorld("tests/two.world.json", "yard", "door"); `
	tests := []struct{ name, code, want string }{
		{"the hero", start + `t.Equal(t.Object("hero").Transform.Pos, vec2(350, 60))`, ""},
		{"what hangs on it", start + `t.True(t.Object("lamp").Parent.Entity == t.Object("hero"))`, ""},
		{"the room's own object", start + `t.Equal(t.Object("box").Transform.Pos.X, 322)`, ""},
		{"after walking there", `t.StartWorld("tests/two.world.json", "hall", "door"); h := t.Object("hero"); room.GoTo("yard", "door"); t.Until("yard", 300, func() any { return room.Room() == "yard" && !room.Busy() }); t.True(t.Object("hero") == h)`, ""},
		{"an object that stayed behind", start + `t.Object("chair")`, `room yard has no object "chair"`},
		{"dead", start + `world.Despawn(t.Object("hero")); t.Step(2); t.Object("hero")`, `room yard has no object "hero"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := body(tt.code)
			files["tests/two.world.json"] = twoRooms
			if got := problems(runFiles(t, files)); !strings.Contains(got, tt.want) || tt.want == "" && got != "" {
				t.Errorf("problems:\n%s\nwant %q", got, tt.want)
			}
		})
	}
}

// TestMemoryStaysFlat: Ebiten frees images when it draws a frame, which a
// test run never does, so the pixels of a finished test's pictures would stay.
func TestMemoryStaysFlat(t *testing.T) {
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewNRGBA(image.Rect(0, 0, 1024, 1024))); err != nil {
		t.Fatal(err)
	}
	live := func(tests int) int64 {
		code := "package tests\n"
		for i := range tests {
			code += fmt.Sprintf("\nfunc TestN%d(t) { t.Start() }\n", i)
		}
		files := gameFS(map[string]string{"tests/a_test.gs": code})
		files["global/picture.png"] = &fstest.MapFile{Data: picture.Bytes()}
		results, err := Run(Options{Source: source(), Assets: files})
		if err != nil || len(results) != tests || problems(results) != "" {
			t.Fatalf("%d results, err %v, problems:\n%s", len(results), err, problems(results))
		}
		runtime.GC()
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return int64(m.HeapAlloc)
	}
	// Each test would add the 4 MB of its picture.
	if few, many := live(2), live(20); many-few > 8<<20 {
		t.Errorf("%d MB are live after 2 tests and %d MB after 20", few>>20, many>>20)
	}
}
