package goscript

import (
	"errors"
	"strings"
	"testing"
)

// TestObjectResults covers the milestone 2 values: strings, lists, dicts,
// closures and structs, as `func f() { body }` results.
func TestObjectResults(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"concat", `a := "x"; return a + "y" + a`, `"xyx"`},
		{"string index", `s := "AB"; return s[1]`, "66"},
		{"string slice", `s := "hello"; return s[1:3], s[:0], s[5:]`, `"el" "" ""`},
		{"string compare", `a, b := "a", "b"; return a < b, a+b == "ab"`, "true true"},
		{"list literal", "return list{1, list{2}, nil}", "[1 [2] nil]"},
		{"list long literal", "l := list{" + strings.Repeat("1, ", 70) + "1}; return len(l)", "71"},
		{"list set", "l := list{1, 2}; l[1] += 5; l[0]++; return l", "[2 7]"},
		{"append returns same", "l := list{}; m := append(l, 1); return l, m, l == m", "[1] [1] true"},
		{"append nil", "var l list; l = append(l, 1, 2); return l", "[1 2]"},
		{"append spread", "a := list{1}; return append(a, list{2, 3}...)", "[1 2 3]"},
		{"slice copy", "a := list{1, 2, 3}; b := a[1:]; b[0] = 9; return a, b", "[1 2 3] [9 3]"},
		{"dict literal", `return dict{"a": 1, 2: "b"}`, "map[a:1 2:b]"},
		{"dict float key", "d := dict{}; d[1.0] = 1; d[1] = 2; d[-0.0] = 3; d[0] = 4; return len(d), d[1], d[0]", "2 2 4"},
		{"dict update order", `d := dict{"a": 1, "b": 2}; d["a"] = 3; return d`, "map[a:3 b:2]"},
		{"dict delete readd", `d := dict{"a": 1, "b": 2}; delete(d, "a"); d["a"] = 1; return d`, "map[b:2 a:1]"},
		{"dict range delete", `d := dict{"a": 1, "b": 2, "c": 3}; n := 0; for k := range d { delete(d, "b"); n++; _ = k }; return n, d`, "2 map[a:1 c:3]"},
		{"dict range add", `d := dict{"a": 1}; for k := range d { d[k+"x"] = 0 }; return len(d)`, "2"},
		{"dict struct key", "type_ := 0; _ = type_; p := &P{}; d := dict{}; d[p] = 1; return d[p], d[&P{}]", "1 nil"},
		{"comma ok assign", `d := dict{"k": 0}; var v any; var ok bool; v, ok = d["k"]; return v, ok`, "0 true"},
		{"closure counter", "n := 0; inc := func() { n++ }; inc(); inc(); return n", "2"},
		{"closure param capture", "return mk(3)()", "4"},
		{"closure shadow", "x := 1; f := func() { x := 10; return x }; return f(), x", "10 1"},
		{"closure deep", "a := 1; f := func() { return func() { return func() { a++; return a } } }; f()()(); return a", "2"},
		{"closure in switch", "x := 2; var f func(); switch y := x * 2; y { case 4: f = func() { return y } }; return f()", "4"},
		{"closure define reuse", "a, b := 1, 2; f := func() { return a + b }; a, c := 10, 3; return f(), c", "12 3"},
		{"closure loop per iteration", "var fs list; for i := range 3 { fs = append(fs, func() { return i }) }; return fs[0](), fs[2]()", "0 2"},
		{"closure loop shared write", "s := 0; for i := 0; i < 3; i++ { func() { s += i }() }; return s", "3"},
		{"closure as arg", "return apply(func(x) { return x * 3 }, 5)", "15"},
		{"func equality", "f := mk; return f == mk, mk(1) == mk(1)", "true false"},
		{"struct zero", "var p P; return p, p.X", "P{X: 0, Y: 0} 0"},
		{"struct method value receiver", "p := P{X: 1}; q := p.Shifted(); return p.X, q.X", "1 2"},
		{"struct method pointer receiver", "p := P{X: 1}; p.Shift(); return p.X", "2"},
		{"struct nested set", "o := Outer{In: &P{}}; o.In.Y = 4; o.In.Y++; return o.In.Y", "5"},
		{"struct in dict set", `d := dict{"p": &P{}}; d["p"].X = 7; return d["p"].X`, "7"},
		{"struct identity", "a := P{}; b := a; b.X = 1; return a.X, a == b", "1 true"},
		{"method on field", "o := Outer{In: &P{X: 1}}; o.In.Shift(); return o.In.X", "2"},
		{"func field call", "o := Outer{Fn: func(x) { return x + 1 }}; f := o.Fn; return f(1)", "2"},
	}
	extra := `
type P struct { X, Y int }
type Outer struct { In *P; Fn func() }
func (p *P) Shift() { p.X++ }
func (p P) Shifted() { p.X++; return p }
func mk(n) { n++; return func() { return n } }
func apply(f, x) { return f(x) }
`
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

