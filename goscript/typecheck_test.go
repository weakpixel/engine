package goscript

import (
	"errors"
	"strings"
	"testing"
)

// typedVec is a heap host type for the type checker tests: a field typed
// float, a typed and an untyped method, and typed range values.
var typedVec = &Type{Name: "TVec"}

// typedEnv is an env with typed host members and a hook for package
// behavior.
var typedEnv = func() *Env {
	typedVec.Fields = map[string]Field{
		"X":    {Get: func(*VM, Value) (Value, error) { return Float(1), nil }, Set: func(_ *VM, v, _ Value) (Value, error) { return v, nil }, Type: ValueType{Kind: KindFloat}},
		"Next": {Get: func(*VM, Value) (Value, error) { return Value{}, nil }, Type: HostValueType(typedVec)},
		"Any":  {Get: func(*VM, Value) (Value, error) { return Int(1), nil }},
	}
	typedVec.Methods = map[string]func(*Call) error{
		"Scale": func(c *Call) error { c.Return(c.Arg(0)); return nil },
		"Loose": func(c *Call) error { c.Return(c.Arg(0)); return nil },
	}
	typedVec.MethodTypes = map[string]Signature{
		"Scale": {Params: []ValueType{{Kind: KindFloat}}, Results: []ValueType{HostValueType(typedVec)}},
	}
	typedVec.Next = func(*VM, Value, *Value) (Value, Value, bool, error) { return Value{}, Value{}, false, nil }
	typedVec.RangeKey = ValueType{Kind: KindInt}
	typedVec.RangeValue = HostValueType(typedVec)
	env := NewEnv()
	env.Type(typedVec)
	env.TypedFunc("host.Len", Signature{Params: []ValueType{{Kind: KindString}}, Results: []ValueType{{Kind: KindInt}}}, func(c *Call) error {
		s, err := c.String(0)
		c.Return(Int(int64(len(s))))
		return err
	})
	env.TypedFunc("host.Join", Signature{Params: []ValueType{{Kind: KindString}, {Kind: KindString}}, Variadic: true, Results: []ValueType{{Kind: KindString}}}, func(c *Call) error {
		c.Return(String(""))
		return nil
	})
	env.Func("host.Loose", func(c *Call) error { c.Return(Int(1)); return nil })
	env.Global("host.Origin", HostValue(typedVec, new(int)))
	env.Hook("behavior", "Update", HostValueType(typedVec), ValueType{Kind: KindFloat})
	return env
}()

const typedDecls = `
type Enemy struct {
	HP     int
	Name   string
	Speed  float
	Target any
}

func (e *Enemy) Hit(n int) int { e.HP -= n; return e.HP }

func hit(en Enemy) { en.HP-- }

func mk() Enemy { return Enemy{HP: 3} }

func two() (int, string) { return 1, "a" }

func loose(a) { return a }

func applyConfig(cfg dict) { cfg["speed"] = 5 }
`

func typedErr(pkg, src string) string {
	_, err := Compile("t.gs", []byte("package "+pkg+"\n//line t.gs:1:1\n"+src+typedDecls), typedEnv)
	if err == nil {
		return ""
	}
	return err.Error()
}

