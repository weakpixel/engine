package scriptgame

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/camera"
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/runtime/room"
	"github.com/weakpixel/engine/runtime/script"
	"github.com/weakpixel/engine/runtime/sound"
	"github.com/weakpixel/engine/runtime/speech"
	"github.com/weakpixel/engine/xmath"

	"github.com/weakpixel/ecs"
)

// newTestEngine builds an engine for g on the test game's assets and sets
// it up, with script output and errors collected.
func newTestEngine(t *testing.T, g *Game) (*game.Engine, *strings.Builder, *[]error) {
	t.Helper()
	cfg, err := g.Config(game.Config{}, os.DirFS("testdata/game/assets"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ = gametest.Config(cfg)
	e := game.New(cfg)
	t.Cleanup(e.Close)
	out := &strings.Builder{}
	errs := &[]error{}
	g.Setup(e, script.Config{Output: out, OnError: func(err error) { *errs = append(*errs, err) }})
	return e, out, errs
}

// TestSetupCalls checks that every setup call of the test game reaches the
// engine: rooms, speech, layers, groups, the post chain, the camera rig,
// the mixer and the time scale.
func TestSetupCalls(t *testing.T) {
	e, _, _ := newTestEngine(t, loadTestGame(t))
	if ecs.GetResourceOrNil[room.Rooms](e.World()) == nil {
		t.Error("no room director")
	}
	if ecs.GetResourceOrNil[speech.Speech](e.World()) == nil {
		t.Error("no speech")
	}
	if !e.Layers().Options(10).YSort || e.Layers().Options(11).YSort {
		t.Error("layer 10 alone should sort by Y")
	}
	if n := e.Groups().Len(); n != 1 {
		t.Fatalf("%d groups, want 1", n)
	}
	g := e.Groups().Options(0)
	if g.From != 20 || g.To != 21 || g.Blend != render.BlendMultiply || g.Clear != render.ClearColor(gfx.RGBA(80, 80, 140, 128)) {
		t.Errorf("group = %+v", g)
	}
	post := e.Post()
	// Two passes of the script, then the five of the bloom.
	if len(post.Passes) != 7 || len(post.Targets) != 4 {
		t.Fatalf("%d passes and %d targets, want 7 and 4", len(post.Passes), len(post.Targets))
	}
	first, second := post.Passes[0], post.Passes[1]
	if first.Shader.IsZero() || first.Params != [4]float32{1, 0.5, 0.5, 0} || first.Out != 1 || first.Extra[0] != render.TargetGroup(0) {
		t.Errorf("first pass = %+v", first)
	}
	if second.Src != 1 || second.Out != render.TargetChain || post.Targets[0].Scale != 2 {
		t.Errorf("second pass = %+v, target %+v", second, post.Targets[0])
	}
	if post.Final == nil || post.Final.Shader.IsZero() {
		t.Error("no final pass")
	}
	rig := e.CameraRig()
	if rig.Mode != camera.FollowSmooth || rig.Smooth.Time != 150*time.Millisecond || rig.Bounds != xmath.RectXYWH(0, 0, 1600, 900) || rig.Shake.MaxAngle != 0.1 {
		t.Errorf("rig = mode %s, smooth %v, bounds %v, shake %+v", rig.Mode, rig.Smooth.Time, rig.Bounds, rig.Shake)
	}
	if m := e.Mixer(); m.Volume(sound.BusMusic) != 0.7 || m.Master() != 0.9 || m.Volume(sound.BusSFX) != 1 {
		t.Errorf("mixer: music %v, master %v, sfx %v", m.Volume(sound.BusMusic), m.Master(), m.Volume(sound.BusSFX))
	}
	if e.TimeScale() != 1 {
		t.Errorf("TimeScale = %v", e.TimeScale())
	}
}

// TestScreenLayers: the layers of game.json reach the engine, a scene names
// one, and the groups of game.gs keep the ids engine.Group returned.
func TestScreenLayers(t *testing.T) {
	const config = `{"start": {"world": "start/start.world.json"},
		"screenLayers": [{"id": "dialog"}, {"id": "menus", "effect": {"clear": "#ff0000"}}]}`
	g, err := loadBoth(`
	glow := engine.Group(engine.GroupConfig{From: 3, To: 4})
	engine.PostPass(engine.Pass{Shader: "global/shaders/tint.kage", Src: glow})
	engine.Scene("menu", engine.SceneOptions{Layer: "menus", DrawBelow: true})
	engine.Scene("low", engine.SceneOptions{Layer: 7})`, config)
	if err != nil {
		t.Fatal(err)
	}
	if got := []int16{g.scenes[0].opts.Layer, g.scenes[1].opts.Layer}; !slices.Equal(got, []int16{10100, 7}) {
		t.Errorf("scene layers %v, want [10100 7]", got)
	}
	e, _, _ := newTestEngine(t, g)
	id, ok := e.ScreenLayerGroup("menus")
	if !ok || e.Groups().Options(id).From != 10100 {
		t.Errorf("group of menus: %v %v", id, ok)
	}
	if src := e.Post().Passes[0].Src; src != render.TargetGroup(1) || e.Groups().Options(1).From != 3 {
		t.Errorf("the pass reads %v, group 1 is %+v", src, e.Groups().Options(1))
	}
}

// TestCollisionLayerNames: the names of game.json are known before a room
// loads, for the tile layers of worlds and for scripts.
func TestCollisionLayerNames(t *testing.T) {
	g, err := loadBoth("", `{"start": {"world": "start/start.world.json"}, "collisionLayers": [{"name": "config-wall", "layer": 4}]}`)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { collision.NameLayers(map[collision.Layers]string{collision.Layer(4): ""}) })
	newTestEngine(t, g)
	if l, ok := collision.LayerNamed("config-wall"); !ok || l != collision.Layer(4) {
		t.Errorf("config-wall is %v, %v, want layer 4", l, ok)
	}
}

func TestScreenLayerErrors(t *testing.T) {
	const config = `{"start": {"world": "a.world.json"}, "screenLayers": [{"id": "menus"}]}`
	tests := []struct{ name, text, want string }{
		{"unknown name", `engine.Scene("a", engine.SceneOptions{Layer: "menu"})`, `game.gs:4:13: goscript: engine.Scene: Layer: game.json has no screen layer "menu"`},
		{"group on it", `engine.Group(engine.GroupConfig{From: 9000, To: 10000})`, `belong to the screen layer "menus"`},
		{"neither", `engine.Scene("a", engine.SceneOptions{Layer: 1.5})`, "or the name of a screen layer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := loadBoth(tt.text, config); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want %q", err, tt.want)
			}
		})
	}
}

