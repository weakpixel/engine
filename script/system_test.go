package script

import (
	"fmt"
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/xmath"
)

// moverKey is the library of the mover system in the tests.
const moverKey = "global/lib/mover/mover.gs"

const moverV1 = `package mover

var ticks = 0

type Mover struct {
	steps int
}

func (m *Mover) Init() {
	print("init v1")
	world.Spawn(comp.Transform{}, comp.test.Vel{V: vec2(10, 0)})
}

func (m *Mover) Update(dt) {
	ticks++
	m.steps++
	s := res.Settings
	for e := range world.Query(comp.Transform, comp.test.Vel) {
		e.Transform.Pos += e.test.Vel.V * dt * s.Speed
		if e.Transform.Pos.X > 1000 {
			world.Despawn(e)
		}
	}
	s.Level = ticks
}
`

func TestSystem(t *testing.T) {
	te := newTestEngine(t, map[string]string{moverKey: moverV1})
	ecs.SetResource(te.w, &tSettings{Speed: 1}) // Go owns the resource; scripts write its fields
	te.e.AddRunner(game.StageSimulate, "mover", System("global/lib/mover", "Mover"))
	gametest.Step(t, te.e, 3)
	if len(te.errors) > 0 {
		t.Fatal(te.errors)
	}
	s := ecs.GetResource[tSettings](te.w)
	if s.Level != 3 {
		t.Fatalf("Level %d after 3 ticks, want 3", s.Level)
	}
	var pos xmath.Vec2
	n := 0
	for _, c := range te.w.Query(ecs.RegisterComp[gfx.Transform](), ecs.RegisterComp[tVel]()).Each() {
		pos = c[0].(*gfx.Transform).Pos
		n++
	}
	if n != 1 || pos.X <= 0 || pos.Y != 0 {
		t.Fatalf("%d movers at %v", n, pos)
	}

	// A broken edit keeps the running version and reports the error.
	te.edit(moverKey, "package mover\nfunc Update(dt) { x := }", 10)
	gametest.Step(t, te.e, 2)
	if s.Level != 5 || len(te.errors) == 0 || !strings.Contains(te.errors[0].Error(), "mover.gs:2:") {
		t.Fatalf("after a broken edit: Level %d, errors %v", s.Level, te.errors)
	}
	te.errors = nil

	// A good edit loads the new version: fresh vars, Init again.
	te.edit(moverKey, strings.ReplaceAll(moverV1, "v1", "v2"), 20)
	gametest.StepUntil(t, te.e, 10, "the new version runs", func() bool { return strings.Contains(te.out.String(), "init v2") })
	if len(te.errors) > 0 {
		t.Fatal(te.errors)
	}
	s = ecs.GetResource[tSettings](te.w)
	gametest.Step(t, te.e, 1)
	if s.Level > 2 {
		t.Fatalf("Level %d: top-level vars were not reset", s.Level)
	}
	n = 0
	for range te.w.Query(ecs.RegisterComp[tVel]()).Each() {
		n++
	}
	if n != 2 {
		t.Fatalf("%d movers after the second Init, want 2", n)
	}
}

func TestSystemErrors(t *testing.T) {
	te := newTestEngine(t, map[string]string{
		"global/lib/fail/fail.gs": "package fail\ntype Fail struct{}\nfunc (f *Fail) Update(dt) { panic(\"boom\") }",
		"global/lib/bad/bad.gs":   "package bad\ntype Bad struct{}\nfunc (b *Bad) Update(dt) { x := }",
		"global/lib/bare/bare.gs": "package bare\ntype Bare struct{ n int }\nfunc (b *Bare) Other() {}",
		"old.gs":                  "package system\nfunc Update(dt) {}",
	})
	te.e.AddRunner(game.StageSimulate, "fail", System("global/lib/fail", "Fail"))
	te.e.AddRunner(game.StageSimulate, "bad", System("global/lib/bad", "Bad"))
	te.e.AddRunner(game.StageSimulate, "bare", System("global/lib/bare", "Bare"))
	te.e.AddRunner(game.StageSimulate, "notype", System("global/lib/bare", "Nope"))
	te.e.AddRunner(game.StageSimulate, "missing", System("global/lib/missing", "Missing"))
	gametest.Step(t, te.e, libraryWaitTicks+5)
	var msgs []string
	for _, err := range te.errors {
		msgs = append(msgs, err.Error())
	}
	all := strings.Join(msgs, "\n")
	for _, want := range []string{
		"fail.gs:3:", "goscript: panic: boom",
		"bad.gs:3:",
		"global/lib/bare.Bare: has no Init or Update method",
		"global/lib/bare.Nope: library global/lib/bare has no struct type Nope",
		"global/lib/missing.Missing: library global/lib/missing is not loaded",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("errors do not mention %q:\n%s", want, all)
		}
	}
	if strings.Count(all, "bad.gs:3:") != 1 {
		t.Errorf("a load error should be reported once:\n%s", all)
	}
	if got := strings.Count(all, "panic: boom"); got != libraryWaitTicks+5 {
		t.Errorf("the failing Update should run every tick: %d times\n%s", got, all)
	}
	if got := strings.Count(all, "is not loaded"); got != 1 {
		t.Errorf("a missing library is reported once, not %d times:\n%s", got, all)
	}
}

