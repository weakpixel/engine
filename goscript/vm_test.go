package goscript

import (
	"errors"
	"strings"
	"testing"
)

// TestVMResults runs `func f() { body }` and compares its results.
func TestVMResults(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		// Arithmetic on variables (not folded): int, float and mixed.
		{"int add", "a, b := 2, 3; return a + b", "5"},
		{"int ops", "a, b := 17, 5; return a - b, a * b, a / b, a % b", "12 85 3 2"},
		{"negative div", "a, b := -7, 2; return a / b, a % b", "-3 -1"},
		{"float ops", "a, b := 7.0, 2.0; return a / b, a - b, a * b", "3.5 5 14"},
		{"mixed promotes", "a, b := 7, 2.0; return a / b, b + a", "3.5 9"},
		{"float div zero", "a, b := 1.0, 0.0; return a / b, -a / b", "+Inf -Inf"},
		{"overflow wraps", "a := 9223372036854775807; return a + 1", "-9223372036854775808"},
		{"min div -1", "a, b := -9223372036854775807-1, -1; return a / b", "-9223372036854775808"},
		{"bit ops", "a, b := 12, 10; return a & b, a | b, a ^ b, a &^ b, ^a", "8 14 6 4 -13"},
		{"shifts", "a, s := 1, 3; return a << s, -16 >> s, a << 64, -1 >> 70", "8 -2 0 -1"},
		{"unary", "a, b, c := 3, 2.5, true; return -a, -b, !c, +a", "-3 -2.5 false 3"},
		{"op assign", "a := 10; a += 5; a -= 3; a *= 2; a /= 4; a %= 4; a <<= 3; a |= 1; return a", "17"},
		{"inc dec", "a := 1.5; a++; b := 0; b--; return a, b", "2.5 -1"},

		// Comparisons.
		{"int compare", "a, b := 1, 2; return a < b, a <= b, a > b, a >= b, a == b, a != b", "true true false false false true"},
		{"mixed compare", "a, b := 1, 1.0; return a == b, a < 1.5, 2.5 > a", "true true true"},
		{"string compare", `a, b := "ab", "b"; return a < b, a == "ab", a != b`, "true true true"},
		{"compare kinds", `a, b := 1, "1"; return a == b, a != nil, nil == nil`, "false true true"},

		// && and || short-circuit.
		{"and or", "a, b := true, false; return a && b, a || b, !a || b", "false true false"},
		{"short circuit", "n := 0; ok := n != 0 && 10/n > 1; return ok", "false"},
		{"or short circuit", "n := 0; ok := n == 0 || 10/n > 1; return ok", "true"},
		{"and reads own target", "a := true; a = false || a; return a", "true"},

		// Variables and scopes.
		{"swap", "a, b := 1, 2; a, b = b, a; return a, b", "2 1"},
		{"shadow", "x := 1; { x := x + 1; _ = x }; return x", "1"},
		{"shadow reads outer", "x := 1; if true { x := x + 10; return x }; return 0", "11"},
		{"var zero values", "var a int; var b float; var c bool; var d string; var e any; return a, b, c, d, e", `0 0 false "" nil`},
		{"var typed", "var a int = 3; var b, c = 4, 5; return a, b, c", "3 4 5"},
		{"local const", "const k = 2; const j = k * 3; return j", "6"},
		{"local iota", "const (\n a = iota * 2\n b\n c\n); return a, b, c", "0 2 4"},
		{"blank", "_, b := 1, 2; _ = b; return b", "2"},

		// Control flow.
		{"if else", "x := 5; if x > 3 { return 1 } else if x > 1 { return 2 } else { return 3 }", "1"},
		{"if init", "if y := 4; y > 3 { return y }; return 0", "4"},
		{"for cond", "i := 0; for i < 10 { i += 3 }; return i", "12"},
		{"for three", "s := 0; for i := 0; i < 5; i++ { s += i }; return s", "10"},
		{"for break continue", "s := 0; for i := 0; ; i++ { if i == 7 { break }; if i%2 == 0 { continue }; s += i }; return s", "9"},
		{"range int", "s := 0; for i := range 4 { s += i * 10 }; return s", "60"},
		{"range no var", "n := 0; for range 3 { n++ }; return n", "3"},
		{"range zero", "n := 0; for range -2 { n++ }; return n", "0"},
		{"range var copy", "s := 0; for i := range 3 { s += i; i = 100 }; return s", "3"},
		{"range assign", "i := -1; for i = range 3 {}; return i", "2"},
		{"range continue", "s := 0; for i := range 6 { if i%2 == 1 { continue }; s += i }; return s", "6"},
		{"labeled", "n := 0\nouter:\nfor i := 0; i < 3; i++ { for j := 0; j < 3; j++ { if j == 2 { continue outer }; if i == 2 { break outer }; n++ } }; return n", "4"},
		{"switch tag", "x := 3; switch x { case 1, 2: return 1; case 3: return 3 }; return 0", "3"},
		{"switch default first", "switch x := 9; x { default: return -1; case 1: return 1 }; return 0", "-1"},
		{"switch no match", "x := 9; switch x { case 1: return 1 }; return 0", "0"},
		{"switch true", "x := 5; switch { case x < 3: return 1; case x < 7: return 2 }; return 0", "2"},
		{"switch break", "n := 0; switch { case true: n = 1; break; n = 2 }; return n", "1"},
		{"break from switch in loop", "n := 0; for i := range 5 { switch i { case 3: break }; n++ }; return n", "5"},

		// Builtins.
		{"len", `s := "hello"; return len(s)`, "5"},
		{"int float", "a, b := 3.9, -3.9; return int(a), int(b), float(2)", "3 -3 2"},
		{"min max", "a, b := 3, 7; return min(a, b), max(a, b, 5), min(a, 2.5), max(1)", "3 7 2.5 1"},
		{"abs", "a, b := -3, -2.5; return abs(a), abs(b)", "3 2.5"},

		// Constants fold at compile time.
		{"const fold", "return 7 / 2, 7.0 / 2, 1 << 62 >> 60, \"a\" + \"b\"", `3 3.5 4 "ab"`},
		{"rune", "return 'a'", "97"},
		{"no results", "return", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := load(t, "func f() {\n"+tt.body+"\n}", nil)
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

// TestVMRuntimeErrors runs `func f(x) { body }` with x == 0 and checks the
// error message and position.
func TestVMRuntimeErrors(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"div zero", "return 1 / x", "t.gs:2:10: goscript: integer division by zero"},
		{"mod zero", "y := 5\nreturn y % x", "t.gs:3:10: goscript: integer division by zero"},
		{"kinds", `return x + "a"`, "operator + not defined on int and string"},
		{"nil arith", "var y any\nreturn y * 2", "operator * not defined on nil and int"},
		{"float mod", "return 1.5 % (x + 1)", "operator % not defined on float"},
		{"float bit", "return 1.5 & (x + 1)", "operator & needs int operands"},
		{"shift float", "return 1.5 << (x + 1)", "shift needs int operands"},
		{"negative shift", "return 1 << (x - 1)", "negative shift count"},
		{"neg bool", "y := g(x == 0)\nreturn -y", "operator - not defined on bool"},
		{"not int", "return !x", "operator ! not defined on int"},
		{"compare", `return x < "a"`, "cannot compare int < string"},
		{"compare bools", "y := g(true)\nreturn y < y", "cannot compare bool < bool"},
		{"condition", "if x { return 1 }\nreturn 0", "t.gs:2:4: goscript: non-bool int used as condition"},
		{"and operand", "y := true\nreturn y && x", "operator && or || needs bool operands, got int"},
		{"range float", "for range 1.5 + x {}", "cannot range over float"},
		{"call int", "return x()", "cannot call non-function int"},
		{"arg count", "return list{g}[0](1, 2)", "t.gs:2:18: goscript: g takes 1 arguments, got 2"},
		{"no value", "y := h()\nreturn y", "h() (no value) used as value"},
		{"result count", "y := g(1)\nreturn y + pair()", "assignment mismatch: pair returns 2 values, want 1"},
		{"builtin no value", "y := print()\nreturn y", "print() (no value) used as value"},
		{"builtin bad arg", `return len(x)`, "invalid argument for len: int"},
		{"builtin int", `return int(g("x"))`, "cannot convert string to int"},
		{"builtin int range", "y := 1e300\nreturn int(y)", "int: float out of range"},
		{"stack overflow", "return deep(x)", "stack overflow: more than 1000 nested calls"},
	}
	helpers := "\nfunc g(a) { return a }\nfunc h() {}\nfunc pair() { return 1, 2 }\nfunc deep(n) { return deep(n + 1) }\n"
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := load(t, "func f(x) {\n"+tt.body+"\n}"+helpers, nil)
			_, err := call(t, m, "f", Int(0))
			if err == nil {
				t.Fatal("no error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %q\nwant it to contain %q", err, tt.want)
			}
			var re *RuntimeError
			if !errors.As(err, &re) {
				t.Fatalf("not a *RuntimeError: %T", err)
			}
			// The VM unwound and is usable again.
			if res, err := call(t, m, "g", Int(7)); err != nil || formatValues(res) != "7" {
				t.Fatalf("after the error: %v, %v", res, err)
			}
		})
	}
}

