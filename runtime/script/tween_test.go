package script

import (
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/hierarchy"
	"github.com/weakpixel/engine/runtime/tween"
	"github.com/weakpixel/engine/xmath"
)

// runTweens advances the engine's tweens by n steps of 0.25 s, as the
// tween system does, outside any script call.
func (te *testEngine) runTweens(n int) {
	for range n {
		te.e.Tweens().Update(0.25, 0.25)
	}
	te.ctx().Commands.Apply(te.w)
}

func TestTweenFieldValues(t *testing.T) {
	te := newTestEngine(t, nil)
	m := te.load(t, `
func names() {
	return comp.Transform.Pos, comp.test.Health.Box.Min, comp.Parent.Local.Pos, comp.Transform.Pos.X
}
func same() { return comp.test.Vel.V == comp.test.Vel.V }
`)
	res, err := te.call(t, m, "names")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := format(res), "comp.Transform.Pos comp.test.Health.Box.Min comp.Parent.Local.Pos comp.Transform.Pos.X"; got != want {
		t.Errorf("names = %q, want %q", got, want)
	}
	if res, err := te.call(t, m, "same"); err != nil || format(res) != "true" {
		t.Errorf("a field value is not cached: %v, %v", res, err)
	}
}

func TestTweenMovesFields(t *testing.T) {
	tests := []struct {
		name, call string
		check      func(w *ecs.World, e ecs.Entity) bool
	}{
		{"built-in lens", "tween.To(e, comp.Transform.Pos, vec2(10, 20), 1)", func(w *ecs.World, e ecs.Entity) bool {
			return ecs.GetComp[gfx.Transform](w, e).Pos == xmath.V(10, 20)
		}},
		{"field lens, Vec2", "tween.To(e, comp.test.Vel.V, vec2(4, 0), 1)", func(w *ecs.World, e ecs.Entity) bool {
			return ecs.GetComp[tVel](w, e).V == xmath.V(4, 0)
		}},
		{"field lens, float", "tween.To(e, comp.test.Vel.Spin, 2, 1).Ease(tween.OutBack)", func(w *ecs.World, e ecs.Entity) bool {
			return ecs.GetComp[tVel](w, e).Spin == 2
		}},
		{"field lens, Color", "tween.To(e, comp.test.Health.Tint, rgba(255, 0, 0, 0), 1)", func(w *ecs.World, e ecs.Entity) bool {
			return ecs.GetComp[tHealth](w, e).Tint == gfx.RGBA(255, 0, 0, 0)
		}},
		{"nested field", "tween.To(e, comp.test.Health.Box.Max, vec2(3, 3), 1)", func(w *ecs.World, e ecs.Entity) bool {
			h := ecs.GetComp[tHealth](w, e)
			return h.Box.Max == xmath.V(3, 3) && h.HP == 7
		}},
		{"one coordinate", "tween.To(e, comp.test.Vel.V.Y, 5, 1)", func(w *ecs.World, e ecs.Entity) bool {
			return ecs.GetComp[tVel](w, e).V == xmath.V(1, 5)
		}},
		{"from, relative", "tween.From(e, comp.test.Vel.V, vec2(10, 0), 1).Relative()", func(w *ecs.World, e ecs.Entity) bool {
			return ecs.GetComp[tVel](w, e).V == xmath.V(1, 0)
		}},
		{"yoyo", "tween.To(e, comp.test.Vel.Spin, 9, 0.5).Yoyo().Repeat(1)", func(w *ecs.World, e ecs.Entity) bool {
			return ecs.GetComp[tVel](w, e).Spin == 0
		}},
		{"child position", "tween.To(e, comp.Parent.Local.Pos, vec2(0, -8), 1)", func(w *ecs.World, e ecs.Entity) bool {
			return ecs.GetComp[hierarchy.Parent](w, e).Local.Pos == xmath.V(0, -8)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			te := newTestEngine(t, nil)
			e := te.w.NewEntity(gfx.Transform{}, tVel{V: xmath.V(1, 0)}, tHealth{HP: 7}, hierarchy.Parent{})
			m := te.load(t, "func f(e) { return "+tt.call+" }")
			res, err := te.call(t, m, "f", te.entity(e))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(format(res), "Tween(") {
				t.Errorf("result %q, want a Tween", format(res))
			}
			te.runTweens(4)
			if !tt.check(te.w, e) || te.e.Tweens().Len() != 0 {
				t.Errorf("after the tween: running %d, components %+v %+v", te.e.Tweens().Len(), *ecs.GetComp[tVel](te.w, e), *ecs.GetComp[tHealth](te.w, e))
			}
		})
	}
}

// A script tween on a field with an engine lens shares that lens, so it
// and a Go tween overwrite each other.
func TestTweenOverwritesGoTween(t *testing.T) {
	te := newTestEngine(t, nil)
	e := te.w.NewEntity(gfx.Transform{})
	goTween := tween.To(te.e.Tweens(), e, tween.Pos, xmath.V(100, 0), 1).ID()
	te.runTweens(1)
	m := te.load(t, "func f(e) { tween.To(e, comp.Transform.Pos, vec2(0, 100), 1) }")
	if _, err := te.call(t, m, "f", te.entity(e)); err != nil {
		t.Fatal(err)
	}
	te.runTweens(1)
	if te.e.Tweens().Running(goTween) || te.e.Tweens().Len() != 1 {
		t.Errorf("the script tween did not overwrite the Go tween (running %d)", te.e.Tweens().Len())
	}
}

