package script

import (
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/xmath"
)

// The movement system, in script and in Go, over 1000 entities: the cost
// of a script query loop with two component reads, a vector multiply-add
// and a component write per entity.

const benchMove = `
func Update(dt) {
	for e := range world.Query(comp.gfx.Transform, comp.test.Vel) {
		e.gfx.Transform.Pos += e.test.Vel.V * dt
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
	self.gfx.Transform.Pos += self.test.Vel.V * dt * Speed
}
`)
	b.ReportAllocs()
	for b.Loop() {
		r.Run(ctx)
	}
}
