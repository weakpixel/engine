package goscript

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// libs is a tiny host for import tests: a VM, an env with host names, and
// the libraries by path.
type libs struct {
	t    *testing.T
	vm   *VM
	env  *Env
	libs map[string]*Library
}

func newLibs(t *testing.T) *libs {
	t.Helper()
	h := &libs{t: t, vm: New(Options{}), env: newTestEnv(), libs: map[string]*Library{}}
	h.env.SetImporter(func(p string) (*Library, error) {
		if l := h.libs[p]; l != nil {
			return l, nil
		}
		return nil, errors.New("no such library")
	})
	return h
}

// compile compiles a script file (with its package clause) against the env.
func (h *libs) compile(name, src string) (*Program, error) {
	return Compile(name, []byte(src), h.env)
}

// load compiles and loads a script, failing the test on an error.
func (h *libs) load(name, src string) *Module {
	h.t.Helper()
	prog, err := h.compile(name, src)
	if err != nil {
		h.t.Fatalf("Compile %s: %v", name, err)
	}
	m, err := h.vm.Load(prog)
	if err != nil {
		h.t.Fatalf("Load %s: %v", name, err)
	}
	return m
}

// bind loads a library file and binds it to path p, creating the library
// on first use.
func (h *libs) bind(p, src string) *Library {
	h.t.Helper()
	m := h.load(p+"/lib.gs", src)
	l := h.libs[p]
	if l == nil {
		l = NewLibrary(p)
		h.libs[p] = l
	}
	l.Bind(m)
	return l
}

const combatLib = `package combat

const MaxArmor = 5
const greeting = "hi"

var Kills int
var hits int

func Damage(hp int, n int) int {
	hits++
	if hp-n <= 0 {
		Kills++
		return 0
	}
	return hp - n
}

func Hits() int { return hits }

type Stats struct { A int }
`

func TestImportFuncsVarsConsts(t *testing.T) {
	h := newLibs(t)
	h.bind("global/lib/combat", combatLib)
	m := h.load("golem.gs", `package behavior

import "global/lib/combat"

const Limit = combat.MaxArmor * 2

func Hit(hp int) int { return combat.Damage(hp, 3) }
func Kills() int { return combat.Kills }
func Reset() { combat.Kills = 0 }
func Bump() { combat.Kills++; combat.Kills += 10 }
func Limits() (int, int) { return Limit, combat.MaxArmor }
func Pass() int {
	f := combat.Damage
	return f(10, 1)
}
`)
	steps := []struct {
		fn   string
		args []Value
		want string
	}{
		{"Hit", []Value{Int(2)}, "0"},
		{"Kills", nil, "1"},
		{"Bump", nil, ""},
		{"Kills", nil, "12"},
		{"Reset", nil, ""},
		{"Kills", nil, "0"},
		{"Limits", nil, "10 5"},
		{"Pass", nil, "9"},
	}
	for _, s := range steps {
		res, err := call(t, m, s.fn, s.args...)
		if err != nil {
			t.Fatalf("%s: %v", s.fn, err)
		}
		if got := formatValues(res); got != s.want {
			t.Fatalf("%s = %q, want %q", s.fn, got, s.want)
		}
	}
	// The library's own state is shared: Hit and Pass both counted hits.
	if got, _ := h.libs["global/lib/combat"].Module().Global("hits"); got.String() != "2" {
		t.Fatalf("hits = %v, want 2", got)
	}
}

func TestImportAliasAndLibraryChains(t *testing.T) {
	h := newLibs(t)
	h.bind("global/lib/combat", combatLib)
	h.bind("forest/lib/loot", `package loot

import c "global/lib/combat"

const Bonus = c.MaxArmor + 1

func Drop(hp int) int { return c.Damage(hp, Bonus) }
`)
	m := h.load("golem.gs", `package behavior

import (
	"forest/lib/loot"
	fight "global/lib/combat"
)

func F() (int, int) { return loot.Drop(10), fight.Kills }
`)
	res, err := call(t, m, "F")
	if err != nil {
		t.Fatal(err)
	}
	if got := formatValues(res); got != "4 0" {
		t.Fatalf("F = %q, want 4 0", got)
	}
}

