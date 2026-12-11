package script

import (
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/xmath"
)

const moverV1 = `package system
var ticks = 0

func Init() {
	print("init v1")
	world.Spawn(comp.Transform{}, comp.test.Vel{V: vec2(10, 0)})
}

func Update(dt) {
	ticks++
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
	te := newTestEngine(t, map[string]string{"mover.gs": moverV1})
	ecs.SetResource(te.w, &tSettings{Speed: 1}) // Go owns the resource; scripts write its fields
	te.e.AddRunner(game.StageSimulate, "mover.gs", System("mover.gs"))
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
	te.edit("mover.gs", "package system\nfunc Update(dt) { x := }", 10)
	gametest.Step(t, te.e, 2)
	if s.Level != 5 || len(te.errors) == 0 || !strings.Contains(te.errors[0].Error(), "mover.gs:2:") {
		t.Fatalf("after a broken edit: Level %d, errors %v", s.Level, te.errors)
	}
	te.errors = nil

	// A good edit loads the new version: fresh vars, Init again.
	te.edit("mover.gs", strings.ReplaceAll(moverV1, "v1", "v2"), 20)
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
		"fail.gs": "package system\nfunc Update(dt) { panic(\"boom\") }",
		"bad.gs":  "package system\nfunc Update(dt) { x := }",
	})
	te.e.AddRunner(game.StageSimulate, "fail.gs", System("fail.gs"))
	te.e.AddRunner(game.StageSimulate, "bad.gs", System("bad.gs"))
	te.e.AddRunner(game.StageSimulate, "missing.gs", System("missing.gs"))
	gametest.Step(t, te.e, 2)
	var msgs []string
	for _, err := range te.errors {
		msgs = append(msgs, err.Error())
	}
	all := strings.Join(msgs, "\n")
	for _, want := range []string{"fail.gs:2:24: goscript: panic: boom", "bad.gs:2:", "missing.gs"} {
		if !strings.Contains(all, want) {
			t.Errorf("errors do not mention %q:\n%s", want, all)
		}
	}
	if strings.Count(all, "bad.gs:2:") != 1 {
		t.Errorf("a load error should be reported once:\n%s", all)
	}
	if strings.Count(all, "panic: boom") != 2 {
		t.Errorf("the failing Update should run every tick:\n%s", all)
	}
}

func TestInstallPanics(t *testing.T) {
	te := newTestEngine(t, nil)
	mustPanic(t, "script: Install called twice for this Engine", func() { Install(te.e, Config{}) })
	e := game.New(game.Config{NoAudio: true, InlineAssets: true})
	t.Cleanup(e.Close)
	e.AddRunner(game.StageSimulate, "x.gs", System("x.gs"))
	mustPanic(t, "script: Install was not called for this Engine", func() { _ = e.Update() })
}
