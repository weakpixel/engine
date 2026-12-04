package script

import (
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/xmath"
)

const allocSrc = `
func fields(e, dt) {
	t := e.gfx.Transform
	t.Pos += e.test.Vel.V * dt
	t.Rot = t.Rot + 0.1
	h := e.test.Health
	h.HP++
	h.Box.Min.X += 1
	return h.HP, h.Name, h.Tint, e.test.Tag == nil
}

func loop(dt) {
	n := 0
	for e := range world.Query(gfx.Transform, test.Vel).Without(test.Tag) {
		e.gfx.Transform.Pos += e.test.Vel.V * dt
		n++
	}
	return n
}

func resource() {
	s := world.test.Settings
	s.Level++
	return s.Speed * 2
}

func values() {
	v := vec2(1, 2)
	c := rgba(1, 2, 3, 4)
	c.A = 9
	return (v + Vec2{X: 1}).Len(), c
}
`

func TestAllocsZero(t *testing.T) {
	te := newTestEngine(t, nil)
	var e ecs.Entity
	for i := range 1000 {
		vals := []any{gfx.Transform{Pos: xmath.V(float32(i), 0)}, tVel{V: xmath.V(1, 2)}, tHealth{Name: "x"}}
		if i%10 == 0 {
			vals = append(vals, tTag{})
		}
		e = te.w.NewEntity(vals...)
	}
	ecs.SetResource(te.w, &tSettings{Speed: 1})
	m := te.load(t, allocSrc)
	ctx := te.ctx()
	res := make([]goscript.Value, 4)
	tests := []struct {
		name string
		fn   string
		args []goscript.Value
	}{
		{"component fields and vector math", "fields", []goscript.Value{te.entity(e), goscript.Float(0.5)}},
		{"query loop over 900 entities", "loop", []goscript.Value{goscript.Float(0.5)}},
		{"resource fields", "resource", nil},
		{"Vec2 and Color values", "values", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := m.Func(tt.fn)
			run := func() {
				te.rt.begin(ctx)
				_, err := f.Call(tt.args, res)
				te.rt.end()
				if err != nil {
					t.Fatal(err)
				}
			}
			run() // warm up: query cache, cursor slots
			if n := testing.AllocsPerRun(50, run); n != 0 {
				t.Fatalf("%v allocs per call, want 0", n)
			}
		})
	}
}

func TestAllocsSystemRun(t *testing.T) {
	te := newTestEngine(t, map[string]string{"s.gs": `
func Update(dt) {
	for e := range world.Query(gfx.Transform, test.Vel) {
		e.gfx.Transform.Pos += e.test.Vel.V * dt
	}
}
`})
	for range 100 {
		te.w.NewEntity(gfx.Transform{}, tVel{V: xmath.V(1, 0)})
	}
	sys := System("s.gs")
	ctx := te.ctx()
	sys.(game.Initializer).Init(ctx)
	sys.Run(ctx)
	if n := testing.AllocsPerRun(50, func() { sys.Run(ctx) }); n != 0 {
		t.Fatalf("%v allocs per Run, want 0", n)
	}
	if len(te.errors) > 0 {
		t.Fatal(te.errors)
	}
}