// TestRoomHooks runs a game whose system goes to a room and back: the
// script functions engine.Func names run as OnEnter and OnLeave.
func TestRoomHooks(t *testing.T) {
	g, err := loadText([]byte(`package main

func main() {
	engine.Rooms(engine.RoomConfig{
		Out:     -1,
		In:      -1,
		OnEnter: engine.Func("global/lib/rooms", "Enter"),
		OnLeave: engine.Func("global/lib/rooms", "Leave"),
	})
	engine.System(engine.Simulate, "tour", "global/lib/rooms", "Tour")
	engine.StartWorld("start/start.world.json", "", "entry")
}
`))
	if err != nil {
		t.Fatal(err)
	}
	e, out, errs := newTestEngine(t, g)
	g.Start(e)
	gametest.StepUntil(t, e, 120, "the tour is back", func() bool { return strings.Contains(out.String(), "enter cave -> start") })
	if len(*errs) > 0 {
		t.Fatal(*errs)
	}
	want := []string{"enter start -> cave entry", "leave cave -> start", "enter cave -> start"}
	for _, w := range want {
		if !strings.Contains(out.String(), w) {
			t.Errorf("output lacks %q:\n%s", w, out.String())
		}
	}
}

// TestTransition: engine.Transition registers a shader transition with the
// director, also when engine.Rooms comes after it, and a GoTo with its name
// runs the shader with the old room's still.
func TestTransition(t *testing.T) {
	g, err := loadText([]byte(`package main

func main() {
	engine.Transition("tint", "global/shaders/tint.kage")
	engine.Rooms(engine.RoomConfig{Default: "tint"})
	engine.StartWorld("start/start.world.json", "", "entry")
}
`))
	if err != nil {
		t.Fatal(err)
	}
	e, _, errs := newTestEngine(t, g)
	g.Start(e)
	r := ecs.GetResource[room.Rooms](e.World())
	gametest.StepUntil(t, e, 120, "the first room", func() bool { return r.Room() != "" && !r.Busy() })
	if !r.GoTo("cave", "entry", room.Seconds(0.1, 0.1)) {
		t.Fatal("GoTo refused")
	}
	post := e.Post()
	if n := len(post.Passes); n != 2 || post.Passes[1].Extra[0] == 0 || post.Passes[1].Extra[0] != post.Passes[0].Out {
		t.Fatalf("passes %+v, want the copy of the old room and the tint shader reading it", post.Passes)
	}
	gametest.StepUntil(t, e, 120, "the transition ends", func() bool { return !r.Busy() })
	if r.Room() != "cave" || len(post.Passes) != 0 || len(*errs) > 0 {
		t.Errorf("room %q, %d passes, errors %v", r.Room(), len(post.Passes), *errs)
	}
}