func TestVMRuntimeErrorTrace(t *testing.T) {
	m := load(t, "func a(x) {\n\treturn b(x) + 1\n}\n\nfunc b(x) {\n\treturn 10 / x\n}", nil)
	_, err := call(t, m, "a", Int(0))
	var re *RuntimeError
	if !errors.As(err, &re) {
		t.Fatalf("err = %v", err)
	}
	var got []string
	for _, e := range re.Trace {
		got = append(got, e.Func+"@"+e.Pos.String())
	}
	if want := "b@t.gs:6:12 a@t.gs:2:10"; strings.Join(got, " ") != want {
		t.Fatalf("trace = %v, want %s", got, want)
	}
	if re.Pos != re.Trace[0].Pos {
		t.Fatalf("Pos %v != Trace[0].Pos %v", re.Pos, re.Trace[0].Pos)
	}
}

func TestVMCallsAndResults(t *testing.T) {
	src := `
func pair() { return 1, 2 }
func triple() { return 1, 2, 3 }
func add(a, b) { return a + b }
func add3(a, b, c) { return a + b + c }
func spread() { return add(pair()) }
func spread3() { return add3(triple()) }
func fwd() { return triple() }
func many() { a, b, c := triple(); return c, b, a }
func nested() { return add(add(1, 2), add(3, 4)) }
func maxOf() { return max(triple()) }
func fact(n) { if n <= 1 { return 1 }; return n * fact(n-1) }
`
	m := load(t, src, nil)
	tests := []struct{ fn, want string }{
		{"spread", "3"},
		{"spread3", "6"},
		{"fwd", "1 2 3"},
		{"many", "3 2 1"},
		{"nested", "10"},
		{"maxOf", "3"},
	}
	for _, tt := range tests {
		res, err := call(t, m, tt.fn)
		if err != nil {
			t.Fatalf("%s: %v", tt.fn, err)
		}
		if got := formatValues(res); got != tt.want {
			t.Errorf("%s = %s, want %s", tt.fn, got, tt.want)
		}
	}
	res, err := call(t, m, "fact", Int(20))
	if err != nil || formatValues(res) != "2432902008176640000" {
		t.Fatalf("fact(20) = %v, %v", res, err)
	}
}

