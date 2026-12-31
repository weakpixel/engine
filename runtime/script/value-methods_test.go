package script

import (
	"math"
	"strings"
	"testing"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/xmath"
)

// TestValueMethods calls every method of Vec2 and Rect; each expression
// must be true.
func TestValueMethods(t *testing.T) {
	const decls = "var a = Rect{Min: vec2(0, 0), Max: vec2(10, 20)}\nvar b = rect.XYWH(5, 5, 10, 10)\n" +
		"func same(r Rect, x, y, w, h float) { return r.Min == vec2(x, y) && r.Size() == vec2(w, h) }\n" +
		"func near(x, y) { return math.Abs(x-y) < 0.001 }\n"
	tests := map[string]map[string]string{
		"Vec2": {
			"Len":      "vec2(3, 4).Len() == 5.0",
			"LenSq":    "vec2(3, 4).LenSq() == 25.0",
			"Norm":     "vec2(0, 4).Norm() == vec2(0, 1)",
			"Angle":    "near(vec2(0, 2).Angle(), math.Pi/2)",
			"Perp":     "vec2(1, 2).Perp() == vec2(-2, 1)",
			"Abs":      "vec2(-1, 2).Abs() == vec2(1, 2)",
			"Floor":    "vec2(1.7, -1.2).Floor() == vec2(1, -2)",
			"Round":    "vec2(1.7, 1.2).Round() == vec2(2, 1)",
			"IsZero":   "vec2(0, 0).IsZero() && !vec2(0, 1).IsZero()",
			"Dot":      "vec2(1, 2).Dot(vec2(3, 4)) == 11.0",
			"Dist":     "vec2(1, 1).Dist(vec2(4, 5)) == 5.0",
			"DistSq":   "vec2(1, 1).DistSq(vec2(4, 5)) == 25.0",
			"AngleTo":  "near(vec2(1, 0).AngleTo(vec2(0, 1)), math.Pi/2)",
			"Rotate":   "vec2(1, 0).Rotate(math.Pi/2).Dist(vec2(0, 1)) < 0.001",
			"WithLen":  "vec2(0, 4).WithLen(2) == vec2(0, 2)",
			"ClampLen": "vec2(0, 4).ClampLen(3) == vec2(0, 3)",
			"Project":  "vec2(3, 4).Project(vec2(1, 0)) == vec2(3, 0)",
			"Reflect":  "vec2(1, 2).Reflect(vec2(0, -1)) == vec2(1, -2)",
			"Min":      "vec2(1, 5).Min(vec2(3, 4)) == vec2(1, 4)",
			"Max":      "vec2(1, 5).Max(vec2(3, 4)) == vec2(3, 5)",
			"Snap":     "vec2(17, 30).Snap(vec2(16, 16)) == vec2(16, 32)",
			"Approach": "vec2(0, 0).Approach(vec2(0, 9), 2) == vec2(0, 2)",
			"Clamp":    "vec2(-1, 9).Clamp(vec2(0, 0), vec2(5, 5)) == vec2(0, 5)",
			"Damp":     "near(vec2(0, 0).Damp(vec2(8, 0), 1, 1).X, 4)",
		},
		"Rect": {
			"W":            "a.W() == 10.0",
			"H":            "a.H() == 20.0",
			"Size":         "a.Size() == vec2(10, 20)",
			"Center":       "a.Center() == vec2(5, 10)",
			"Empty":        "!a.Empty() && Rect{}.Empty()",
			"Contains":     "a.Contains(vec2(0, 0)) && !a.Contains(vec2(10, 20))",
			"ContainsRect": "a.ContainsRect(rect.XYWH(1, 1, 2, 2)) && !a.ContainsRect(b)",
			"Overlaps":     "a.Overlaps(b) && !a.Overlaps(rect.XYWH(10, 0, 5, 5))",
			"Intersect":    "same(a.Intersect(b), 5, 5, 5, 10)",
			"Union":        "same(a.Union(b), 0, 0, 15, 20)",
			"Translate":    "same(a.Translate(vec2(1, 2)), 1, 2, 10, 20) && a.Min == vec2(0, 0)",
			"Grow":         "same(a.Grow(1), -1, -1, 12, 22)",
			"GrowV":        "same(a.GrowV(vec2(1, 0)), -1, 0, 12, 20)",
			"ClampPoint":   "a.ClampPoint(vec2(-5, 7)) == vec2(0, 7)",
			"Lerp":         "same(a.Lerp(a.Translate(vec2(4, 0)), 0.5), 2, 0, 10, 20)",
		},
	}
	te := newTestEngine(t, nil)
	for typ, methods := range map[string]map[string]valueMethod{"Vec2": vec2Methods, "Rect": rectMethods} {
		for name := range methods {
			t.Run(typ+"."+name, func(t *testing.T) {
				expr := tests[typ][name]
				if expr == "" {
					t.Fatal("no test expression for this method")
				}
				m := te.load(t, decls+"func f() { return "+expr+" }")
				got, err := te.call(t, m, "f")
				if err != nil {
					t.Fatal(err)
				}
				if ok, _ := got[0].AsBool(); !ok {
					t.Errorf("%s is false", expr)
				}
			})
		}
	}
}