// TestTypeCheckErrors covers the compile errors of the type checker: each
// body must fail with want, as a compile error at the given position.
func TestTypeCheckErrors(t *testing.T) {
	tests := []struct {
		name, src, want string
	}{
		// Fields of known types.
		{"struct field typo", "func f(en Enemy) { en.Hp -= 1 }", "t.gs:1:23: goscript: Enemy has no field Hp"},
		{"inferred struct", "func f() { b := Enemy{}; _ = b.Nmae }", "Enemy has no field Nmae"},
		{"result struct", "func f() { _ = mk().Hp }", "Enemy has no field Hp"},
		{"method typo", "func f() { e := mk(); e.Hitt(1) }", "Enemy has no method Hitt"},
		{"field called", "func f() { e := mk(); e.HP() }", "cannot call non-function int"},
		{"host field typo", "func f(v TVec) { _ = v.Y }", "TVec has no field Y"},
		{"host chain", "func f(v TVec) { _ = v.Next.Next.Y }", "TVec has no field Y"},
		{"host global", "func f() { _ = host.Origin.Y }", "TVec has no field Y"},
		{"field of int", "func f() { x := 1; _ = x.Y }", "int has no field Y"},

		// Assignments to typed places.
		{"field type", `func f() { b := Enemy{}; b.HP = "lots" }`, "t.gs:1:33: goscript: cannot use string as int in assignment"},
		{"literal field", `func f() { _ = Enemy{HP: "x"} }`, "cannot use string as int in field Enemy.HP"},
		{"positional field", `func f() { _ = Enemy{1, 2, 3, 4} }`, "cannot use int as string in field Enemy.Name"},
		{"local keeps type", `func f() { x := 1; x = "a" }`, "cannot use string as int in assignment"},
		{"int local takes no float", "func f() { x := 1; x = 1.5 }", "cannot use float as int in assignment"},
		{"op assign", "func f() { x := 1; x += 0.5 }", "cannot use float as int in assignment"},
		{"typed var", `func f() { var s string = 1 }`, "cannot use int as string in variable declaration"},
		{"typed var later", `func f() { var s string; s = 2 }`, "cannot use int as string in assignment"},
		{"global var", `var g int = "a"`, "cannot use string as int in variable declaration"},
		{"global var assign", "var g int\nfunc f() { g = 1.5 }", "cannot use float as int in assignment"},
		{"host field", `func f(v TVec) { v.X = "a" }`, "cannot use string as float in assignment"},
		{"host field op", `func f(v TVec) { v.X += "a" }`, "operator + not defined on float and string"},
		{"nil to int", "func f() { x := 1; x = nil }", "cannot use nil as int in assignment"},
		{"range key", `func f() { var k string; l := list{1}; for k = range l {}; _ = k }`, "cannot use int as string in range"},
		{"define existing", `func f() { x := 1; x, y := "a", 2; _ = y }`, "cannot use string as int in assignment"},

		// Calls.
		{"arg type", "func f() { hit(3) }", "t.gs:1:16: goscript: cannot use int as Enemy in argument to hit"},
		{"arg count", "func f() { hit() }", "hit takes 1 arguments, got 0"},
		{"method arg", `func f() { e := mk(); e.Hit("a") }`, "cannot use string as int in argument to Enemy.Hit"},
		{"dict param", "func f() { applyConfig(mk()) }", "cannot use Enemy as dict in argument to applyConfig"},
		{"closure param", `func f() { g := func(n int) {}; g("a") }`, "cannot use string as int in argument to func literal"},
		{"host func arg", "func f() { host.Len(1) }", "cannot use int as string in argument to host.Len"},
		{"host func result", `func f() { n := host.Len("a"); n = "b" }`, "cannot use string as int in assignment"},
		{"host variadic", "func f() { host.Join() }", "host.Join takes at least 1 arguments, got 0"},
		{"host variadic type", `func f() { host.Join("a", 2) }`, "cannot use int as string in argument to host.Join"},
		{"host method", `func f(v TVec) { v.Scale("a") }`, "cannot use string as float in argument to TVec.Scale"},
		{"host method result", "func f(v TVec) { _ = v.Scale(2).Y }", "TVec has no field Y"},
		{"results flow", `func f() { a, b := two(); a = b }`, "cannot use string as int in assignment"},
		{"result count", "func f() { a, b, c := two() }", "assignment mismatch: two() returns 2 values, want 3"},
		{"call results", "func f() { hit(two()) }", "hit takes 1 arguments, got 2"},
		{"call int", "func f() { x := 1; x() }", "cannot call non-function int"},

		// Returns.
		{"return type", `func g() int { return "a" }`, "cannot use string as int in return statement"},
		{"return count", "func g() (int, int) { return 1 }", "g returns 2 values, not 1"},
		{"return call", "func g() (int, int) { return two() }", "cannot use string as int in return statement"},

		// Operators and conditions.
		{"string plus int", `func f() { s := "a"; _ = s + 1 }`, "operator + not defined on string and int"},
		{"float mod", "func f() { x := 1.5; _ = x % 2 }", "operator % not defined on float"},
		{"compare", `func f() { _ = 1 < "a" }`, "cannot compare int < string"},
		{"not int", "func f() { _ = !1 }", "operator ! not defined on int"},
		{"neg string", `func f() { _ = -"a" }`, "operator - not defined on string"},
		{"and int", "func f() { _ = true && 1 }", "operator && or || needs bool operands, got int"},
		{"condition", "func f() { if 1 {} }", "non-bool int used as condition"},
		{"inc string", `func f() { s := "a"; s++ }`, "operator ++ not defined on string"},
		{"range float", "func f() { for range 1.5 {} }", "cannot range over float"},
		{"len int", "func f() { _ = len(1) }", "invalid argument for len: int"},
		{"int of string", `func f() { _ = int("1") }`, "cannot convert string to int"},

		// Hooks: the host types a hook's parameters.
		{"hook self", "func Update(self, dt) { _ = self.Y }", "TVec has no field Y"},
		{"hook dt", `func Update(self, dt) { dt = "a" }`, "cannot use string as float in assignment"},
		{"hook annotation", "func Update(self int, dt float) {}", "parameter 1 of Update is TVec, not int"},

		// Type assertions are typed after.
		{"assertion", "func f(v) { e := v.(Enemy); e.Hp = 1 }", "Enemy has no field Hp"},
		{"assertion ok", "func f(v) { e, ok := v.(Enemy); ok = 1; _ = e }", "cannot use int as bool in assignment"},
		{"assertion unknown type", "func f(v) { _ = v.(Nope) }", "unknown type Nope"},

		// Range values from the host.
		{"host range", "func f(v TVec) { for i, w := range v { _ = w.Y; _ = i } }", "TVec has no field Y"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := typedErr("behavior", tt.src)
			if !strings.Contains(got, tt.want) {
				t.Fatalf("error = %q\nwant it to contain %q", got, tt.want)
			}
		})
	}
}