func TestFuncCallResultsSlice(t *testing.T) {
	m := load(t, "func three() { return 1, 2, 3 }", nil)
	f := m.Func("three")
	// Fewer slots than results: the rest is dropped, the count is still 3.
	res := []Value{String("keep")}
	n, err := f.Call(nil, res[:0])
	if n != 3 || err != nil || res[0].String() != "keep" {
		t.Fatalf("Call(nil, empty) = %d, %v, %v", n, err, res)
	}
	res = make([]Value, 2)
	if n, _ := f.Call(nil, res); n != 3 || formatValues(res) != "1 2" {
		t.Fatalf("Call(nil, 2 slots) = %d, %v", n, res)
	}
}

func TestFuncCallArgCount(t *testing.T) {
	m := load(t, "func f(a, b) { return a }", nil)
	_, err := m.Func("f").Call([]Value{Int(1)}, nil)
	if err == nil || !strings.Contains(err.Error(), "f takes 2 arguments, got 1") {
		t.Fatalf("err = %v", err)
	}
}

func TestFuncCallPanics(t *testing.T) {
	var f *Func
	mustPanic(t, "goscript: Call of a nil *Func", func() { f.Call(nil, nil) })
}

func TestModuleLookup(t *testing.T) {
	src := "var Count = 3\nvar _ = 4\nconst k = 1\nfunc Tick() {}\nfunc init() { Count++ }"
	m := load(t, src, nil)
	if f := m.Func("Tick"); f == nil || f.Name() != "Tick" {
		t.Fatalf("Func(Tick) = %v", f)
	}
	for _, name := range []string{"Count", "k", "init", "_", "missing"} {
		if m.Func(name) != nil {
			t.Errorf("Func(%s) != nil", name)
		}
	}
	if v, ok := m.Global("Count"); !ok || v.String() != "4" {
		t.Errorf("Global(Count) = %v, %v", v, ok)
	}
	if v, ok := m.Global("Tick"); !ok || v.Kind() != KindFunc {
		t.Errorf("Global(Tick) = %v, %v", v, ok)
	}
	for _, name := range []string{"k", "init", "_", "missing"} {
		if _, ok := m.Global(name); ok {
			t.Errorf("Global(%s) found", name)
		}
	}
	if m.Program().Name() != "t.gs" {
		t.Error("Program().Name()")
	}
}

