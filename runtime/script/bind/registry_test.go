package bind

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
)

func mustPanic(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		r := recover()
		if msg, _ := r.(string); r == nil || !strings.Contains(msg, want) {
			t.Fatalf("panic %v, want one containing %q", r, want)
		}
	}()
	f()
}

func TestRegister(t *testing.T) {
	nop := func(*goscript.Call) error { return nil }
	Register(Func{Name: "bindtest.B", Fn: nop}, Func{Name: "bindtest.A", Fn: nop, Keys: []Key{KeyOf[gfx.SoundHandle](1)}})
	var names []string
	for _, f := range Funcs() {
		if strings.HasPrefix(f.Name, "bindtest.") {
			names = append(names, f.Name)
		}
	}
	if strings.Join(names, " ") != "bindtest.A bindtest.B" {
		t.Fatalf("Funcs = %v, want sorted bindtest.A bindtest.B", names)
	}
	for _, tt := range []struct{ name, want string }{
		{"bindtest.A", "bind: bindtest.A registered twice"},
		{"plain", `bind: function name "plain" is not ns.Name`},
		{"a.b.c", `bind: function name "a.b.c" is not ns.Name`},
		{"1a.b", `bind: function name "1a.b" is not ns.Name`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			mustPanic(t, tt.want, func() { Register(Func{Name: tt.name, Fn: nop}) })
		})
	}
}

func TestBeginWithoutRuntime(t *testing.T) {
	env := goscript.NewEnv()
	var got error
	env.Func("bindtest.F", func(c *goscript.Call) error {
		_, got = Begin(c, "bindtest.F", 0, false)
		return nil
	})
	prog, err := goscript.Compile("t.gs", []byte("package system\nfunc f() { bindtest.F() }"), env)
	if err != nil {
		t.Fatal(err)
	}
	m, err := goscript.New(goscript.Options{}).Load(prog)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Func("f").Call(nil, nil); err != nil {
		t.Fatal(err)
	}
	if got == nil || got.Error() != "bindtest.F: the VM has no script runtime" {
		t.Fatalf("Begin: %v", got)
	}
}