func TestValueMethodErrors(t *testing.T) {
	te := newTestEngine(t, nil)
	tests := []struct{ name, src, want string }{
		{"argument", "func f() { var v any = 3; vec2(1, 2).Dist(v) }", "Vec2.Dist: argument 1: want Vec2, got int"},
		{"second argument", "func f() { var v any = \"a\"; vec2(1, 2).Approach(vec2(1, 1), v) }", "Vec2.Approach: argument 2: want float, got string"},
		{"nil rect", "func f() { rect.XYWH(0, 0, 1, 1).Overlaps(nil) }", "Rect.Overlaps: argument 1: want Rect, got nil"},
		{"count", "func f() { var r any = rect.XYWH(0, 0, 1, 1); r.Contains() }", "Rect.Contains takes 1 arguments, got 0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := te.load(t, tt.src)
			if _, err := te.call(t, m, "f"); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got %v, want %q", err, tt.want)
			}
		})
	}
}

// TestZeroValues covers vars without a value and the sharing of rects.
func TestZeroValues(t *testing.T) {
	te := newTestEngine(t, nil)
	m := te.load(t, `
type Zone struct {
	At   Vec2
	Tint Color
	Area Rect
}
var home Vec2
var one, two Rect
func f() {
	var v Vec2
	v.X += 2
	var c Color
	z := Zone{}
	z.At.Y = 3
	one.Min.X = 7
	shared := one
	shared.Min.Y = 8
	return v == vec2(2, 0), c == rgba(0, 0, 0, 0) && z.Tint == c, z.At == vec2(0, 3), z.Area == nil, home.IsZero(), two.Min.IsZero(), one.Min == vec2(7, 8)
}
`)
	got, err := te.call(t, m, "f")
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range got {
		if v != goscript.Bool(true) {
			t.Errorf("result %d is %v, want true", i, v)
		}
	}
}

// TestVec2Equality covers == on vectors with negative coordinates, and with
// a -0 coordinate, which equals 0 as in Go, also in a dict key.
func TestVec2Equality(t *testing.T) {
	te := newTestEngine(t, nil)
	negZero := float32(math.Copysign(0, -1))
	e := te.w.NewEntity(gfx.Transform{Pos: xmath.V(negZero, 1)})
	tests := []struct{ name, expr string }{
		{"method", "vec2(1, 0).Perp() == vec2(0, 1)"},
		{"negated", "-vec2(0, 1) == vec2(0, -1)"},
		{"times a number", "vec2(0, 1) * -1 == vec2(0, -1)"},
		{"component field", "e.Transform.Pos == vec2(0, 1)"},
		{"dict key", "dict{vec2(0, -1): 5}[-vec2(0, 1)] == 5"},
		{"sign of y", "-vec2(0, 1) != vec2(0, 1)"},
		{"negative y differs", "vec2(0, -1) != vec2(0, -1.5)"},
		{"x differs at a negative y", "vec2(1, -1) != vec2(-1, -1)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := te.load(t, "func f(e) { return "+tt.expr+" }")
			got, err := te.call(t, m, "f", te.entity(e))
			if err != nil {
				t.Fatal(err)
			}
			if got[0] != goscript.Bool(true) {
				t.Errorf("%s is false", tt.expr)
			}
		})
	}
}
