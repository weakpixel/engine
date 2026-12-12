package script

import (
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/xmath"
)

// tOpt has optional (pointer) fields, like the overrides of
// gfx.ParticleEmitter.
type tOpt struct {
	Rate *float32
	Max  *uint16
	Dir  *xmath.Vec2
	Tint *gfx.Color
	Loop *bool
	Box  *tRect // a pointer to a struct stays unreachable
}

func init() { registerTestComp[tOpt]("Opt") }

func TestOptionalFields(t *testing.T) {
	te := newTestEngine(t, nil)
	e := te.w.NewEntity(tOpt{})
	shared := float32(7)
	twin := te.w.NewEntity(tOpt{Rate: &shared}) // copies share their pointers
	m := te.load(t, `
func read(e) { o := e.test.Opt; return o.Rate, o.Max, o.Dir, o.Tint, o.Loop }
func set(e) {
	e.test.Opt.Rate = 40
	e.test.Opt.Max = 12
	e.test.Opt.Dir = vec2(1, 2)
	e.test.Opt.Tint = rgba(255, 0, 0, 255)
	e.test.Opt.Loop = true
}
func clear(e) { e.test.Opt.Rate = nil }
func bad(e) { e.test.Opt.Rate = "fast" }
func box(e) { return e.test.Opt.Box }
func lit() { return comp.test.Opt{Rate: 3}.Rate }
`)
	if res, err := te.call(t, m, "read", te.entity(e)); err != nil || format(res) != "nil nil nil nil nil" {
		t.Fatalf("unset fields: %s, %v; want all nil", format(res), err)
	}
	if _, err := te.call(t, m, "set", te.entity(e)); err != nil {
		t.Fatal(err)
	}
	o := ecs.GetComp[tOpt](te.w, e)
	if o.Rate == nil || *o.Rate != 40 || *o.Max != 12 || *o.Dir != (xmath.Vec2{X: 1, Y: 2}) || *o.Tint != gfx.RGBA(255, 0, 0, 255) || !*o.Loop {
		t.Fatalf("after set: %+v", o)
	}
	if res, err := te.call(t, m, "read", te.entity(e)); err != nil || !strings.HasPrefix(format(res), "40 12 ") {
		t.Fatalf("set fields read back: %s, %v", format(res), err)
	}
	if _, err := te.call(t, m, "set", te.entity(twin)); err != nil {
		t.Fatal(err)
	}
	if shared != 7 {
		t.Fatalf("a store wrote through the shared pointer: %v", shared)
	}
	if _, err := te.call(t, m, "clear", te.entity(e)); err != nil || ecs.GetComp[tOpt](te.w, e).Rate != nil {
		t.Fatalf("clear: %v, Rate %v", err, ecs.GetComp[tOpt](te.w, e).Rate)
	}
	if _, err := te.call(t, m, "bad", te.entity(e)); err == nil || !strings.Contains(err.Error(), "cannot use string as float32 or nil in field") {
		t.Fatalf("bad store: %v", err)
	}
	if _, err := te.call(t, m, "box", te.entity(e)); err == nil || !strings.Contains(err.Error(), "is not reachable from scripts") {
		t.Fatalf("pointer to struct: %v", err)
	}
	if res, err := te.call(t, m, "lit"); err != nil || format(res) != "3" {
		t.Fatalf("literal: %s, %v", format(res), err)
	}
}
