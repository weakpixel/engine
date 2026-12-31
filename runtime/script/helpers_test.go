package script

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/xmath"
)

// Test components, registered with god like generated code does.
type (
	tVel struct {
		V    xmath.Vec2
		Spin float32
	}
	tRect   struct{ Min, Max xmath.Vec2 }
	tHealth struct {
		HP, Max int
		Name    string
		Dead    bool
		Tint    gfx.Color
		Target  ecs.Entity
		Box     tRect
		Area    xmath.Rect
		Small   uint8
		Hidden  []int
	}
	tTag      struct{}
	tSettings struct {
		Speed float32
		Level int
	}
	tLimits struct{ Max int } // a resource with a group
)

func registerTestComp[T any](name string) {
	god.RegisterComponent(god.ComponentSchema{
		Group: "test", Name: name, GoType: "script.test." + name,
		Schema:    god.MustParseSchema(`{"type":"object"}`),
		RuntimeID: ecs.RegisterComp[T](),
		Decode:    god.DecodeFunc[T](),
	})
}

func init() {
	registerTestComp[tVel]("Vel")
	registerTestComp[tHealth]("Health")
	registerTestComp[tTag]("Tag")
	RegisterResource[tSettings]("", "Settings")
	RegisterResource[tLimits]("test", "Limits")
}

// testEngine is a headless engine with the script runtime and the given
// files as its asset root.
type testEngine struct {
	e       *game.Engine
	rt      *Runtime
	w       *ecs.World
	fs      fstest.MapFS
	changes chan []string
	errors  []error
	out     strings.Builder
}

func newTestEngine(t *testing.T, files map[string]string) *testEngine {
	t.Helper()
	return newTestEngineConfig(t, files, func(*game.Config) {})
}

// newTestEngineConfig is newTestEngine with a game config that edit changes.
func newTestEngineConfig(t *testing.T, files map[string]string, edit func(*game.Config)) *testEngine {
	t.Helper()
	te := &testEngine{fs: fstest.MapFS{}, changes: make(chan []string, 4)}
	for name, src := range files {
		te.fs[name] = &fstest.MapFile{Data: []byte(src)}
	}
	cfg, _ := gametest.Config(game.Config{FS: te.fs, AssetChanges: te.changes, OnAssetError: func(err error) { te.errors = append(te.errors, err) }})
	edit(&cfg)
	te.e = game.New(cfg)
	t.Cleanup(func() { te.e.Close() })
	te.rt = Install(te.e, Config{OnError: func(err error) { te.errors = append(te.errors, err) }, Output: &te.out})
	te.w = te.e.World()
	return te
}

// ctx returns a context for a direct script call, as a stage gives it.
func (te *testEngine) ctx() *game.Context {
	return &game.Context{World: te.w, Commands: system.CommandsOf(te.w), Engine: te.e, Scene: te.e.Root(), Time: game.Time{Dt: 0.5}}
}

// load compiles src against the runtime's env and loads it.
// testScript returns src, a script body without a package clause, as a
// script system file named name (src with a clause of its own is used as
// it is): the clause and a //line directive go in
// front, so positions in errors are those of src as written. Compile
// does not check the kind; files loaded as assets carry their own clause.
func testScript(name, src string) []byte {
	if strings.HasPrefix(src, "package ") {
		return []byte(src)
	}
	return []byte("package t\n//line " + name + ":1:1\n" + src)
}

func (te *testEngine) load(t *testing.T, src string) *goscript.Module {
	t.Helper()
	prog, err := goscript.Compile("t.gs", testScript("t.gs", src), te.rt.Env())
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	m, err := te.rt.VM().Load(prog)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return m
}

// call calls fn of m as a script call, then applies the queued commands.
func (te *testEngine) call(t *testing.T, m *goscript.Module, fn string, args ...goscript.Value) ([]goscript.Value, error) {
	t.Helper()
	f := m.Func(fn)
	if f == nil {
		t.Fatalf("no func %s", fn)
	}
	ctx := te.ctx()
	te.rt.begin(ctx)
	res := make([]goscript.Value, 8)
	n, err := f.Call(args, res)
	te.rt.end()
	ctx.Commands.Apply(te.w)
	return res[:n], err
}

// edit replaces a file and tells the engine it changed.
func (te *testEngine) edit(name, src string, tick int) {
	te.fs[name] = &fstest.MapFile{Data: []byte(src), ModTime: time.Unix(int64(tick), 0)}
	te.changes <- []string{name}
}

func (te *testEngine) entity(e ecs.Entity) goscript.Value { return entityValue(te.rt.entityType, e) }

func format(vs []goscript.Value) string {
	parts := make([]string, len(vs))
	for i, v := range vs {
		parts[i] = v.String()
	}
	return strings.Join(parts, " ")
}

func mustPanic(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		t.Helper()
		r := recover()
		if r == nil {
			t.Fatalf("expected panic containing %q", want)
		}
		msg, _ := r.(string)
		if err, ok := r.(error); ok {
			msg = err.Error()
		}
		if !strings.Contains(msg, want) {
			t.Fatalf("panic %v does not contain %q", r, want)
		}
	}()
	f()
}
