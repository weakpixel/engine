package script

import (
	"strings"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
)

// oneObjectLevel is a GOD level with one object at (1, 2).
const oneObjectLevel = `{"objects":[{"components":{"Transform":{"Pos":{"X":1,"Y":2},"Scale":{"X":1,"Y":1}}}}]}`

func TestSceneNamespace(t *testing.T) {
	te := newTestEngine(t, nil)
	pause := game.NewScene("pause", game.SceneOptions{})
	te.e.AddScene(pause)
	m := te.load(t, `
func push() { scene.Push("pause") }
func pushMissing() { scene.Push("title") }
func pop() { scene.Pop() }
func names() { return scene.Top(), scene.Name() }
`)
	if _, err := te.call(t, m, "pop"); err == nil || !strings.Contains(err.Error(), "scene.Pop: only the root scene is on the stack") {
		t.Fatalf("Pop on the root: %v", err)
	}
	if _, err := te.call(t, m, "pushMissing"); err == nil || !strings.Contains(err.Error(), `scene.Push: no scene "title"`) {
		t.Fatalf("Push of an unknown scene: %v", err)
	}
	if _, err := te.call(t, m, "push"); err != nil {
		t.Fatal(err)
	}
	if te.e.Top() != te.e.Root() {
		t.Fatal("the push applied before the next Update")
	}
	gametest.Step(t, te.e, 1)
	if te.e.Top() != pause {
		t.Fatalf("top = %q after Update, want pause", te.e.Top().Name())
	}
	if res, err := te.call(t, m, "names"); err != nil || format(res) != "pause root" {
		t.Fatalf("names: %s, %v", format(res), err)
	}
	if _, err := te.call(t, m, "pop"); err != nil {
		t.Fatal(err)
	}
	gametest.Step(t, te.e, 1)
	if te.e.Top() != te.e.Root() {
		t.Fatal("not popped")
	}
}

func TestLevelNamespace(t *testing.T) {
	te := newTestEngine(t, map[string]string{"lvl.json": oneObjectLevel})
	m := te.load(t, `
var l = nil
func load() { l = level.Load("lvl.json"); return l.Loaded(), l.Path() }
func state() { return l.Loaded(), l.Spawned(), l.Err() }
func unload() { level.Unload(l); level.Unload(l) }
func missing() { level.Load("nope.json") }
func bounds() { return l.Bounds() }
`)
	view := ecs.NewView1[gfx.Transform](te.w)
	count := func() (n int) {
		for range view.Each() {
			n++
		}
		return n
	}
	if res, err := te.call(t, m, "load"); err != nil || format(res) != "true lvl.json" {
		t.Fatalf("load: %s, %v", format(res), err)
	}
	if count() != 1 {
		t.Fatalf("%d entities after load, want 1", count())
	}
	if res, err := te.call(t, m, "state"); err != nil || format(res) != "true true " {
		t.Fatalf("state: %s, %v; want loaded and spawned, no error", format(res), err)
	}
	if _, err := te.call(t, m, "bounds"); err != nil {
		t.Fatal(err)
	}
	if _, err := te.call(t, m, "unload"); err != nil {
		t.Fatal(err)
	}
	if count() != 0 {
		t.Fatalf("%d entities after unload, want 0", count())
	}
	if res, err := te.call(t, m, "state"); err != nil || format(res) != "false nil nil" {
		t.Fatalf("state of an unloaded level: %s, %v", format(res), err)
	}
	if _, err := te.call(t, m, "missing"); err == nil || !strings.Contains(err.Error(), "level.Load:") {
		t.Fatalf("missing file: %v", err)
	}
}

// TestLevelPoppedWithScene: a level a scene's system loaded goes with the
// scene, and its handle reads as unloaded.
func TestLevelPoppedWithScene(t *testing.T) {
	te := newTestEngine(t, map[string]string{"lvl.json": oneObjectLevel})
	s := game.NewScene("play", game.SceneOptions{})
	te.e.Push(s)
	gametest.Step(t, te.e, 1)
	m := te.load(t, `
var l = nil
func load() { l = level.Load("lvl.json") }
func loaded() { return l.Loaded() }
`)
	ctx := te.ctx()
	ctx.Scene = s
	te.rt.begin(ctx)
	_, err := m.Func("load").Call(nil, make([]goscript.Value, 1))
	te.rt.end()
	if err != nil {
		t.Fatal(err)
	}
	te.e.Pop()
	gametest.Step(t, te.e, 1)
	if res, err := te.call(t, m, "loaded"); err != nil || format(res) != "false" {
		t.Fatalf("loaded after the pop: %s, %v", format(res), err)
	}
}
