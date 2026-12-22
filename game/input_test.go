package game

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/input"
)

const testBindings = `{"version": 1, "mappings": {"gameplay": {"bindings": {"jump": [{"control": "key:Space"}]}}}}`
const testBindingsWithActions = `{"version": 1, "actions": {"jump": {"kind": "button", "doc": "Jump."}}, "mappings": {"gameplay": {"bindings": {"jump": [{"control": "key:Space"}]}}}}`

func TestEngineInput(t *testing.T) {
	acts := &input.Actions{}
	jump := acts.Button("jump", "Jump.")
	src := &input.ManualSource{}
	e := New(Config{
		NoAudio: true, InlineAssets: true,
		FS:    fstest.MapFS{"input/bindings.json": {Data: []byte(testBindings)}},
		Input: InputConfig{Actions: acts, Bindings: "input/bindings.json", Source: src},
	})
	defer e.Close()
	w := e.World()
	if ecs.GetResource[input.Router](w) != e.Input() || ecs.GetResource[input.Events](w) != e.Input().Events() {
		t.Fatal("input resources missing")
	}
	e.Input().Player(0).Push("gameplay")

	// A game input system sees the state the engine computed this tick.
	var pressedTicks int
	e.AddSystem(StageInput, "count jumps", func(ctx *Context) {
		if ecs.GetResource[input.Router](ctx.World).Player(0).State().JustPressed(jump) {
			pressedTicks++
		}
	})
	tickUntil(t, e, func() bool { return e.Input().Bindings().HasMapping("gameplay") }, func() {})
	e.Update() // the mapping is reached: arms its bindings
	src.Frame.Keys.Set(input.KeySpace)
	e.Update()
	e.Update()
	if pressedTicks != 1 {
		t.Fatalf("jump pressed on %d ticks, want 1", pressedTicks)
	}
}

func TestEngineInputDefaults(t *testing.T) {
	e := New(Config{NoAudio: true, InlineAssets: true, Input: InputConfig{Source: &input.ManualSource{}, HideTouchControls: true}})
	defer e.Close()
	if e.Input().Actions().Len() != 0 || e.Input().Players() != 1 {
		t.Fatal("default router")
	}
	if err := e.Update(); err != nil {
		t.Fatal(err)
	}
}

func TestEngineRegistersActionsFromBindings(t *testing.T) {
	var reported []error
	e := New(Config{
		NoAudio: true, InlineAssets: true,
		FS:           fstest.MapFS{"input/bindings.json": {Data: []byte(testBindingsWithActions)}},
		Input:        InputConfig{Bindings: "input/bindings.json", Source: &input.ManualSource{}},
		OnAssetError: func(err error) { reported = append(reported, err) },
	})
	defer e.Close()
	if len(reported) != 0 {
		t.Fatalf("bootstrap errors: %v", reported)
	}
	actions := e.Input().Actions()
	if !actions.Frozen() || actions.Len() != 1 {
		t.Fatalf("actions = %#v", actions)
	}
	jump, ok := actions.Lookup("jump")
	if !ok || actions.Kind(jump) != input.Button || actions.Doc(jump) != "Jump." {
		t.Fatalf("jump action = %d, kind %s, doc %q", jump, actions.Kind(jump), actions.Doc(jump))
	}
}

func TestEngineInputBootstrapReportsInvalidActions(t *testing.T) {
	var reported []error
	e := New(Config{
		NoAudio: true, InlineAssets: true,
		FS:           fstest.MapFS{"input/bindings.json": {Data: []byte(`{"version":1,"actions":{"jump":{"kind":"joystick"}},"mappings":{}}`)}},
		Input:        InputConfig{Bindings: "input/bindings.json", Source: &input.ManualSource{}},
		OnAssetError: func(err error) { reported = append(reported, err) },
	})
	defer e.Close()
	if len(reported) != 1 || !strings.Contains(reported[0].Error(), `$.actions.jump.kind: unknown kind "joystick"`) {
		t.Fatalf("bootstrap errors = %v", reported)
	}
	if e.Input().Actions().Len() != 0 {
		t.Fatal("invalid declarations registered actions")
	}
	if err := e.Update(); err != nil {
		t.Fatal(err)
	}
	if len(reported) != 1 {
		t.Fatalf("bindings file error reported twice: %v", reported)
	}
}
