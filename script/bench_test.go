package script

import (
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/tween"
	"github.com/weakpixel/engine/xmath"
)

// The movement system, in script and in Go, over 1000 entities: the cost
// of a script query loop with two component reads, a vector multiply-add
// and a component write per entity.

const benchMove = `package system
func Update(dt) {
	for e := range world.Query(comp.Transform, comp.test.Vel) {
		e.Transform.Pos += e.test.Vel.V * dt
	}
}
`

func benchWorld(b *testing.B) *testEngine {
	te := newTestEngine(&testing.T{}, map[string]string{"move.gs": benchMove})
	b.Cleanup(func() { te.e.Close() })
	for i := range 1000 {
		te.w.NewEntity(gfx.Transform{Pos: xmath.V(float32(i), 0)}, tVel{V: xmath.V(1, 2)})
	}
	return te
}

func BenchmarkMove1000(b *testing.B) {
	te := benchWorld(b)
	sys := System("move.gs")
	ctx := te.ctx()
	sys.(game.Initializer).Init(ctx)
	b.ReportAllocs()
	for b.Loop() {
		sys.Run(ctx)
	}
}

func BenchmarkNativeMove1000(b *testing.B) {
	te := benchWorld(b)
	view := ecs.NewView2[gfx.Transform, tVel](te.w)
	const dt = 0.5
	b.ReportAllocs()
	for b.Loop() {
		for _, c := range view.Each() {
			c.Comp1.Pos = c.Comp1.Pos.Add(c.Comp2.V.Mul(dt))
		}
	}
}

// BenchmarkBehaviors1000 is BenchmarkMove1000 as a behavior: one Update
// call per entity, with a parameter swapped in.
func BenchmarkBehaviors1000(b *testing.B) {
	_, r, ctx := behaviorWorld(b, 1000, `
var Speed = 1.0
func Update(self, dt) {
	self.Transform.Pos += self.test.Vel.V * dt * Speed
}
`)
	b.ReportAllocs()
	for b.Loop() {
		r.Run(ctx)
	}
}

// BenchmarkTweenStart starts and completes one tween per iteration: from
// Go with the typed engine lens, from a script on a field with an engine
// lens (comp.Transform.Pos shares tween.Pos), and from a script on a field
// without one (comp.test.Vel.V, a tween.FieldLens). The difference between
// go and script-engine-lens is the script call and the argument checks;
// between the two script cases, the lens kind.
func BenchmarkTweenStart(b *testing.B) {
	te := newTestEngine(&testing.T{}, nil)
	b.Cleanup(func() { te.e.Close() })
	e := te.w.NewEntity(gfx.Transform{}, tVel{})
	tw := te.e.Tweens()
	b.Run("go", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			tw.Complete(tween.To(tw, e, tween.Pos, xmath.V(1, 1), 0.5).Ease(tween.OutBack).ID())
			tw.Update(0, 0)
		}
	})
	for _, c := range []struct{ name, field string }{
		{"script-engine-lens", "comp.Transform.Pos"},
		{"script-field-lens", "comp.test.Vel.V"},
	} {
		b.Run(c.name, func(b *testing.B) {
			m := te.load(&testing.T{}, "func f(e) { tween.Complete(tween.To(e, "+c.field+", vec2(1, 1), 0.5).Ease(tween.OutBack)) }")
			f := m.Func("f")
			ctx := te.ctx()
			args := []goscript.Value{te.entity(e)}
			res := make([]goscript.Value, 1)
			b.ReportAllocs()
			for b.Loop() {
				te.rt.begin(ctx)
				if _, err := f.Call(args, res); err != nil {
					b.Fatal(err)
				}
				te.rt.end()
				tw.Update(0, 0)
			}
		})
	}
}