// TestConfigTransitions: the transitions of game.json run with their own
// times, beside those of game.gs, and defaultTransition is the one of a GoTo
// without a name.
func TestConfigTransitions(t *testing.T) {
	g, err := loadBoth(`engine.Transition("plain", "global/shaders/tint.kage")
	engine.Rooms(engine.RoomConfig{Out: 0.2})`, `{
	"start": { "world": "start/start.world.json", "spawn": "entry" },
	"transitions": [{ "name": "tint", "shader": "global/shaders/tint.kage", "out": 0, "in": 0.1 }],
	"defaultTransition": "tint"
}`)
	if err != nil {
		t.Fatal(err)
	}
	e, _, errs := newTestEngine(t, g)
	g.Start(e)
	r := ecs.GetResource[room.Rooms](e.World())
	if got := r.Transitions(); !slices.Equal(got, []string{"fade", "cut", "tint", "plain"}) || r.DefaultTransition() != "tint" {
		t.Errorf("transitions %v, default %q", got, r.DefaultTransition())
	}
	gametest.StepUntil(t, e, 120, "the first room", func() bool { return r.Room() != "" && !r.Busy() })
	r.GoTo("cave", "entry")
	gametest.Step(t, e, 1)
	if r.Phase() == room.Out {
		t.Error("tint still covers after a tick, want at once")
	}
	gametest.StepUntil(t, e, 120, "the transition ends", func() bool { return !r.Busy() })
	r.GoTo("start", "entry", room.With("plain"))
	gametest.Step(t, e, 1)
	if r.Phase() != room.Out {
		t.Errorf("phase %v, want plain to take the time of engine.Rooms", r.Phase())
	}
	if len(*errs) > 0 {
		t.Errorf("errors %v", *errs)
	}
}

// TestRoomHookErrors checks that a hook naming a missing function or
// taking the wrong arguments is reported with the position of engine.Func,
// and the game goes on.
func TestRoomHookErrors(t *testing.T) {
	g, err := loadText([]byte(`package main

func main() {
	engine.Rooms(engine.RoomConfig{
		Out:     -1,
		In:      -1,
		OnEnter: engine.Func("global/lib/rooms", "Missing"),
		OnLeave: engine.Func("global/lib/rooms", "Enter"),
	})
	engine.System(engine.Simulate, "tour", "global/lib/rooms", "Tour")
	engine.StartWorld("start/start.world.json", "", "entry")
}
`))
	if err != nil {
		t.Fatal(err)
	}
	e, _, errs := newTestEngine(t, g)
	g.Start(e)
	gametest.StepUntil(t, e, 120, "both hooks failed", func() bool { return len(*errs) >= 3 })
	wants := [][]string{
		{"game.gs:7:23: engine.Rooms: field OnEnter: global/lib/rooms has no function Missing"},
		{"game.gs:8:23: engine.Rooms: field OnLeave:", "Enter takes 3 arguments, got 2"},
	}
	for _, want := range wants {
		found := false
		for _, err := range *errs {
			ok := true
			for _, w := range want {
				ok = ok && strings.Contains(err.Error(), w)
			}
			found = found || ok
		}
		if !found {
			t.Errorf("no error with %q in %v", want, *errs)
		}
	}
}
