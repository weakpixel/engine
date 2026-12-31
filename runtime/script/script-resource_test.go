package script

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/goscript"
)

const sessionKey = "global/lib/session/session.gs"

const sessionSrc = `package session

// Session is one play-through.
// +game:resource
type Session struct {
	// +game:default=3
	Lives int
	// +game:default="ann"
	Name string
	// +game:default="#ff000080"
	Tint  Color
	At    Vec2
	Area  Rect
	Hero  Entity
	Icon  Sprite
	Speed float32
}

// +game:resource:group=run
type Stats struct {
	Hits int
}

func Lose() any {
	res.Session.Lives--
	return res.Session.Lives
}
`

// callOK calls fn of a script with body src and fails on an error.
func (te *testEngine) callOK(t *testing.T, src string) string {
	t.Helper()
	res, err := te.call(t, te.load(t, "package t\n"+src), "F")
	if err != nil {
		t.Fatal(err)
	}
	return format(res)
}

func (te *testEngine) noErrors(t *testing.T) {
	t.Helper()
	if len(te.errors) > 0 {
		t.Fatal(te.errors)
	}
}

// TestScriptResource checks a resource that a library declares: it starts
// with its defaults and is one value for a behavior, a system and other
// libraries, also one that loads before the library that declares it.
func TestScriptResource(t *testing.T) {
	for _, from := range []int{fromRoot, fromLibrary, fromPacks} {
		t.Run([]string{"asset root", "asset library", "packs"}[from], func(t *testing.T) {
			te := newLibraryEngine(t, fstest.MapFS{
				sessionKey: {Data: []byte(sessionSrc)},
				// Loads first, by name: it needs no import for res.
				"global/lib/early/early.gs": {Data: []byte("package early\nfunc init() { res.run.Stats.Hits = 10 }\ntype Tick struct{}\nfunc (k *Tick) Update(dt) { res.run.Stats.Hits++ }\n")},
				"global/b.gs":               {Data: []byte("package behavior\nfunc Spawn(self) { res.Session.Lives = 7; res.Session.Hero = self }\n")},
			}, from)
			te.noErrors(t)
			if got, want := te.callOK(t, `func F() any { s := res.Session; return list{s.Lives, s.Name, s.Tint, s.At, s.Area.Max, s.Hero, s.Icon, s.Speed, res.run.Stats.Hits} }`),
				"[3 ann #ff000080 Vec2(0, 0) Vec2(0, 0) nil nil 0 10]"; got != want {
				t.Fatalf("start values %s, want %s", got, want)
			}
			te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
			te.e.AddRunner(game.StageSimulate, "tick", System("global/lib/early", "Tick"))
			te.behaviorEntity("global/b.gs", nil)
			gametest.StepUntil(t, te.e, 30, "the behavior writes", func() bool {
				return te.callOK(t, "func F() any { return res.Session.Lives }") == "7"
			})
			if got := te.callOK(t, `import "global/lib/session"
func F() any { return list{session.Lose(), res.Session.Lives, world.Alive(res.Session.Hero), res.run.Stats.Hits > 10} }`); got != "[6 6 true true]" {
				t.Fatalf("got %s", got)
			}
			te.noErrors(t)
		})
	}
}

// TestScriptResourceChecks: the compiler knows a declared resource.
func TestScriptResourceChecks(t *testing.T) {
	te := newLibraryEngine(t, fstest.MapFS{sessionKey: {Data: []byte(sessionSrc)}}, fromRoot)
	for src, want := range map[string]string{
		"res.Session.Lifes = 1":   "res.Session has no field Lifes",
		`res.Session.Lives = "a"`: "cannot use string as int in assignment",
		"res.Session = nil":       "cannot assign to res.Session (read-only)",
		"_ = res.Stats":           "has no field Stats",
	} {
		_, err := goscript.Compile("t.gs", []byte("package t\nfunc f() { "+src+" }\n"), te.rt.Env())
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error = %v, want %q", src, err, want)
		}
	}
}

// TestScriptResourceIdentity: a component and a resource with the same key
// and fields are two types, and two engines have a value each.
func TestScriptResourceIdentity(t *testing.T) {
	files := fstest.MapFS{"lib/twin/twin.gs": {Data: []byte("package twin\n// +game:component\ntype Twin struct { N int }\n")},
		"lib/other/other.gs": {Data: []byte("package other\n// +game:resource\ntype Twin struct { N int }\n")}}
	a, b := newLibraryEngine(t, files, fromRoot), newLibraryEngine(t, files, fromRoot)
	a.noErrors(t)
	b.noErrors(t)
	if got := a.callOK(t, "func F() any { res.Twin.N = 4; c := comp.Twin{N: 1}; return list{c, res.Twin, res.Twin.N, c.N} }"); got != "[comp.Twin res.Twin 4 1]" {
		t.Errorf("got %s", got)
	}
	if got := b.callOK(t, "func F() any { return res.Twin.N }"); got != "0" {
		t.Errorf("the second engine reads %s, want its own 0", got)
	}
}

