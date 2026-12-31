package goscript

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
)

// vecType is a test host type: an inline float32 vector, the shape the
// engine's Vec2 binding will have.
var vecType = &Type{Name: "Vec", Inline: true}

// The members refer to vecType, so they are set in init (a composite
// literal would be an initialization cycle).
func init() {
	vecType.Fields = map[string]Field{
		"X": {
			Get: func(_ *VM, v Value) (Value, error) { x, _ := vecOf(v); return Float(float64(x)), nil },
			Set: func(_ *VM, v, x Value) (Value, error) {
				f, ok := x.Number()
				if !ok {
					return v, errors.New("Vec.X needs a number")
				}
				_, y := vecOf(v)
				return makeVec(float32(f), y), nil
			},
		},
		"Y": {
			Get: func(_ *VM, v Value) (Value, error) { _, y := vecOf(v); return Float(float64(y)), nil },
			Set: func(_ *VM, v, y Value) (Value, error) {
				f, ok := y.Number()
				if !ok {
					return v, errors.New("Vec.Y needs a number")
				}
				x, _ := vecOf(v)
				return makeVec(x, float32(f)), nil
			},
		},
	}
	vecType.Methods = map[string]func(*Call) error{
		"Len": func(c *Call) error {
			x, y := vecOf(c.Arg(0))
			c.Return(Float(math.Hypot(float64(x), float64(y))))
			return nil
		},
		"Scale": func(c *Call) error {
			f, err := c.Float(1)
			if err != nil {
				return err
			}
			x, y := vecOf(c.Arg(0))
			c.Return(makeVec(x*float32(f), y*float32(f)))
			return nil
		},
	}
	vecType.Binary = func(op Op, a, b Value) (Value, error) {
		ax, ay := vecOf(a)
		if op == OpNeg {
			return makeVec(-ax, -ay), nil
		}
		if f, ok := b.Number(); ok && op == OpMul {
			return makeVec(ax*float32(f), ay*float32(f)), nil
		}
		bx, by, ok := vecBits(b)
		if !ok {
			return Value{}, fmt.Errorf("operator %s not defined on Vec and %s", op, b.Kind())
		}
		switch op {
		case OpAdd:
			return makeVec(ax+bx, ay+by), nil
		case OpSub:
			return makeVec(ax-bx, ay-by), nil
		}
		return Value{}, fmt.Errorf("operator %s not defined on Vec", op)
	}
	vecType.String = func(v Value) string {
		x, y := vecOf(v)
		return fmt.Sprintf("Vec(%g, %g)", x, y)
	}
	counterType.Fields = map[string]Field{
		"N": {Get: func(_ *VM, v Value) (Value, error) {
			c, _ := HostPointer[counter](counterType, v)
			return Int(c.n), nil
		}},
	}
	counterType.Methods = map[string]func(*Call) error{
		"Inc": func(c *Call) error {
			ctr, _ := HostPointer[counter](counterType, c.Arg(0))
			ctr.n++
			return nil
		},
	}
}

func makeVec(x, y float32) Value {
	return vecType.Make(uint64(math.Float32bits(x)) | uint64(math.Float32bits(y))<<32)
}

func vecBits(v Value) (x, y float32, ok bool) {
	bits, ok := vecType.Bits(v)
	return math.Float32frombits(uint32(bits)), math.Float32frombits(uint32(bits >> 32)), ok
}

func vecOf(v Value) (x, y float32) {
	x, y, _ = vecBits(v)
	return x, y
}

// counter is a test heap host type.
type counter struct{ n int64 }

var counterType = &Type{Name: "Counter"}

// testEnv is the Env every test compiles with. It is built in init, after
// the types' members: registering a type captures its methods.
var testEnv *Env

func init() { testEnv = newTestEnv() }

func newTestEnv() *Env {
	env := NewEnv()
	env.Type(vecType)
	env.Type(counterType)
	addNameTestTypes(env)
	env.Func("vec", func(c *Call) error {
		x, err := c.Float(0)
		if err != nil {
			return err
		}
		y, err := c.Float(1)
		if err != nil {
			return err
		}
		c.Return(makeVec(float32(x), float32(y)))
		return nil
	})
	env.Func("host.Echo", func(c *Call) error {
		c.Return(c.Args()...)
		return nil
	})
	env.Func("host.Sum", func(c *Call) error {
		var s int64
		for i := range c.Args() {
			n, err := c.Int(i)
			if err != nil {
				return err
			}
			s += n
		}
		c.Return(Int(s))
		return nil
	})
	env.Func("host.Fail", func(c *Call) error {
		msg, _ := c.String(0)
		return errors.New(msg)
	})
	env.Func("host.NewCounter", func(c *Call) error {
		c.Return(HostValue(counterType, &counter{}))
		return nil
	})
	// host.Apply(f, args...) calls the script function f from Go.
	env.Func("host.Apply", func(c *Call) error {
		f, ok := c.Arg(0).AsFunc()
		if !ok {
			return errors.New("host.Apply needs a function")
		}
		var res [4]Value
		n, err := f.Call(c.Args()[1:], res[:])
		if err != nil {
			return err
		}
		c.Return(res[:n]...)
		return nil
	})
	return env
}