// TestObjectErrors runs `func f(x) { body }` with x == 0.
func TestObjectErrors(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"list index range", "l := list{1}\nreturn l[2]", "t.gs:3:9: goscript: index out of range [2] with length 1"},
		{"list negative", "l := list{1}\nreturn l[x-1]", "index out of range [-1] with length 1"},
		{"list index kind", `l := list{1}` + "\n" + `return l["a"]`, "index must be an int, got string"},
		{"list set range", "l := list{}\nl[0] = 1", "index out of range [0] with length 0"},
		{"index nil", "var l list\nreturn l[0]", "index of nil"},
		{"set nil", "var d dict\nd[1] = 2", "assignment to an element of nil"},
		{"index int", "return x[0]", "cannot index int"},
		{"string set", `s := "ab"` + "\n" + `s[0] = 1`, "strings are immutable"},
		{"nil key", "d := dict{}\nd[nil] = 1", "nil dict key"},
		{"nan key", "d := dict{}\nn := 0.0\nd[n/n] = 1", "NaN dict key"},
		{"slice range", "l := list{1, 2}\nreturn l[1:5]", "slice bounds out of range [1:5] with length 2"},
		{"slice int", "return x[1:]", "cannot slice int"},
		{"comma ok list", "l := list{1}\nv, ok := l[0]\nreturn v, ok", "v, ok := x[k] needs a dict, got list"},
		{"append int", "return append(x, 1)", "first argument to append must be a list, got int"},
		{"delete list", "delete(list{}, 1)", "first argument to delete must be a dict, got list"},
		{"spread int", "return host.Sum(x...)", "cannot use int with ...: want a list"},
		{"range float", "for range id(1.5) {}", "cannot range over float"},
		{"range func", "for range id(f) {}", "cannot range over func"},
		{"dict compacted in range", "d := dict{}\nfor i := range 20 { d[i] = i }\nfor k := range d { delete(d, k); d[k + 100] = 1 }", "dict changed during range"},
		{"field of nil", "var p *P\nreturn p.X", "field X of nil"},
		{"field of int", "return x.X", "int has no field X"},
		{"no such field", "return id(Q{}).X", "Q has no field X"},
		{"set field kind", `p := id(P{})` + "\n" + `p.X = "s"`, "cannot use string as int in field P.X"},
		{"method of nil", "var p *P\np.Shift()", "method Shift called on nil"},
		{"method of int", "x.Shift()", "int has no method Shift"},
		{"method value", "p := P{}\nreturn p.Shift", "method P.Shift must be called"},
		{"field called as method", "o := id(Q{Shift: 1})\no.Shift()", "Shift is a field of Q, not a method"},
		{"variadic count", "return id(need2)(1)", "need2 takes at least 2 arguments, got 1"},
		{"annotation param", `return id(half)("a")`, "t.gs:8:11: goscript: cannot use string as float"},
		{"annotation var", `var s string = x` + "\nreturn s", "cannot use int as string"},
		{"annotation struct", "return id(area)(Q{})", "cannot use struct as P"},
		{"panic", `panic("bad " + string(x))`, "t.gs:2:6: goscript: panic: bad 0"},
		{"concat kinds", `return "a" + x`, "operator + not defined on string and int"},
	}
	extra := `
type P struct { X, Y int }
type Q struct { Shift int }
func (p *P) Shift() { p.X++ }
func need2(a, b any, rest ...any) {}
func half(x float) { return x / 2 }
func area(p P) { return p.X * p.Y }
func id(v) { return v }
`
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := load(t, "func f(x) {\n"+tt.body+"\n}"+extra, nil)
			_, err := call(t, m, "f", Int(0))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v\nwant it to contain %q", err, tt.want)
			}
			var re *RuntimeError
			if !errors.As(err, &re) {
				t.Fatalf("not a *RuntimeError: %T", err)
			}
		})
	}
}

