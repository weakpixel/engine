package script

import (
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/xmath"
)

func TestTransformTeleport(t *testing.T) {
	te := newTestEngine(t, nil)
	tr := gfx.Transform{Pos: xmath.V(1, 2), Rot: 3, Scale: xmath.V(4, 5)}
	tr.Snapshot()
	e := te.w.NewEntity(tr)
	m := te.load(t, `func f(e) { e.Transform.Teleport(vec2(9, 8)) }`)
	if _, err := te.call(t, m, "f", te.entity(e)); err != nil {
		t.Fatal(err)
	}
	want := gfx.Transform{Pos: xmath.V(9, 8), Rot: 3, Scale: xmath.V(4, 5)}
	if got := *ecs.GetComp[gfx.Transform](te.w, e); got != want {
		t.Errorf("got %+v, want %+v: moved, no previous pose, rotation and scale kept", got, want)
	}
}

func TestTransformTeleportErrors(t *testing.T) {
	te := newTestEngine(t, nil)
	e := te.w.NewEntity(gfx.Transform{Pos: xmath.V(1, 2)})
	m := te.load(t, `
var kept = nil
func keep(e) { kept = e.Transform }
func stale() { kept.Teleport(vec2(1, 1)) }
func wrong(e, pos) { e.Transform.Teleport(pos) }
`)
	if _, err := te.call(t, m, "keep", te.entity(e)); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, fn string
		args     []goscript.Value
		want     string
	}{
		{"stale reference", "stale", nil, "stale reference to comp.Transform"},
		{"not a Vec2", "wrong", []goscript.Value{te.entity(e), goscript.Int(3)}, "Transform.Teleport: argument 1: want Vec2, got int"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := te.call(t, m, tt.fn, tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got %v, want %q", err, tt.want)
			}
		})
	}
}