func TestHostFunctions(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"call", "return host.Sum(1, 2, 3)", "6"},
		{"multiple results", "a, b := host.Echo(1, \"x\"); return b, a", `"x" 1`},
		{"spread results", "return host.Sum(host.Echo(4, 5))", "9"},
		{"spread list", "l := list{1, 2, 3}; return host.Sum(l...)", "6"},
		{"value", "f := host.Sum; return f(2, 3)", "5"},
		{"reentrant", "return host.Apply(func(a, b) { return a * b }, 6, 7)", "42"},
		{"nested reentrant", "return host.Apply(func(x) { return host.Apply(func(y) { return y + 1 }, x) * 2 }, 4)", "10"},
		{"inline type", "v := vec(1, 2); return v.X, v.Y, v", "1 2 Vec(1, 2)"},
		{"inline ops", "a, b := vec(1, 2), vec(3, 4); return a + b, b - a, a * 2, -a", "Vec(4, 6) Vec(2, 2) Vec(2, 4) Vec(-1, -2)"},
		{"inline set field", "v := vec(1, 2); v.X = 5; v.Y += 1; return v", "Vec(5, 3)"},
		{"inline field in struct", "type_ := 0; _ = type_; b := Body{Pos: vec(1, 1)}; b.Pos.X = 9; return b.Pos", "Vec(9, 1)"},
		{"inline field in list", "l := list{vec(1, 1)}; l[0].Y = 7; return l[0]", "Vec(1, 7)"},
		{"inline equal", "return vec(1, 2) == vec(1, 2), vec(1, 2) == vec(2, 1)", "true false"},
		{"method", "v := vec(3, 4); return v.Len(), v.Scale(2)", "5 Vec(6, 8)"},
		{"heap type", "c := host.NewCounter(); c.Inc(); c.Inc(); return c.N", "2"},
		{"annotation", "return lenOf(vec(6, 8))", "10"},
	}
	extra := "\ntype Body struct { Pos Vec }\nfunc lenOf(v Vec) { return v.Len() }\n"
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := load(t, "func f() {\n"+tt.body+"\n}"+extra, nil)
			res, err := call(t, m, "f")
			if err != nil {
				t.Fatal(err)
			}
			if got := formatValues(res); got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestHostErrors(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"host error", `host.Fail("boom")`, "t.gs:2:10: goscript: boom"},
		{"arg type", `return host.Sum(1, "x")`, "host.Sum: argument 2: want int, got string"},
		{"no field", "v := vec(1, 2)\nreturn v.N", "Vec has no field N"},
		{"read-only field", "c := host.NewCounter()\nc.N = 3", "field Counter.N is read-only"},
		{"no method", "v := vec(1, 2)\nv.Inc()", "Vec has no method Inc"},
		{"bad operand", `return vec(1, 2) + 1`, "operator + not defined on Vec and int"},
		{"annotation", `return id(lenOf)(3)`, "cannot use int as Vec"},
		{"error in callback", "return host.Apply(func() { return 1 / zero })", "integer division by zero"},
	}
	extra := "\nvar zero = 0\nfunc lenOf(v Vec) { return v.Len() }\nfunc id(v) { return v }\n"
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := load(t, "func f() {\n"+tt.body+"\n}"+extra, nil)
			_, err := call(t, m, "f")
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v\nwant it to contain %q", err, tt.want)
			}
			// Still usable, including the host call stack.
			if res, err := call(t, m, "lenOf", makeVec(3, 4)); err != nil || formatValues(res) != "5" {
				t.Fatalf("after the error: %v, %v", res, err)
			}
		})
	}
}

func TestHostCompileErrors(t *testing.T) {
	tests := []struct{ src, want string }{
		{"func f() { return host.Nope() }", "undefined: host.Nope"},
		{"func f() { return host }", "use of namespace host without a member"},
		{"var host = 1", "host redeclares a host function, type, global or namespace"},
		{"func vec() {}", "vec redeclares a host function, type, global or namespace"},
		{"func f(v Vex) {}", "unknown type Vex"},
	}
	for _, tt := range tests {
		if got := compileErr(tt.src); !strings.Contains(got, tt.want) {
			t.Errorf("%s: error %q, want %q", tt.src, got, tt.want)
		}
	}
	// A local may shadow a namespace.
	m := load(t, "func f() { host := 3; return host }", nil)
	if res, _ := call(t, m, "f"); formatValues(res) != "3" {
		t.Fatalf("shadowed namespace: %v", res)
	}
}