func TestBudget(t *testing.T) {
	prog, err := Compile("t.gs", script("t.gs", `
func spin() { for {} }
func calls(n) { if n == 0 { return 0 }; return calls(n-1) }
func loop(n) { s := 0; for i := range n { s += i }; return s }
func viaHost() { return host.Apply(spin) }
`), testEnv)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := New(Options{Budget: 1000}).Load(prog)
	for _, name := range []string{"spin", "viaHost"} {
		if _, err := call(t, m, name); err == nil || !strings.Contains(err.Error(), "budget exhausted") {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := call(t, m, "calls", Int(2000)); err == nil || !strings.Contains(err.Error(), "budget exhausted") {
		t.Fatalf("deep calls: %v", err)
	}
	// Each top-level call gets the whole budget again.
	for range 3 {
		if res, err := call(t, m, "loop", Int(900)); err != nil || formatValues(res) != "404550" {
			t.Fatalf("loop within budget: %v %v", res, err)
		}
	}
	// No budget: unlimited.
	m2, _ := New(Options{}).Load(prog)
	if _, err := call(t, m2, "loop", Int(100_000)); err != nil {
		t.Fatal(err)
	}
}

func TestListDictAPI(t *testing.T) {
	l := NewList(Int(1), String("a"))
	l.Append(Bool(true))
	l.Set(0, Int(5))
	if l.Len() != 3 || l.At(0).String() != "5" || l.Value().String() != "[5 a true]" {
		t.Fatalf("list %v", l.Value())
	}
	if got, ok := l.Value().AsList(); !ok || got != l {
		t.Fatal("AsList")
	}
	n := 0
	for i, v := range l.All() {
		n += i
		_ = v
	}
	if n != 3 {
		t.Fatal("List.All")
	}
	d := NewDict()
	if !d.Set(String("x"), Int(1)) || d.Set(Value{}, Int(1)) {
		t.Fatal("Dict.Set")
	}
	d.Set(Int(2), Int(3))
	if v, ok := d.Get(String("x")); !ok || v.String() != "1" {
		t.Fatal("Dict.Get")
	}
	d.Delete(String("x"))
	if _, ok := d.Get(String("x")); ok || d.Len() != 1 {
		t.Fatal("Dict.Delete")
	}
	for k, v := range d.All() {
		if k.String() != "2" || v.String() != "3" {
			t.Fatal("Dict.All")
		}
	}
	if got, ok := d.Value().AsDict(); !ok || got != d {
		t.Fatal("AsDict")
	}
	var nl *List
	var nd *Dict
	if !nl.Value().IsNil() || !nd.Value().IsNil() {
		t.Fatal("nil list or dict value")
	}
	// Host values reach scripts and back.
	m := load(t, "func f(l, d) { l[0] = 9; d[\"k\"] = l; return len(l), len(d) }", nil)
	res, err := call(t, m, "f", l.Value(), d.Value())
	if err != nil || formatValues(res) != "3 2" || l.At(0).String() != "9" {
		t.Fatalf("host list and dict: %v %v", res, err)
	}
}

func TestModuleSetGlobalAndFuncValue(t *testing.T) {
	m := load(t, "var Speed = 1\nfunc Get() { return Speed }\nfunc Twice(f) { return f(f(1)) }", nil)
	if !m.SetGlobal("Speed", Int(7)) || m.SetGlobal("Get", Int(1)) || m.SetGlobal("missing", Int(1)) {
		t.Fatal("SetGlobal")
	}
	if res, _ := call(t, m, "Get"); formatValues(res) != "7" {
		t.Fatalf("Get = %v", res)
	}
	// A Go host function passed as a value.
	double := testEnv.funcs["host.Sum"]
	if res, err := call(t, m, "Twice", double.Value()); err != nil || formatValues(res) != "1" {
		t.Fatalf("Twice(host.Sum) = %v %v", res, err)
	}
	// Calling a host function from Go.
	var out [1]Value
	if n, err := double.Call([]Value{Int(2), Int(3)}, out[:]); n != 1 || err != nil || out[0].String() != "5" {
		t.Fatalf("host Call = %d %v %v", n, err, out)
	}
	if f, ok := m.Func("Get").Value().AsFunc(); !ok || f.Name() != "Get" {
		t.Fatal("AsFunc")
	}
}

func TestCrossProgramStructs(t *testing.T) {
	// A struct made by one script and used by another (through a dict or
	// the host) resolves its fields and methods by name.
	a := load(t, "type Box struct { V int }\nfunc (b *Box) Inc() { b.V++ }\nfunc Make() { return &Box{V: 1} }", nil)
	b := load(t, "type Other struct { V int; W int }\nfunc (o *Other) Inc() {}\nfunc Use(x) { x.Inc(); x.V += 10; return x.V }", nil)
	box, _ := call(t, a, "Make")
	res, err := call(t, b, "Use", box[0])
	if err != nil || formatValues(res) != "12" {
		t.Fatalf("Use = %v %v", res, err)
	}
}