func TestImportRebind(t *testing.T) {
	h := newLibs(t)
	lib := h.bind("global/lib/combat", `package combat
var Kills = 1
func Damage(n int) int { return n + 1 }
`)
	m := h.load("golem.gs", `package behavior
import "global/lib/combat"
func F() (int, int) { return combat.Damage(1), combat.Kills }
`)
	check := func(want string) {
		t.Helper()
		res, err := call(t, m, "F")
		if err != nil {
			t.Fatal(err)
		}
		if got := formatValues(res); got != want {
			t.Fatalf("F = %q, want %q", got, want)
		}
	}
	check("2 1")
	// A reload: functions and vars change, importers are not recompiled.
	h.bind("global/lib/combat", `package combat
func helper() int { return 100 }
var Kills = 7
func Damage(n int) int { return n + helper() }
`)
	check("101 7")

	errs := []struct {
		name, src, want string
	}{
		{"removed", "package combat\nvar Kills = 1\n", "combat.Damage no longer exists"},
		{"func became var", "package combat\nvar Kills = 1\nvar Damage = 2\n", "combat.Damage is no longer a function"},
		{"var became func", "package combat\nfunc Kills() {}\nfunc Damage(n int) int { return n }\n", "combat.Kills is no longer a variable"},
	}
	for _, tt := range errs {
		t.Run(tt.name, func(t *testing.T) {
			h.bind("global/lib/combat", tt.src)
			_, err := call(t, m, "F")
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
	lib.Bind(nil)
	_, err := call(t, m, "F")
	if err == nil || !strings.Contains(err.Error(), `library "global/lib/combat" is not loaded`) {
		t.Fatalf("error = %v", err)
	}
}

func TestImportErrors(t *testing.T) {
	h := newLibs(t)
	h.bind("global/lib/combat", combatLib)
	h.libs["global/lib/later"] = NewLibrary("global/lib/later")
	tests := []struct {
		name, src, want string
	}{
		{"unknown path", `import "global/lib/nope"`, `could not import "global/lib/nope": no such library`},
		{"not loaded", `import "global/lib/later"`, `could not import "global/lib/later": library is not loaded`},
		{"unused", `import "global/lib/combat"`, `"global/lib/combat" imported and not used`},
		{"unexported func", "import \"global/lib/combat\"\nfunc f() { combat.helper() }", "name helper not exported by package combat"},
		{"unexported const", "import \"global/lib/combat\"\nvar x = combat.greeting", "name greeting not exported by package combat"},
		{"undefined", "import \"global/lib/combat\"\nvar x = combat.Nope", "undefined: combat.Nope"},
		{"type", "import \"global/lib/combat\"\nvar x = combat.Stats{}", "combat.Stats is a type: types of a library cannot be used outside it yet"},
		{"type annotation", "import \"global/lib/combat\"\nfunc f(s combat.Stats) {}", "combat.Stats is a type: types of a library cannot be used outside it yet"},
		{"no selector", "import \"global/lib/combat\"\nvar x = combat", "use of package combat without selector"},
		{"assign func", "import \"global/lib/combat\"\nfunc f() { combat.Damage = nil }", "cannot assign to combat.Damage"},
		{"assign const", "import \"global/lib/combat\"\nfunc f() { combat.MaxArmor = 1 }", "cannot assign to combat.MaxArmor"},
		{"host name", `import host "global/lib/combat"`, `import name host is a host name: give the import another name (import myHost "global/lib/combat")`},
		{"host func name", `import "x/lib/vec"`, "import name vec is a host name"},
		{"duplicate", "import \"global/lib/combat\"\nimport combat \"global/lib/combat\"", "combat redeclared in this block"},
		{"declared after", "import \"global/lib/combat\"\nvar combat = 1", "combat redeclared in this block"},
		{"invalid name", `import "global/lib/my-lib"`, `import "global/lib/my-lib" has no valid name`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := h.compile("t.gs", "package behavior\n"+tt.src+"\n")
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestImportShadowedByLocal(t *testing.T) {
	h := newLibs(t)
	h.bind("global/lib/combat", combatLib)
	m := h.load("t.gs", `package behavior
import "global/lib/combat"
type S struct{ Damage int }
func F() int {
	x := combat.MaxArmor
	combat := S{Damage: 4}
	return combat.Damage + x
}
`)
	res, err := call(t, m, "F")
	if err != nil {
		t.Fatal(err)
	}
	if got := formatValues(res); got != "9" {
		t.Fatalf("F = %q, want 9", got)
	}
}

func TestImportPathsAndConsts(t *testing.T) {
	src := []byte("package behavior\n\nimport (\n\t\"global/lib/combat\"\n\tl \"forest/lib/loot\"\n)\n\nfunc f() {}\n")
	paths, err := ImportPaths("t.gs", src)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"global/lib/combat", "forest/lib/loot"}
	if !slices.Equal(paths, want) {
		t.Fatalf("ImportPaths = %v, want %v", paths, want)
	}

	h := newLibs(t)
	h.bind("global/lib/combat", combatLib)
	h.bind("forest/lib/loot", "package loot\nfunc Drop() {}\n")
	prog, err := h.compile("t.gs", string(src)+"func g() { combat.Damage(1, 1); l.Drop() }\n")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(prog.Imports(), want) {
		t.Fatalf("Imports = %v, want %v", prog.Imports(), want)
	}

	compileLib := func(src string) *Program {
		t.Helper()
		p, err := h.compile("lib.gs", src)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	base := compileLib("package combat\nconst A, B = 1, \"x\"\nconst c = 3\nfunc F() {}\n")
	tests := []struct {
		name, src string
		same      bool
	}{
		{"functions only", "package combat\nconst A, B = 1, \"x\"\nfunc G() {}\n", true},
		{"private changed", "package combat\nconst A, B = 1, \"x\"\nconst c = 4\n", true},
		{"value changed", "package combat\nconst A, B = 2, \"x\"\n", false},
		{"kind changed", "package combat\nconst A, B = 1.0, \"x\"\n", false},
		{"removed", "package combat\nconst A = 1\n", false},
		{"added", "package combat\nconst A, B, C = 1, \"x\", 0\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := base.SameConsts(compileLib(tt.src)); got != tt.same {
				t.Fatalf("SameConsts = %v, want %v", got, tt.same)
			}
		})
	}
}

func TestImportAllocs(t *testing.T) {
	h := newLibs(t)
	h.bind("global/lib/combat", combatLib)
	m := h.load("t.gs", `package behavior
import "global/lib/combat"
func F(hp int) int {
	combat.Kills = combat.Kills + 1
	return combat.Damage(hp, 1) + combat.MaxArmor
}
`)
	f := m.Func("F")
	args, results := []Value{Int(10)}, make([]Value, 1)
	if _, err := f.Call(args, results); err != nil { // warm up: binds the slots
		t.Fatal(err)
	}
	allocs := testing.AllocsPerRun(100, func() {
		if _, err := f.Call(args, results); err != nil {
			t.Fatal(err)
		}
	})
	if allocs != 0 {
		t.Fatalf("%v allocs per call, want 0", allocs)
	}
}
