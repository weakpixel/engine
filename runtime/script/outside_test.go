package script

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/goscript"
)

// TestOutside: a call of CallFunc runs ticks whose systems get a context of
// their own, and only such a call may.
func TestOutside(t *testing.T) {
	te := &testEngine{fs: fstest.MapFS{"lib/a/a.gs": {Data: []byte(`package a

type Sys struct {}
var Ticks = 0
var Nested = false

func (s *Sys) Update(dt) {
	Ticks++
	if Nested { tick() }
}

func Run() {
	before := Ticks
	tick()
	tick()
	if Ticks != before+2 { missing() }
}
`)}}}
	cfg, _ := gametest.Config(game.Config{FS: te.fs})
	te.e = game.New(cfg)
	defer te.e.Close()
	te.rt = Install(te.e, Config{
		OnError: func(err error) { te.errors = append(te.errors, err) },
		Env: func(env *goscript.Env) {
			env.Func("missing", func(c *goscript.Call) error { t.Error("the system did not run in the ticks"); return nil })
			env.Func("tick", func(c *goscript.Call) error {
				var err error
				if outside := te.rt.Outside(func() { err = te.e.Update() }); outside != nil {
					return outside
				}
				return err
			})
		},
	})
	te.e.AddRunner(game.StageSimulate, "sys", System("lib/a", "Sys"))
	te.rt.pollLibraries()
	if err := te.e.Update(); err != nil {
		t.Fatal(err)
	}
	if err := te.rt.CallFunc("lib/a", "Run"); err != nil || len(te.errors) > 0 {
		t.Fatalf("Run: %v, errors %v", err, te.errors)
	}
	mod, err := te.rt.libraryModule("lib/a")
	if err != nil {
		t.Fatal(err)
	}
	mod.SetGlobal("Nested", goscript.Bool(true))
	if err := te.rt.CallFunc("lib/a", "Run"); err != nil {
		t.Errorf("Run: %v", err)
	}
	if len(te.errors) == 0 || !strings.Contains(te.errors[0].Error(), "the game cannot run ticks from inside a tick") {
		t.Errorf("a tick inside a tick: errors %v", te.errors)
	}
}

func TestRuntimeClose(t *testing.T) {
	te := newTestEngine(t, nil)
	te.e.Close()
	te.rt.Close()
	defer func() {
		if recover() == nil {
			t.Error("the Entity type is still registered")
		}
	}()
	te.rt.entityType.Make(0)
}
