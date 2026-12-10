package tween

import (
	"reflect"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
)

// BenchmarkTweens measures one Update with 10,000 running tweens that repeat
// forever, so the set stays the same across iterations.
func BenchmarkTweens(b *testing.B) {
	b.Run("pos-10k", func(b *testing.B) {
		w, tw := newTweens()
		for i := range 10_000 {
			e := w.NewEntity(gfx.Transform{Pos: gfx.Vec2{X: float32(i)}})
			To(tw, e, Pos, gfx.Vec2{X: 100, Y: 50}, 1).Repeat(-1).Yoyo().Ease(InOutSine)
		}
		benchUpdate(b, tw)
	})
	b.Run("mixed-10k-on-2.5k", func(b *testing.B) {
		w, tw := newTweens()
		for i := range 2_500 {
			e := w.NewEntity(gfx.Transform{Pos: gfx.Vec2{X: float32(i)}}, gfx.Sprite{})
			To(tw, e, Pos, gfx.Vec2{X: 100, Y: 50}, 1).Repeat(-1).Yoyo().Ease(InOutSine)
			To(tw, e, Scale, gfx.Vec2{X: 2, Y: 2}, 0.5).Repeat(-1).Ease(OutBack)
			To(tw, e, Tint, gfx.RGBA(255, 0, 0, 0), 0.7).Repeat(-1).Yoyo()
			To(tw, e, Param(0), 1, 0.3).Repeat(-1).Yoyo()
		}
		benchUpdate(b, tw)
	})
}

func benchUpdate(b *testing.B, tw *Tweens) {
	tw.Update(1.0/60, 1.0/60) // start them all
	b.ReportAllocs()
	for b.Loop() {
		tw.Update(1.0/60, 1.0/60)
	}
	if tw.Len() != 10_000 {
		b.Fatalf("running %d", tw.Len())
	}
}

// lensKind starts tweens on one field through a typed Lens or through a
// FieldLens of the same field, so the benchmarks and alloc tests compare
// the two lens kinds on equal work.
type lensKind struct {
	name string
	pos  func(tw *Tweens, e ecs.Entity, to gfx.Vec2, seconds float32) Builder
	hp   func(tw *Tweens, e ecs.Entity, to float32, seconds float32) Builder
}

func lensKinds(tb testing.TB) []lensKind {
	pos, err := NewFieldLens(ecs.RegisterComp[gfx.Transform](), reflect.TypeFor[gfx.Transform](), "Pos", LerpVec2)
	if err != nil {
		tb.Fatal(err)
	}
	hp, err := NewFieldLens(ecs.RegisterComp[health](), reflect.TypeFor[health](), "Shown", LerpFloat)
	if err != nil {
		tb.Fatal(err)
	}
	return []lensKind{
		{
			name: "typed",
			pos:  func(tw *Tweens, e ecs.Entity, to gfx.Vec2, s float32) Builder { return To(tw, e, Pos, to, s) },
			hp:   func(tw *Tweens, e ecs.Entity, to, s float32) Builder { return To(tw, e, hpBar, to, s) },
		},
		{
			name: "field",
			pos:  func(tw *Tweens, e ecs.Entity, to gfx.Vec2, s float32) Builder { return ToField(tw, e, pos, to, s) },
			hp:   func(tw *Tweens, e ecs.Entity, to, s float32) Builder { return ToField(tw, e, hp, to, s) },
		},
	}
}

// BenchmarkLensKinds compares a typed Lens with a FieldLens of the same
// field (the lens scripts use for fields without an engine lens):
//
//   - tick-*: one Update with 10,000 running tweens that repeat forever;
//   - start: To (or ToField) with options, Complete, and the Update that
//     removes the row: the cost of one short tween, minus its ticks.
//
// The numbers are in doc/design/simulation.md.
func BenchmarkLensKinds(b *testing.B) {
	for _, k := range lensKinds(b) {
		b.Run("tick-vec2-10k/"+k.name, func(b *testing.B) {
			w, tw := newTweens()
			for i := range 10_000 {
				e := w.NewEntity(gfx.Transform{Pos: gfx.Vec2{X: float32(i)}})
				k.pos(tw, e, gfx.Vec2{X: 100, Y: 50}, 1).Repeat(-1).Yoyo().Ease(InOutSine)
			}
			benchUpdate(b, tw)
		})
		b.Run("tick-float-10k/"+k.name, func(b *testing.B) {
			w, tw := newTweens()
			for range 10_000 {
				e := w.NewEntity(health{Shown: 1})
				k.hp(tw, e, 0, 1).Repeat(-1).Yoyo()
			}
			benchUpdate(b, tw)
		})
		b.Run("start/"+k.name, func(b *testing.B) {
			w, tw := newTweens()
			e := w.NewEntity(gfx.Transform{})
			b.ReportAllocs()
			for b.Loop() {
				id := k.pos(tw, e, gfx.Vec2{X: 10}, 0.5).Ease(OutBack).Delay(0).ID()
				tw.Complete(id)
				tw.Update(0, 0)
			}
		})
	}
}
