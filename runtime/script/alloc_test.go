package script

import (
	"encoding/json"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/xmath"
)

const allocSrc = `package alloc
func fields(e, dt) {
	t := e.Transform
	t.Pos += e.test.Vel.V * dt
	t.Rot = t.Rot + 0.1
	h := e.test.Health
	h.HP++
	h.Box.Min.X += 1
	if h.Area.Contains(t.Pos) || h.Area.Overlaps(h.Area) || h.Area.Size().IsZero() {
		h.Area.Max = h.Area.ClampPoint(t.Pos)
	}
	return h.HP, h.Name, h.Tint, e.test.Tag == nil
}

func loop(dt) {
	n := 0
	for e := range world.Query(comp.Transform, comp.test.Vel).Without(comp.test.Tag) {
		e.Transform.Pos += e.test.Vel.V * dt
		n++
	}
	return n
}

func resource() {
	s := res.Settings
	s.Level++
	return s.Speed * 2
}

func values() {
	v := vec2(1, 2)
	c := rgba(1, 2, 3, 4)
	c.A = 9
	var sum Vec2
	sum += v.Approach(vec2(9, 9), 2).Rotate(1)
	return (sum + Vec2{X: 1}).Dist(v), c
}

func teleport(e) { e.Transform.Teleport(vec2(3, 4)) }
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
		{"component method", "teleport", []goscript.Value{te.entity(e)}},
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
	te := newTestEngine(t, map[string]string{"global/lib/s/s.gs": `package s

type Move struct{}

func (m *Move) Update(dt) {
	for e := range world.Query(comp.Transform, comp.test.Vel) {
		e.Transform.Pos += e.test.Vel.V * dt
	}
}
`})
	for range 100 {
		te.w.NewEntity(gfx.Transform{}, tVel{V: xmath.V(1, 0)})
	}
	sys := System("global/lib/s", "Move")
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

const allocBehavior = `package behavior
var Speed = 2.0
func Spawn(self) { self.ScriptData["n"] = 0 }
func Update(self, dt) {
	self.Transform.Pos += self.test.Vel.V * dt * Speed
	Speed += 1
	return self.ScriptData["n"]
}
func Enter(self, other) {}
`

// behaviorWorld makes n entities running src as a behavior, its script
// compiled, and a runner past its spawns.
func behaviorWorld(t testing.TB, n int, src string) (*testEngine, game.Runner, *game.Context) {
	te := newTestEngine(&testing.T{}, map[string]string{"b.gs": src})
	h, err := LoadSync(te.e.Assets().Global(), "b.gs")
	if err != nil {
		t.Fatal(err)
	}
	for i := range n {
		te.w.NewEntity(gfx.Transform{Pos: xmath.V(float32(i), 0)}, tVel{V: xmath.V(1, 2)}, Behavior{File: h, Params: map[string]any{"Speed": 3.0}})
	}
	r := Behaviors()
	ctx := te.ctx()
	r.(game.Initializer).Init(ctx)
	for range 2 { // spawns, then the bags are added
		r.Run(ctx)
		ctx.Commands.Apply(te.w)
	}
	if len(te.errors) > 0 {
		t.Fatal(te.errors)
	}
	return te, r, ctx
}

func TestAllocsBehaviors(t *testing.T) {
	te, r, ctx := behaviorWorld(t, 1000, allocBehavior)
	if n := testing.AllocsPerRun(20, func() { r.Run(ctx) }); n != 0 {
		t.Fatalf("%v allocs per Run of 1000 behaviors, want 0", n)
	}
	if len(te.errors) > 0 {
		t.Fatal(te.errors)
	}
}

// TestAllocsLibrary checks that library components cost what Go
// components cost: a query and field access on them, a call and a var
// write through an import, field access on a declared resource, and the
// per-tick poll for changed libraries allocate nothing.
func TestAllocsLibrary(t *testing.T) {
	te := newLibraryEngine(t, libraryFS(t, map[string]string{
		"global/lib/tally/tally.gs": "package tally\n// +game:resource\ntype Tally struct { Hits int; At Vec2 }\n",
	}), fromRoot)
	health, _ := god.LookupComponent("", "Health")
	armor, _ := god.LookupComponent("", "Armor")
	for range 100 {
		h, _ := health.Decode(json.RawMessage(`{"Value":10}`))
		a, _ := armor.Decode(json.RawMessage(`{"Value":1}`))
		te.w.NewEntity(gfx.Transform{}, h, a)
	}
	m := te.load(t, `package probe
import "global/lib/combat"
func loop(dt) {
	n := 0
	for e := range world.Query(comp.Health, comp.Armor) {
		e.Armor.Value += 0
		if !combat.Damage(e, 0) {
			n++
		}
	}
	combat.Kills += 0
	res.Tally.Hits++
	res.Tally.At.X += 1
	return n
}
`)
	ctx := te.ctx()
	res := make([]goscript.Value, 1)
	f := m.Func("loop")
	args := []goscript.Value{goscript.Float(0.5)}
	run := func() {
		te.rt.begin(ctx)
		_, err := f.Call(args, res)
		te.rt.end()
		if err != nil {
			t.Fatal(err)
		}
	}
	run()
	if res[0] != goscript.Int(100) {
		t.Fatalf("loop() = %v, want 100", res[0])
	}
	if n := testing.AllocsPerRun(50, run); n != 0 {
		t.Fatalf("%v allocs per call, want 0", n)
	}
	te.rt.reloadLibraries() // the sources load; the first poll records them
	gametest.Step(t, te.e, 2)
	te.rt.reloadLibraries()
	if n := testing.AllocsPerRun(50, te.rt.reloadLibraries); n != 0 {
		t.Fatalf("%v allocs per library poll, want 0", n)
	}
}
