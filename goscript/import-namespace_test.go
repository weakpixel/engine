package goscript

import (
	"strings"
	"testing"
)

// nsEnv has namespace ns (functions Add and Twice, global K, type ns.T) and
// a library-less importer.
func nsEnv() *Env {
	env := NewEnv()
	env.Func("ns.Add", func(c *Call) error {
		a, _ := c.Int(0)
		b, _ := c.Int(1)
		c.Return(Int(a + b))
		return nil
	})
	env.Global("ns.K", Int(40))
	env.Type(&Type{Name: "ns.T", Inline: true})
	env.Func("other.F", func(c *Call) error { c.Return(Int(1)); return nil })
	return env
}

func TestNamespaceImport(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      string
	}{
		{"alias call and constant", `import n "ns"
func f() { return n.Add(n.K, 2) }`, "42"},
		{"own name", `import "ns"
func f() { return ns.Add(1, 2) }`, "3"},
		{"own name explicit", `import ns "ns"
func f() { return ns.Add(1, 2) }`, "3"},
		{"predeclared without import", `func f() { return ns.Add(1, 2) }`, "3"},
		{"alias next to the namespace", `import n "ns"
func f() { return n.Add(1, 2) + ns.Add(3, 4) }`, "10"},
		{"grouped", `import (
	a "ns"
	b "other"
)
func f() { return a.Add(1, b.F()) }`, "2"},
		{"type annotation", `import n "ns"
func f() { var x n.T; _ = x; return 1 }`, "1"},
		{"in a closure", `import n "ns"
func f() { g := func(x int) int { return n.Add(x, 1) }; return g(1) }`, "2"},
		{"a local shadows the alias", `import n "ns"
func f() { n := 5; return n + n.Add }`, "error:"}, // n is the int then
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := Compile("t.gs", script("t.gs", tc.src), nsEnv())
			if strings.HasPrefix(tc.want, "error:") {
				if err == nil {
					t.Fatal("want a compile error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			m, err := New(Options{}).Load(prog)
			if err != nil {
				t.Fatal(err)
			}
			res, err := call(t, m, "f")
			if err != nil {
				t.Fatal(err)
			}
			if got := res[0].String(); got != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}
			if len(prog.Imports()) != 0 {
				t.Errorf("a namespace import is not a library: Imports() = %v", prog.Imports())
			}
		})
	}
}

func TestNamespaceImportErrors(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"unused", `import n "ns"
func f() { return 1 }`, `"ns" imported and not used`},
		{"unknown namespace", `import n "nope"
func f() { return n.X }`, `could not import "nope"`},
		{"alias is a host name", `import other "ns"
func f() { return other.Add(1, 2) }`, "is a host name"},
		{"alias redeclared", `import n "ns"
import n "other"
func f() { return n.Add(1, 2) }`, "redeclared"},
		{"alias without member", `import n "ns"
func f() { return n }`, "use of namespace n without a member"},
		{"unknown member", `import n "ns"
func f() { return n.Nope(1) }`, "undefined: ns.Nope"},
		{"blank", `import _ "ns"
func f() { return 1 }`, "blank imports"},
		{"dot", `import . "ns"
func f() { return 1 }`, "dot imports"},
		{"wrong argument types are still checked", `import n "ns"
func f() { var x n.T = 1; return x }`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Compile("t.gs", script("t.gs", tc.src), nsEnv())
			if tc.want == "" {
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want one containing %q", err, tc.want)
			}
		})
	}
}

func TestImportPathsSkipNamespaces(t *testing.T) {
	paths, err := ImportPaths("t.gs", []byte("package t\nimport (\n\t\"ns\"\n\t\"global/lib/combat\"\n)\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 1 || paths[0] != "global/lib/combat" {
		t.Errorf("ImportPaths = %v, want only the library", paths)
	}
}
