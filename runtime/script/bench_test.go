package script

import (
	"encoding/json"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/script/decl"
	"github.com/weakpixel/engine/runtime/tween"
	"github.com/weakpixel/engine/xmath"
)

// The movement system, in script and in Go, over 1000 entities: the cost
// of a script query loop with two component reads, a vector multiply-add
// and a component write per entity.

const benchMove = `package move

type Move struct{}

func (m *Move) Update(dt) {
	for e := range world.Query(comp.Transform, comp.test.Vel) {
		e.Transform.Pos += e.test.Vel.V * dt
	}
}
`

func benchWorld(b *testing.B) *testEngine {
	te := newTestEngine(&testing.T{}, map[string]string{"global/lib/move/move.gs": benchMove})
	b.Cleanup(func() { te.e.Close() })
	for i := range 1000 {
		te.w.NewEntity(gfx.Transform{Pos: xmath.V(float32(i), 0)}, tVel{V: xmath.V(1, 2)})
	}
	return te
}

func BenchmarkMove1000(b *testing.B) {
	te := benchWorld(b)
	sys := System("global/lib/move", "Move")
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
	_, r, ctx := behaviorWorld(b, 1000, `package behavior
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

// BenchmarkLibraryMove1000 is BenchmarkMove1000 with the velocity a
// component of a script library: the same query loop, field reads and
// write, over a component whose type was built from its schema.
func BenchmarkLibraryMove1000(b *testing.B) {
	files := fstest.MapFS{
		"global/lib/motion/motion.gs": {Data: []byte("package motion\n// +game:component\ntype Drift struct{ V Vec2 }\n")},
		"global/lib/move/move.gs": {Data: []byte(`package move

type Move struct{}

func (m *Move) Update(dt) {
	for e := range world.Query(comp.Transform, comp.Drift) {
		e.Transform.Pos += e.Drift.V * dt
	}
}
`)},
	}
	te := newLibraryEngine(&testing.T{}, files, fromRoot)
	b.Cleanup(func() { te.e.Close() })
	drift, ok := god.LookupComponent("", "Drift")
	if !ok {
		b.Fatal(te.errors)
	}
	for i := range 1000 {
		d, _ := drift.Decode(json.RawMessage(`{"V":{"X":1,"Y":2}}`))
		te.w.NewEntity(gfx.Transform{Pos: xmath.V(float32(i), 0)}, d)
	}
	sys := System("global/lib/move", "Move")
	ctx := te.ctx()
	sys.(game.Initializer).Init(ctx)
	b.ReportAllocs()
	for b.Loop() {
		sys.Run(ctx)
	}
}

// BenchmarkLibraryParse is the cost of a library each time its package
// mounts: reading its component declarations and compiling the rest (the
// components register once per runtime).
func BenchmarkLibraryParse(b *testing.B) {
	te := newLibraryEngine(&testing.T{}, libraryFS(&testing.T{}, nil), fromRoot)
	b.Cleanup(func() { te.e.Close() })
	var files []goscript.SourceFile
	for _, name := range []string{"global/lib/combat/components.gs", "global/lib/combat/damage.gs"} {
		files = append(files, goscript.SourceFile{Name: name, Src: te.fs[name].Data})
	}
	b.ReportAllocs()
	for b.Loop() {
		decls, err := parseDeclarations(files)
		if err != nil {
			b.Fatal(err)
		}
		stripped := make([]goscript.SourceFile, len(files))
		for i, f := range files {
			stripped[i] = goscript.SourceFile{Name: f.Name, Src: decl.Strip(f.Src, decls.in(f.Name))}
		}
		if _, err := goscript.CompileFiles("global/lib/combat", stripped, te.rt.Env()); err != nil {
			b.Fatal(err)
		}
	}
}