func TestModulesAreIndependent(t *testing.T) {
	prog, err := Compile("t.gs", script("t.gs", "var n = 0\nfunc Inc() { n++; return n }"), testEnv)
	if err != nil {
		t.Fatal(err)
	}
	vm := New(Options{})
	a, _ := vm.Load(prog)
	b, _ := vm.Load(prog)
	call(t, a, "Inc")
	call(t, a, "Inc")
	res, _ := call(t, b, "Inc")
	if formatValues(res) != "1" {
		t.Fatalf("second module saw the first's global: %v", res)
	}
}

func TestLoadError(t *testing.T) {
	prog, err := Compile("t.gs", script("t.gs", "var zero = 0\nfunc init() { print(1 / zero) }"), testEnv)
	if err != nil {
		t.Fatal(err)
	}
	m, err := New(Options{}).Load(prog)
	if m != nil || err == nil || !strings.Contains(err.Error(), "t.gs:2:23: goscript: integer division by zero") {
		t.Fatalf("Load = %v, %v", m, err)
	}
}

func TestPrintOutput(t *testing.T) {
	var out strings.Builder
	m := load(t, `func f() { print("a", 1, 2.5, true, nil, f, len) }`, &out)
	call(t, m, "f")
	if got := out.String(); got != "a 1 2.5 true nil func f func len\n" {
		t.Fatalf("output = %q", got)
	}
}

func TestMaxCallDepthOption(t *testing.T) {
	prog, _ := Compile("t.gs", script("t.gs", "func d(n) { if n == 0 { return 0 }; return d(n - 1) }"), testEnv)
	m, _ := New(Options{MaxCallDepth: 10}).Load(prog)
	if _, err := call(t, m, "d", Int(8)); err != nil {
		t.Fatalf("depth 9: %v", err)
	}
	if _, err := call(t, m, "d", Int(20)); err == nil || !strings.Contains(err.Error(), "more than 10 nested calls") {
		t.Fatalf("depth 21: %v", err)
	}
}
