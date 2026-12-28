package script

import (
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/xmath"
)

func TestValues(t *testing.T) {
	te := newTestEngine(t, nil)
	tests := []struct{ name, body, want string }{
		{"vec2", "v := vec2(3, 4); return v, v.X, v.Len(), v.Norm()", "Vec2(3, 4) 3 5 Vec2(0.6, 0.8)"},
		{"vec2 ops", "a, b := vec2(1, 2), Vec2{X: 3, Y: 4}; return a + b, b - a, a * 2, 2 * a, b / 2, -a, a.Dot(b)", "Vec2(4, 6) Vec2(2, 2) Vec2(2, 4) Vec2(2, 4) Vec2(1.5, 2) Vec2(-1, -2) 11"},
		{"vec2 set", "v := vec2(1, 2); v.X = 5; v.Y += 1; return v, v == vec2(5, 3)", "Vec2(5, 3) true"},
		{"color", "c := rgba(255, 128, 0, 255); c.A = 16; return c, c.R, c.G", "#ff800010 255 128"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := te.load(t, "func f() {\n"+tt.body+"\n}")
			res, err := te.call(t, m, "f")
			if err != nil {
				t.Fatal(err)
			}
			if got := format(res); got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestComponents(t *testing.T) {
	te := newTestEngine(t, nil)
	other := te.w.NewEntity(tTag{})
	e := te.w.NewEntity(
		gfx.Transform{Pos: xmath.V(1, 2)},
		tVel{V: xmath.V(10, 0)},
		tHealth{HP: 3, Max: 5, Name: "bat", Target: other, Box: tRect{Max: xmath.V(4, 4)}, Small: 250},
	)
	m := te.load(t, `
func read(e) {
	h := e.test.Health
	return e.Transform.Pos, h.HP, h.Name, h.Dead, h.Target == nil, h.Box.Max, h.Small, e.test.Tag == nil
}

func move(e, dt) {
	e.Transform.Pos += e.test.Vel.V * dt
	e.Transform.Pos.Y = 7
	h := e.test.Health
	h.HP--
	h.Name += "!"
	h.Dead = true
	h.Tint = rgba(1, 2, 3, 4)
	h.Box.Min.X = 2
	h.Small += 10
	h.Target = nil
}

func tag(e) { e.test.Tag = comp.test.Tag{} }

func replace(e) { e.test.Vel = comp.test.Vel{V: vec2(0, 1), Spin: 2} }

func copyFrom(dst, src) { dst.test.Vel = src.test.Vel }
`)
	res, err := te.call(t, m, "read", te.entity(e))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := format(res), `Vec2(1, 2) 3 bat false false Vec2(4, 4) 250 true`; got != want {
		t.Fatalf("read: got %s, want %s", got, want)
	}

	if _, err := te.call(t, m, "move", te.entity(e), goscript.Float(0.5)); err != nil {
		t.Fatal(err)
	}
	tr := ecs.GetComp[gfx.Transform](te.w, e)
	h := ecs.GetComp[tHealth](te.w, e)
	if tr.Pos != xmath.V(6, 7) || h.HP != 2 || h.Name != "bat!" || !h.Dead || h.Tint != gfx.RGBA(1, 2, 3, 4) ||
		h.Box.Min.X != 2 || h.Small != 4 || h.Target != (ecs.Entity{}) {
		t.Fatalf("after move: %+v %+v", tr, h)
	}

	if _, err := te.call(t, m, "tag", te.entity(e)); err != nil {
		t.Fatal(err)
	}
	if !ecs.HasComp[tTag](te.w, e) {
		t.Fatal("tag was not added")
	}
	if _, err := te.call(t, m, "replace", te.entity(e)); err != nil {
		t.Fatal(err)
	}
	if v := ecs.GetComp[tVel](te.w, e); *v != (tVel{V: xmath.V(0, 1), Spin: 2}) {
		t.Fatalf("replaced Vel = %+v", v)
	}
	e2 := te.w.NewEntity(tTag{})
	if _, err := te.call(t, m, "copyFrom", te.entity(e2), te.entity(e)); err != nil {
		t.Fatal(err)
	}
	if v := ecs.GetComp[tVel](te.w, e2); v.Spin != 2 {
		t.Fatalf("copied Vel = %+v", v)
	}
}

func TestComponentErrors(t *testing.T) {
	te := newTestEngine(t, nil)
	e := te.w.NewEntity(tHealth{}, tTag{})
	dead := te.w.NewEntity(tTag{})
	te.w.DeleteEntity(dead)
	m := te.load(t, `
var kept any

func keep(e) { kept = e.test.Health }
func useKept() { return kept.HP }
func id(v) { return v }
func f(e, dead, which) {
	switch which {
	case 0: return e.test.Health.Hidden
	case 1: e.test.Health.HP = "x"
	case 2: e.test.Health = nil
	case 3: e.test.Health = comp.test.Vel{}
	case 4: return dead.test.Health
	case 5: e.test.Health.Tint = 3
	case 6: e.test.Health.Box = vec2(1, 1)
	case 7: return comp.test.Health{HP: id("x")}
	case 8: e.test.Health.Target = 1
	}
}
`)
	if _, err := te.call(t, m, "keep", te.entity(e)); err != nil {
		t.Fatal(err)
	}
	tests := []string{
		"field comp.test.Health.Hidden ([]int) is not reachable from scripts",
		"cannot use string as int in field comp.test.Health.HP",
		"cannot assign nil to comp.test.Health: use world.Remove(e, comp.test.Health)",
		"cannot use comp.test.Vel as comp.test.Health",
		"stale entity",
		"cannot use int as Color in field comp.test.Health.Tint",
		"cannot use Vec2 as script.tRect in field comp.test.Health.Box",
		"comp.test.Health{HP: ...}: cannot use string as int in field comp.test.Health.HP",
		"cannot use int as Entity in field comp.test.Health.Target",
	}
	for i, want := range tests {
		_, err := te.call(t, m, "f", te.entity(e), te.entity(dead), goscript.Int(int64(i)))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("case %d: error %v, want %q", i, err, want)
		}
	}
	_, err := te.call(t, m, "useKept")
	if err == nil || !strings.Contains(err.Error(), "stale reference to comp.test.Health") {
		t.Fatalf("kept reference: %v", err)
	}
}