func TestPackageSystemRemoved(t *testing.T) {
	te := newTestEngine(t, map[string]string{"old.gs": "package system\nfunc Update(dt) {}"})
	te.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
	te.behaviorEntity("old.gs", nil)
	gametest.StepUntil(t, te.e, 20, "the error", func() bool { return len(te.errors) > 0 })
	if got := te.errors[0].Error(); !strings.Contains(got, "old.gs: package system: script systems are struct types in a library, see script.System") {
		t.Fatalf("error = %q", got)
	}
}

// TestStructSystemState checks that two systems of one type have a value
// each and share the library's vars, and that value receivers work on a
// copy.
func TestStructSystemState(t *testing.T) {
	te := newTestEngine(t, map[string]string{"global/lib/count/count.gs": `package count

var total = 0

type Counter struct{ n int }

func (c *Counter) Update(dt) { c.n++; total++; print("c", c.n, total) }

type Peek struct{ n int }

func (p Peek) Update(dt) { p.n += 10; print("peek", p.n, total) }
`})
	te.e.AddRunner(game.StageSimulate, "a", System("global/lib/count", "Counter"))
	b := game.NewScene("b", game.SceneOptions{UpdateBelow: true})
	b.AddRunner(game.StageSimulate, "b", System("global/lib/count", "Counter"))
	te.e.AddRunner(game.StageSimulate, "peek", System("global/lib/count", "Peek"))
	te.e.Push(b)
	gametest.Step(t, te.e, 4)
	if len(te.errors) > 0 {
		t.Fatal(te.errors)
	}
	shared := false
	for _, line := range strings.Split(te.out.String(), "\n") {
		var n, total int
		if _, err := fmt.Sscanf(line, "c %d %d", &n, &total); err == nil {
			if n > 4 {
				t.Errorf("a counter ran %d times in 4 ticks: values are shared:\n%s", n, te.out.String())
			}
			shared = shared || total > n
		}
	}
	if !shared {
		t.Errorf("the library var total never passed one counter:\n%s", te.out.String())
	}
	if !strings.Contains(te.out.String(), "peek 10 ") || strings.Contains(te.out.String(), "peek 20") {
		t.Errorf("a value receiver kept its change:\n%s", te.out.String())
	}
}

func TestInstallPanics(t *testing.T) {
	te := newTestEngine(t, nil)
	mustPanic(t, "script: Install called twice for this Engine", func() { Install(te.e, Config{}) })
	e := game.New(game.Config{NoAudio: true, InlineAssets: true})
	t.Cleanup(e.Close)
	e.AddRunner(game.StageSimulate, "x", System("global/lib/x", "X"))
	mustPanic(t, "script: Install was not called for this Engine", func() { _ = e.Update() })
}

// TestStructSystemPackages checks a system whose package mounts after the
// system started: it waits, runs once the library is loaded, stops while
// the package is unmounted, and starts over with a fresh value and Init
// when it mounts again.
func TestStructSystemPackages(t *testing.T) {
	files := libraryFS(t, map[string]string{
		"temple/lib/bell/bell.gs": `package bell

type Bell struct{ rung int }

func (b *Bell) Init()   { print("bell init") }
func (b *Bell) Update(dt) { b.rung++; print("bell", b.rung) }
`,
	})
	te := newLibraryEngine(t, files, fromPacks)
	te.e.AddRunner(game.StageSimulate, "bell", System("temple/lib/bell", "Bell"))
	gametest.Step(t, te.e, 5)
	if te.out.Len() != 0 || len(te.errors) != 0 {
		t.Fatalf("the system ran before its package mounted: %q, %v", te.out.String(), te.errors)
	}

	sc := te.e.Assets().NewScope("temple")
	te.e.LoadPackage(sc, "temple")
	gametest.StepUntil(t, te.e, 60, "the bell rings", func() bool { return strings.Contains(te.out.String(), "bell 2\n") })
	if strings.Count(te.out.String(), "bell init") != 1 {
		t.Errorf("Init should run once:\n%s", te.out.String())
	}

	sc.Release()
	gametest.Step(t, te.e, 2)
	te.out.Reset()
	gametest.Step(t, te.e, 3)
	if te.out.Len() != 0 {
		t.Fatalf("the system ran after the unmount:\n%s", te.out.String())
	}

	te.e.LoadPackage(te.e.Assets().NewScope("temple 2"), "temple")
	gametest.StepUntil(t, te.e, 60, "the bell rings again", func() bool { return strings.Contains(te.out.String(), "bell 1\n") })
	if !strings.Contains(te.out.String(), "bell init") {
		t.Errorf("a remount should call Init again:\n%s", te.out.String())
	}
	if len(te.errors) > 0 {
		t.Fatal(te.errors)
	}
}