// TestTypeCheckAccepts covers code the type checker must let through:
// dynamic values, conversions the VM makes, and scripts without types.
func TestTypeCheckAccepts(t *testing.T) {
	tests := []struct {
		name, src string
	}{
		{"untyped params", "func f(a, b) { a.Name = b.HP; return a + b }"},
		{"any var", `func f() { var v any = 1; v = "s"; _ = v }`},
		{"int into float", "func f() { x := 0.0; x = 1; var y float = 2; y += x; _ = y }"},
		{"int into float field", "func f() { e := mk(); e.Speed = 3; e.Speed += 1 }"},
		{"int into float param", "func g(x float) { return x }\nfunc f() { g(1) }"},
		{"nil into reference", "func f() { var e Enemy; e = nil; hit(nil); applyConfig(nil); _ = e }"},
		{"list items any", `func f() { l := list{1, "a"}; x := l[0]; x = "b"; _ = x }`},
		{"dict values any", `func f() { d := dict{"a": 1}; d["a"] = "s"; _ = d["a"].HP }`},
		{"untyped results", "func f() { x := loose(1); x = \"a\"; _ = x }"},
		{"mixed arithmetic", "func f() { x := 1.5; x = x * 2; x = 2 * x; n := 3; x = x + n; _ = x }"},
		{"string index", `func f() { s := "ab"; n := s[0]; n++ }`},
		{"comma ok", `func f() { d := dict{}; v, ok := d["a"]; _ = v; ok = false }`},
		{"shadowing", `func f() { x := 1; { x := "a"; _ = x }; x = 2 }`},
		{"closure capture", "func f() { n := 0; g := func() { n++ }; g() }"},
		{"variadic", "func g(a any, rest ...any) { _ = rest[0] }\nfunc f() { g(1); g(1, 2, 3); l := list{1}; g(l...) }"},
		{"host untyped", "func f(v TVec) { x := v.Any; x = \"s\"; _ = host.Loose(1, 2).Name; _ = v.Loose(1) }"},
		{"host typed", `func f(v TVec) { v.X = 2; v.X = v.X * 2; n := host.Len("abc"); n++; s := host.Join("a", "b", "c"); s += "d" }`},
		{"method result", "func f() { e := mk(); n := e.Hit(1); n++ }"},
		{"return untyped", "func g() { return 1 }\nfunc h() { return }\nfunc f() { _ = g() }"},
		{"hook other package", "func Other(self) { _ = self.HP }"},
		{"hook typed right", "func Update(self TVec, dt float) { self.X += dt }"},
		{"min max", "func f() { a := min(1, 2); a++; b := max(1.5, 2); b += 0.5 }"},
		{"if init scope", "func f() { if x := 1; x > 0 { x++ } ; x := \"a\"; _ = x }"},
		{"switch", `func f(v) { switch x := 1; v { case 1, "a": x++ } }`},
		{"type value select", "func f() { _ = TVec }"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pkg := "behavior"
			if tt.name == "hook other package" {
				pkg = "other"
			}
			if got := typedErr(pkg, tt.src); got != "" {
				t.Fatalf("error = %q, want none", got)
			}
		})
	}
}

