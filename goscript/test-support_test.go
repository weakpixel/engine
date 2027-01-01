package goscript

import (
	"strings"
	"testing"
)

func TestHookPrefix(t *testing.T) {
	typ := &Type{Name: "T", Methods: map[string]func(*Call) error{"Step": func(*Call) error { return nil }}}
	typ.MethodTypes = map[string]Signature{"Step": {Params: []ValueType{{Kind: KindInt}}}}
	env := NewEnv()
	env.Type(typ)
	env.HookPrefix("Test", HostValueType(typ))
	env.Hook("special", "TestOwn", ValueType{Kind: KindString})
	tests := []struct{ name, src, want string }{
		{"typed", "package a\nfunc TestA(t) { t.Step(1) }", ""},
		{"unknown method", "package a\nfunc TestA(t) { t.Stpe(1) }", "Stpe"},
		{"wrong argument", "package a\nfunc Test(t) { t.Step(\"x\") }", "string"},
		{"other word", "package a\nfunc Testify(t) { t.Stpe(1) }", ""},
		{"other name", "package a\nfunc check(t) { t.Stpe(1) }", ""},
		{"own hook", "package special\nfunc TestOwn(t) { t.Step(1) }", "Step"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Compile("a.gs", []byte(tt.src), env)
			if (err == nil) != (tt.want == "") || err != nil && !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want %q", err, tt.want)
			}
		})
	}
	if env.NamedType("T") != typ || env.NamedType("U") != nil {
		t.Error("NamedType does not find the type by its name")
	}
}

func TestDeepEqual(t *testing.T) {
	m := newLibs(t).load("t.gs", `package behavior
type P struct { X int; L any }
type Q struct { X int; L any }
func loop() { l := list{1}; l[0] = l; return l }
func Cases() {
	return list{
		list{1, 1.0, true},
		list{"a", "b", false},
		list{list{1, list{2}}, list{1, list{2}}, true},
		list{list{1}, list{1, 2}, false},
		list{dict{"a": 1, "b": list{}}, dict{"b": list{}, "a": 1}, true},
		list{dict{"a": 1}, dict{"b": 1}, false},
		list{P{X: 1, L: list{1}}, P{X: 1, L: list{1}}, true},
		list{P{X: 1}, P{X: 2}, false},
		list{P{X: 1}, Q{X: 1}, false},
		list{nil, nil, true},
		list{nil, 0, false},
		list{loop(), loop(), true},
	}
}
`)
	res, err := call(t, m, "Cases")
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range res[0].list().items {
		p := c.list().items
		want, _ := p[2].AsBool()
		if got := DeepEqual(p[0], p[1]); got != want {
			t.Errorf("case %d: DeepEqual = %v, want %v", i, got, want)
		}
	}
}

func TestReleaseType(t *testing.T) {
	before := numHostTypes
	for range 5 {
		typ := &Type{Name: "Short"}
		env := NewEnv()
		env.Type(typ)
		p := new(int)
		if got, ok := HostPointer[int](typ, HostValue(typ, p)); !ok || got != p {
			t.Fatal("a registered type does not work")
		}
		typ.Release()
		typ.Release() // does nothing
	}
	if n := numHostTypes - before; n > 1 {
		t.Errorf("5 released types took %d places", n)
	}
}

func TestFilesShareImports(t *testing.T) {
	h := newLibs(t)
	h.bind("global/lib/combat", combatLib)
	h.bind("other/lib/combat", combatLib)
	const use = "\nfunc F%() { return combat.MaxArmor }\n"
	file := func(name, imp string) SourceFile {
		return SourceFile{Name: name + ".gs", Src: []byte("package p\n" + imp + strings.Replace(use, "%", name, 1))}
	}
	imp := `import "global/lib/combat"`
	prog, err := CompileFiles("p", []SourceFile{file("a", imp), file("b", imp), file("c", imp)}, h.env)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(prog.Imports()); n != 1 {
		t.Errorf("%d imports, want 1", n)
	}
	for name, second := range map[string]string{"another library": `import "other/lib/combat"`, "twice in a file": imp + "\n" + imp} {
		if _, err := CompileFiles("p", []SourceFile{file("a", imp), file("b", second)}, h.env); err == nil || !strings.Contains(err.Error(), "b.gs") || !strings.Contains(err.Error(), "combat redeclared") {
			t.Errorf("%s: error = %v", name, err)
		}
	}
}

// TestOutside: calls inside Outside have the full budget and leave that of
// the running call alone.
func TestOutside(t *testing.T) {
	vm := New(Options{Budget: 100})
	env := NewEnv()
	var inner *Func
	var innerErr error
	env.Func("outside", func(c *Call) error {
		vm.Outside(func() {
			for range 5 {
				if _, err := inner.Call(nil, nil); err != nil {
					innerErr = err
				}
			}
		})
		return nil
	})
	prog, err := Compile("t.gs", []byte(`package t
func Inner() { for i := 0; i < 60; i++ {} }
func Outer() { x := 7; outside(); outside(); return x }
func Loop() { for { outside() } }
`), env)
	if err != nil {
		t.Fatal(err)
	}
	m, err := vm.Load(prog)
	if err != nil {
		t.Fatal(err)
	}
	inner = m.Func("Inner")
	res, err := call(t, m, "Outer")
	if err != nil || innerErr != nil || formatValues(res) != "7" {
		t.Errorf("Outer = %v, %v, inner %v", res, err, innerErr)
	}
	if _, err := call(t, m, "Loop"); err == nil || !strings.Contains(err.Error(), "budget") {
		t.Errorf("an endless loop: %v", err)
	}
}