// TestScriptResourceReload: a new version of the library, also one with other
// defaults, keeps the values; other fields are reported and need a restart.
func TestScriptResourceReload(t *testing.T) {
	te := newLibraryEngine(t, fstest.MapFS{sessionKey: {Data: []byte(sessionSrc)}}, fromRoot)
	te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
	gametest.Step(t, te.e, 3)
	te.callOK(t, "func F() any { res.Session.Lives = 9; return nil }")
	v2 := strings.ReplaceAll(sessionSrc, "return res.Session.Lives", "return -res.Session.Lives")
	v2 = strings.ReplaceAll(v2, "default=3", "default=5")
	lose := "import \"global/lib/session\"\nfunc F() any { return session.Lose() }"
	te.edit(sessionKey, v2, 10)
	gametest.StepUntil(t, te.e, 60, "v2 runs", func() bool { return strings.HasPrefix(te.callOK(t, lose), "-") })
	if got := te.callOK(t, "func F() any { l := res.Session.Lives; res.Session.Lives = 9; return l > 0 && l < 9 }"); got != "true" {
		t.Error("the reload reset the resource")
	}
	te.noErrors(t)

	te.edit(sessionKey, strings.Replace(v2, "Name string", "Title string", 1), 20)
	gametest.StepUntil(t, te.e, 60, "the report", func() bool { return len(te.errors) > 0 })
	if len(te.errors) != 1 || !strings.Contains(te.errors[0].Error(), "global/lib/session: resources changed: restart the game to apply") {
		t.Fatalf("errors %v", te.errors)
	}
	if got := te.callOK(t, "func F() any { return list{res.Session.Lives, res.Session.Name} }"); got != "[9 ann]" {
		t.Errorf("after a change of the fields: %s", got)
	}
}

// TestScriptResourceUnmount: the resource outlives its package's packs.
func TestScriptResourceUnmount(t *testing.T) {
	te := newLibraryEngine(t, fstest.MapFS{
		"temple/lib/runes/runes.gs": {Data: []byte("package runes\n// +game:resource\ntype Runes struct { N int }\n")},
	}, fromPacks)
	before := te.rt.ResourceValues()
	sc := te.e.Assets().NewScope("temple")
	ld := te.e.LoadPackage(sc, "temple")
	gametest.StepUntil(t, te.e, 60, "temple loads", ld.Done)
	te.callOK(t, "func F() any { res.Runes.N = 4; return nil }")
	sc.Release()
	gametest.Step(t, te.e, 2)
	if got := te.callOK(t, "func F() any { return res.Runes.N }"); got != "4" {
		t.Errorf("after the unmount: %s, want 4", got)
	}
	ld = te.e.LoadPackage(te.e.Assets().NewScope("temple 2"), "temple")
	gametest.StepUntil(t, te.e, 60, "temple loads again", ld.Done)
	if got := te.callOK(t, "func F() any { return res.Runes.N }"); got != "4" {
		t.Errorf("after the remount: %s, want 4", got)
	}
	te.rt.SetResourceValues(before)
	if got := te.callOK(t, "func F() any { return res.Runes.N }"); got != "0" {
		t.Errorf("reset to the start: %s, want 0, not the value at the remount", got)
	}
	te.noErrors(t)
}

// TestResourceValues: the values go back to a copy taken before, and a
// resource declared since then to what its library's init left.
func TestResourceValues(t *testing.T) {
	te := newLibraryEngine(t, fstest.MapFS{
		sessionKey:                  {Data: []byte(sessionSrc)},
		"temple/lib/runes/runes.gs": {Data: []byte("package runes\n// +game:resource\ntype Runes struct { N int }\nfunc init() { res.Runes.N = 2 }\n")},
	}, fromPacks)
	te.callOK(t, "func F() any { res.Session.Lives = 5; return nil }")
	before := te.rt.ResourceValues()
	ld := te.e.LoadPackage(te.e.Assets().NewScope("temple"), "temple")
	gametest.StepUntil(t, te.e, 60, "temple loads", ld.Done)
	te.callOK(t, "func F() any { res.Session.Lives = 0; res.Session.At = vec2(1, 2); res.Runes.N = 8; return nil }")
	te.rt.SetResourceValues(before)
	if got := te.callOK(t, "func F() any { return list{res.Session.Lives, res.Session.At, res.Runes.N} }"); got != "[5 Vec2(0, 0) 2]" {
		t.Errorf("got %s", got)
	}
	te.noErrors(t)
}