func TestTweenControl(t *testing.T) {
	te := newTestEngine(t, nil)
	e := te.w.NewEntity(gfx.Transform{}, tVel{})
	m := te.load(t, `
var done = 0
var a any
var b any
func start(e) {
	a = tween.To(e, comp.test.Vel.Spin, 1, 1).OnDone(func() { done++ })
	b = tween.To(e, comp.Transform.Rot, 1, 1).Delay(0.5).Speed(2).Unscaled()
	return tween.Sequence(a, b)
}
func complete(e) { tween.Complete(a); return done, a.Running(), b.Running() }
func pause(e) { tween.Pause(b); tween.Resume(b); tween.Kill(b); return b.Running() }
func again(e) {
	a = tween.To(e, comp.test.Vel.V, vec2(1, 1), 1).Additive().DespawnOnDone()
	tween.KillEntity(e)
	return a.Running(), done
}
func finish(e) {
	tween.To(e, comp.test.Vel.Spin, 5, 0.5).OnDone(func() { done = done + 10 })
}
func count(e) { return done }
`)
	steps := []struct {
		fn, want string
	}{
		{"start", "Tween("},
		{"complete", "1 false true"},
		{"pause", "false"},
		{"again", "false 1"},
	}
	for _, s := range steps {
		res, err := te.call(t, m, s.fn, te.entity(e))
		if err != nil || !strings.HasPrefix(format(res), s.want) {
			t.Fatalf("%s() = %q, %v; want %q", s.fn, format(res), err, s.want)
		}
	}
	// OnDone from the tween system, outside a script call.
	if _, err := te.call(t, m, "finish", te.entity(e)); err != nil {
		t.Fatal(err)
	}
	te.runTweens(2)
	if res, _ := te.call(t, m, "count", te.entity(e)); format(res) != "11" || len(te.errors) != 0 {
		t.Errorf("done = %s, errors %v; want 11", format(res), te.errors)
	}
	if !te.w.IsAlive(e) {
		t.Error("DespawnOnDone of a killed tween despawned the entity")
	}
}

func TestTweenErrors(t *testing.T) {
	te := newTestEngine(t, nil)
	e := te.w.NewEntity(gfx.Transform{}, tHealth{})
	gone := te.w.NewEntity()
	te.w.DeleteEntity(gone)
	tests := []struct{ name, body, want string }{
		{"int field", "tween.To(e, comp.test.Health.HP, 1, 1)", "tween.To: cannot tween comp.test.Health.HP: it is a int"},
		{"whole struct", "tween.To(e, comp.test.Health.Box, 1, 1)", "cannot tween comp.test.Health.Box: it is a script.tRect"},
		{"wrong value", "tween.To(e, comp.test.Health.Tint, vec2(1, 1), 1)", "cannot use Vec2 as Color for comp.test.Health.Tint"},
		{"wrong built-in value", `tween.To(e, comp.Transform.Pos, "x", 1)`, "cannot use string as Vec2 for comp.Transform"},
		{"type, not field", "tween.To(e, comp.Transform, vec2(1, 1), 1)", "argument 2: want a component field such as comp.Transform.Pos, got type"},
		{"field of a non-struct", "x := comp.test.Health.HP.X", "comp.test.Health.HP has no field X"},
		{"dead entity", "tween.To(gone, comp.Transform.Pos, vec2(1, 1), 1)", "tween.To: stale entity"},
		{"bad ease", "tween.To(e, comp.Transform.Pos, vec2(1, 1), 1).Ease(3)", "Tween.Ease: argument 1: want an ease such as tween.OutBack, got int"},
		{"negative speed", "tween.To(e, comp.Transform.Pos, vec2(1, 1), 1).Speed(-1)", "Tween.Speed: negative speed -1"},
		{"not a tween", "tween.Kill(1)", "tween.Kill: argument 1: want Tween, got int"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := te.load(t, "func f(e, gone) {\n"+tt.body+"\n}")
			_, err := te.call(t, m, "f", te.entity(e), te.entity(gone))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
	prog, err := goscript.Compile("t.gs", testScript("t.gs", "func f() { return comp.Transform.Nope }"), te.rt.Env())
	if err == nil || !strings.Contains(err.Error(), "type comp.Transform has no field Nope") {
		t.Errorf("compile error = %v", err)
	}
	_ = prog
}

// Starting, configuring and ending a tween from a script allocates
// nothing once the field values, lenses and pools exist.
func TestAllocsTween(t *testing.T) {
	te := newTestEngine(t, nil)
	e := te.w.NewEntity(gfx.Transform{}, tVel{})
	m := te.load(t, `
func f(e) {
	a := tween.To(e, comp.test.Vel.V, vec2(1, 1), 0.5).Ease(tween.OutBack).Yoyo().Repeat(1).Delay(0.1)
	b := tween.To(e, comp.Transform.Pos, vec2(1, 1), 0.5).Relative()
	tween.Sequence(a, b)
	tween.Complete(a)
	tween.Kill(b)
	return a.Running()
}
`)
	f := m.Func("f")
	ctx := te.ctx()
	args := []goscript.Value{te.entity(e)}
	res := make([]goscript.Value, 1)
	run := func() {
		te.rt.begin(ctx)
		_, err := f.Call(args, res)
		te.rt.end()
		if err != nil {
			t.Fatal(err)
		}
		te.e.Tweens().Update(0, 0)
	}
	for range 10 {
		run()
	}
	if n := testing.AllocsPerRun(100, run); n != 0 {
		t.Fatalf("%v allocs per call, want 0", n)
	}
}