// TestTypeCheckCollected checks that every type error of a program is
// reported in one compile, each as an *Error.
func TestTypeCheckCollected(t *testing.T) {
	src := "func f(en Enemy) {\n\ten.Hp = 1\n\ten.HP = \"a\"\n\thit(1)\n}"
	_, err := Compile("t.gs", []byte("package t\n//line t.gs:1:1\n"+src+typedDecls), typedEnv)
	if err == nil {
		t.Fatal("no error")
	}
	for _, want := range []string{"t.gs:2:5: goscript: Enemy has no field Hp", "t.gs:3:10: goscript: cannot use string as int", "t.gs:4:6: goscript: cannot use int as Enemy"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q\nwant it to contain %q", err, want)
		}
	}
	var joined interface{ Unwrap() []error }
	if !errors.As(err, &joined) || len(joined.Unwrap()) != 3 {
		t.Errorf("want 3 errors, got %v", err)
	}
	for _, e := range joined.Unwrap() {
		var ce *Error
		if !errors.As(e, &ce) {
			t.Errorf("%v is not an *Error", e)
		}
	}
}

// TestTypeAssertions covers x.(T) and v, ok := x.(T) at run time.
func TestTypeAssertions(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"int", "return x.(int) + 1", "2"},
		{"struct", "x = Enemy{HP: 4}\ne := x.(Enemy)\nreturn e.HP", "4"},
		{"host", "x = host.Origin\nv := x.(TVec)\nreturn v.X", "1"},
		{"any", `x = "a"` + "\nreturn x.(any)", `"a"`},
		{"ok hit", "n, ok := x.(int)\nreturn n, ok", "1 true"},
		{"ok miss scalar", "s, ok := x.(string)\nreturn s, ok", `"" false`},
		{"ok miss struct", "e, ok := x.(Enemy)\nreturn e, ok", "nil false"},
		{"ok nil", "x = nil\nn, ok := x.(int)\nreturn n, ok", "0 false"},
		{"ok assign", "var n int\nok := false\nn, ok = x.(int)\nreturn n, ok", "1 true"},
		{"list dict", "x = list{1}\nl := x.(list)\n_, ok := x.(dict)\nreturn len(l), ok", "1 false"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := loadTyped(t, "func f(x) {\n"+tt.body+"\n}")
			res, err := call(t, m, "f", Int(1))
			if err != nil {
				t.Fatal(err)
			}
			if got := formatValues(res); got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
	errs := []struct {
		name, body, want string
	}{
		{"wrong kind", "return x.(string)", "t.gs:2:10: goscript: cannot use int as string in type assertion"},
		{"int is no float", "return x.(float)", "cannot use int as float in type assertion"},
		{"nil", "x = nil\nreturn x.(Enemy)", "cannot use nil as Enemy in type assertion"},
		{"nil any", "x = nil\nreturn x.(any)", "cannot use nil as any in type assertion"},
		{"other struct", "x = Enemy{}\ntype2 := x.(TVec)\nreturn type2", "cannot use Enemy as TVec in type assertion"},
	}
	for _, tt := range errs {
		t.Run(tt.name, func(t *testing.T) {
			m := loadTyped(t, "func f(x) {\n"+tt.body+"\n}")
			_, err := call(t, m, "f", Int(1))
			var re *RuntimeError
			if !errors.As(err, &re) || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v\nwant a runtime error containing %q", err, tt.want)
			}
		})
	}
}

func loadTyped(t *testing.T, src string) *Module {
	t.Helper()
	prog, err := Compile("t.gs", []byte("package t\n//line t.gs:1:1\n"+src+typedDecls), typedEnv)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	m, err := New(Options{}).Load(prog)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return m
}