func TestEnvPanics(t *testing.T) {
	env := NewEnv()
	env.Func("a.B", func(*Call) error { return nil })
	mustPanic(t, "goscript: host function a.B registered twice", func() { env.Func("a.B", nil) })
	mustPanic(t, "collides with a namespace", func() { env.Func("a", nil) })
	mustPanic(t, "must be an identifier", func() { env.Func("a.b.", nil) })
	mustPanic(t, "is not an identifier", func() { env.Type(&Type{Name: "no name"}) })
	mustPanic(t, "goscript: host type Vec registered twice", func() {
		e := NewEnv()
		e.Type(vecType)
		e.Type(vecType)
	})
	mustPanic(t, "not inline or not registered", func() { (&Type{Name: "T"}).Make(1) })
	mustPanic(t, "inline or not registered", func() { HostValue(vecType, &counter{}) })
	var c Call
	mustPanic(t, "at most 8 results", func() { c.Return(make([]Value, 9)...) })
}

func TestHostPointer(t *testing.T) {
	ctr := &counter{n: 4}
	v := HostValue(counterType, ctr)
	if p, ok := HostPointer[counter](counterType, v); !ok || p != ctr {
		t.Fatal("HostPointer round trip")
	}
	if _, ok := HostPointer[counter](counterType, Int(1)); ok {
		t.Fatal("HostPointer of an int")
	}
	if v.Kind() != KindHost || v.String() != "Counter" {
		t.Fatalf("Kind %v String %q", v.Kind(), v.String())
	}
	if !HostValue[counter](counterType, nil).IsNil() {
		t.Fatal("nil pointer is not nil")
	}
}

// TestHostZeroValue covers the start value of a var or struct field whose
// host type has a zero value, and of one whose type has none.
func TestHostZeroValue(t *testing.T) {
	env := NewEnv()
	inline := &Type{Name: "ZInline", Inline: true, ZeroValue: true}
	plain := &Type{Name: "ZPlain", Inline: true}
	heap := &Type{Name: "ZHeap", ZeroValue: true}
	heap.New = func(c *Call) error { c.Return(HostValue(heap, new(int))); return nil }
	env.Type(inline)
	env.Type(plain)
	env.Type(heap)
	const decls = `package p
type S struct { I ZInline; IP *ZInline; H ZHeap }
var gi ZInline
var g1, g2 ZHeap
`
	isZero := func(v Value) bool { bits, ok := inline.Bits(v); return ok && bits == 0 }
	isHeap := func(v Value) bool { ht, ok := HostTypeOf(v); return ok && ht == heap }
	tests := []struct {
		name, body string
		ok         func(Value) bool
	}{
		{"inline local", "var v ZInline; return v", isZero},
		{"inline global", "return gi", isZero},
		{"inline struct field", "return S{}.I", isZero},
		{"inline failed assertion", "var a any; v, _ := a.(ZInline); return v", isZero},
		{"inline pointer", "var v *ZInline; return v", Value.IsNil},
		{"inline pointer field", "return S{}.IP", Value.IsNil},
		{"no zero value", "var v ZPlain; return v", Value.IsNil},
		{"heap local", "var v ZHeap; return v", isHeap},
		{"heap global", "return g1", isHeap},
		{"heap vars are separate", "var a, b ZHeap; return a != b && g1 != g2", func(v Value) bool { b, ok := v.AsBool(); return ok && b }},
		{"heap var in a loop is new", "var last any; for range 2 { var v ZHeap; if v == last { return false }; last = v }; return true", func(v Value) bool { b, ok := v.AsBool(); return ok && b }},
		{"heap pointer", "var v *ZHeap; return v", Value.IsNil},
		{"heap struct field", "return S{}.H", Value.IsNil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prog, err := Compile("t.gs", []byte(decls+"func f() any { "+tt.body+" }"), env)
			if err != nil {
				t.Fatal(err)
			}
			m, err := New(Options{}).Load(prog)
			if err != nil {
				t.Fatal(err)
			}
			out := make([]Value, 1)
			if _, err := m.Func("f").Call(nil, out); err != nil {
				t.Fatal(err)
			}
			if !tt.ok(out[0]) {
				t.Errorf("got %v", out[0])
			}
		})
	}
}

// TestHostInlineEqual checks that every bit of an inline value counts for
// ==, also when its top bit, the tag of heap values, is set.
func TestHostInlineEqual(t *testing.T) {
	inline := &Type{Name: "EInline", Inline: true}
	NewEnv().Type(inline)
	for _, base := range []uint64{0, 1 << 63} {
		a := inline.Make(base)
		if !Equal(a, inline.Make(base)) {
			t.Errorf("%#x is not equal to itself", base)
		}
		for bit := range 64 {
			if Equal(a, inline.Make(base^1<<bit)) {
				t.Errorf("%#x equals a value with another bit %d", base, bit)
			}
		}
	}
}
