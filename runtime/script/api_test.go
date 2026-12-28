package script

import (
	"encoding/binary"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/runtime/camera"
	"github.com/weakpixel/engine/runtime/god"
	_ "github.com/weakpixel/engine/runtime/script/internal/gameexport" // the game's exports
	"github.com/weakpixel/engine/runtime/sound"
)

// apiBindings binds jump to Space and steer to the arrow keys.
const apiBindings = `{
  "version": 1,
  "mappings": {
    "gameplay": {
      "bindings": {
        "jump": [{ "control": "key:Space" }],
        "steer": [{ "composite": "axis", "neg": "key:ArrowLeft", "pos": "key:ArrowRight" }]
      }
    }
  }
}`

// apiPlayer is the example of the scripting guide's engine namespaces.
const apiPlayer = `package behavior
func Update(self, dt) {
	if input.Player(0).JustPressed("jump") {
		sound.Play("sfx/jump.wav")
		camera.AddTrauma(0.2)
		prefab.Spawn("global/prefabs/dust.prefab.json", comp.Transform{Pos: self.Transform.Pos})
	}
	self.Transform.Pos.X = math.Clamp(self.Transform.Pos.X, 0, 320)
}
`

// apiDust is a prefab of one Visual.
const apiDust = `{"objects": [{"id": "dust", "components": {
	"Transform": {"Scale": {"X": 1, "Y": 1}}, "Sprite": {"Layer": 2}}}]}`

// silentWAV returns a 16-bit stereo WAV of frames silent frames.
func silentWAV(frames int) []byte {
	n := frames * 4
	var b []byte
	b = append(b, "RIFF"...)
	b = binary.LittleEndian.AppendUint32(b, uint32(36+n))
	b = append(b, "WAVEfmt "...)
	b = binary.LittleEndian.AppendUint32(b, 16)
	b = binary.LittleEndian.AppendUint16(b, 1)
	b = binary.LittleEndian.AppendUint16(b, 2)
	b = binary.LittleEndian.AppendUint32(b, uint32(sound.DefaultSampleRate))
	b = binary.LittleEndian.AppendUint32(b, uint32(sound.DefaultSampleRate*4))
	b = binary.LittleEndian.AppendUint16(b, 4)
	b = binary.LittleEndian.AppendUint16(b, 16)
	b = append(b, "data"...)
	b = binary.LittleEndian.AppendUint32(b, uint32(n))
	return append(b, make([]byte, n)...)
}

// apiEngine is a test engine with input actions bound to keys, a sound and
// a prefab.
type apiEngine struct {
	*testEngine
	src *input.ManualSource
}

func newAPIEngine(t *testing.T, files map[string]string) *apiEngine {
	t.Helper()
	te := &testEngine{fs: fstest.MapFS{
		"input/bindings.json":             {Data: []byte(apiBindings)},
		"sfx/jump.wav":                    {Data: silentWAV(480)},
		"global/prefabs/dust.prefab.json": {Data: []byte(apiDust)},
	}, changes: make(chan []string, 4)}
	for name, src := range files {
		te.fs[name] = &fstest.MapFile{Data: []byte(src)}
	}
	acts := &input.Actions{}
	acts.Button("jump", "Jump.")
	acts.Axis("steer", "Steer.")
	cfg, src := gametest.Config(game.Config{FS: te.fs, AssetChanges: te.changes,
		OnAssetError: func(err error) { te.errors = append(te.errors, err) },
		Input:        game.InputConfig{Actions: acts, Bindings: "input/bindings.json"}})
	te.e = game.New(cfg)
	t.Cleanup(func() { te.e.Close() })
	te.rt = Install(te.e, Config{OnError: func(err error) { te.errors = append(te.errors, err) }, Output: &te.out})
	te.w = te.e.World()
	te.e.Input().Player(0).Push("gameplay")
	return &apiEngine{te, src}
}

// press holds k down for the next tick and releases it after.
func (ae *apiEngine) press(t *testing.T, k input.Key) {
	t.Helper()
	ae.src.Frame.Keys.Set(k)
	gametest.Step(t, ae.e, 1)
	ae.src.Frame.Keys.Clear(k)
}

func TestEngineAPIExample(t *testing.T) {
	ae := newAPIEngine(t, map[string]string{"player.gs": apiPlayer})
	ae.e.AddRunner(game.StageSimulate, "behaviors", Behaviors())
	player := ae.w.NewEntity(gfx.Transform{Pos: gfx.Vec2{X: 400, Y: 5}}, Behavior{File: Load(ae.e.Assets().Global(), "player.gs")})
	gametest.StepUntil(t, ae.e, 30, "the script clamps the player", func() bool {
		return ecs.GetComp[gfx.Transform](ae.w, player).Pos.X == 320
	})
	if !StoreOf(ae.e.Assets()).Get(Load(ae.e.Assets().Global(), "player.gs")).DepsDone() {
		t.Fatal("the script ran before its constant keys loaded")
	}
	ae.press(t, input.KeySpace)
	gametest.Step(t, ae.e, 1)
	if len(ae.errors) > 0 {
		t.Fatal(ae.errors)
	}
	if got := ae.e.CameraRig().Trauma(); got <= 0 {
		t.Errorf("trauma = %v, want > 0", got)
	}
	n := 0
	for e, tr := range ecs.NewView1[gfx.Transform](ae.w).Each() {
		if key, _ := god.PrefabOf(ae.w, e); key == "global/prefabs/dust.prefab.json" {
			n++
			if tr.Pos != (gfx.Vec2{X: 320, Y: 5}) {
				t.Errorf("dust at %v, want (320, 5)", tr.Pos)
			}
		}
	}
	if n != 1 {
		t.Fatalf("%d dust prefabs, want 1", n)
	}
}

func TestEngineAPINamespaces(t *testing.T) {
	ae := newAPIEngine(t, nil)
	gametest.Step(t, ae.e, 2) // the bindings load
	target := ae.w.NewEntity(gfx.Transform{})
	other := ae.w.NewEntity(gfx.Transform{}, camera.Target{})
	m := ae.load(t, `
func numbers() {
	return math.Lerp(0, 10, 0.25), math.Clamp(5, 0, 3), math.Abs(-2), math.Min(1, 2), math.Max(1, 2), math.Sqrt(16), math.Pi > 3.14, math.EaseInQuad(0.5)
}
func rects() {
	r := rect.XYWH(0, 0, 10, 20)
	return rect.Contains(r, vec2(5, 5)), rect.Contains(r, vec2(5, 25)), rect.Overlaps(r, rect.Centered(vec2(10, 10), vec2(4, 4))), rect.Center(r), rect.Size(r), r.Max.Y
}
func randoms() {
	math.Seed(7)
	a := math.Rand()
	math.Seed(7)
	b := math.Rand()
	n := math.RandInt(3, 3)
	return a == b, a >= 0 && a < 1, n
}
func cam(e) {
	camera.SetZoom(2)
	camera.SetBounds(rect.XYWH(0, 0, 100, 100))
	camera.Follow(e)
	return camera.Zoom(), camera.Pos()
}
func volume() {
	sound.SetVolume("music", 0.5)
	return sound.Volume("music")
}
func badBus() { sound.SetVolume("loud", 1) }
func inputs() {
	p := input.Player(0)
	return p.Down("jump"), p.HeldTicks("jump"), p.Axis("steer"), input.Any().Down("jump"), p
}
func badAction() { return input.Player(0).Down("fly") }
func wrongKind() { return input.Player(0).Axis("jump") }
func badPlayer() { return input.Player(3) }
func ready() { return prefab.Ready(prefab.Load("global/prefabs/dust.prefab.json")) }
func notReady() { return prefab.Spawn("global/prefabs/missing.prefab.json") }
func wrongArg() { sound.Play(3) }
func wrongCount() { f := list{camera.AddTrauma}[0]; f() }
func noWorld() { room.SetLayerVisible("fx", false) }
func layerShown() { return room.LayerVisible("fx") }
`)
	check := func(fn, want string, args ...goscript.Value) {
		t.Helper()
		res, err := ae.call(t, m, fn, args...)
		if err != nil {
			t.Fatalf("%s: %v", fn, err)
		}
		if got := format(res); got != want {
			t.Errorf("%s = %s, want %s", fn, got, want)
		}
	}
	check("numbers", "2.5 3 2 1 2 4 true 0.25")
	check("rects", "true false true Vec2(5, 10) Vec2(10, 20) 20")
	check("randoms", "true true 3")
	check("cam", "2 Vec2(0, 0)", ae.entity(target))
	if !ae.w.HasComp(target, ecs.RegisterComp[camera.Target]()) || ae.w.HasComp(other, ecs.RegisterComp[camera.Target]()) {
		t.Error("camera.Follow did not move the target")
	}
	if b := ae.e.CameraRig().Bounds; b.Max.X != 100 {
		t.Errorf("bounds = %v", b)
	}
	check("volume", "0.5")
	check("layerShown", "false")

	ae.src.Frame.Keys.Set(input.KeySpace)
	ae.src.Frame.Keys.Set(input.KeyArrowRight)
	gametest.Step(t, ae.e, 1)
	check("inputs", "true 1 1 true Player(0)")
	check("ready", "false")
	gametest.Step(t, ae.e, 2)
	check("ready", "true")

	for fn, want := range map[string]string{
		"badBus":     `sound.SetVolume: unknown bus "loud"`,
		"badAction":  `Player.Down: unknown action "fly"`,
		"wrongKind":  `Player.Axis: action "jump" is Button, not Axis`,
		"badPlayer":  "input.Player: no player 3: the game has 1",
		"notReady":   "prefab.Spawn: global/prefabs/missing.prefab.json",
		"wrongArg":   "sound.Play: argument 1: want Sound or a key, got int",
		"wrongCount": "camera.AddTrauma: want 1 arguments, got 0",
		"noWorld":    "room.SetLayerVisible: no world is loaded",
	} {
		if _, err := ae.call(t, m, fn); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v, want %q", fn, err, want)
		}
	}
}

// TestAllocsEngineAPI: the calls of a tick that reads input, plays a sound
// by constant key and shakes the camera allocate nothing once the key is
// loaded.
func TestAllocsEngineAPI(t *testing.T) {
	ae := newAPIEngine(t, nil)
	gametest.Step(t, ae.e, 2)
	m := ae.load(t, `
func tick() {
	p := input.Player(0)
	if p.Down("jump") || p.JustPressed("jump") || p.PressedWithin("jump", 3) || p.Axis("steer") > 0 || input.Any().Down("jump") {
		return 1
	}
	sound.Play("sfx/jump.wav")
	camera.AddTrauma(0.01)
	return math.Clamp(math.Lerp(0, 1, 0.5), 0, 1)
}
`)
	f := m.Func("tick")
	ctx := ae.ctx()
	res := make([]goscript.Value, 1)
	run := func() {
		ae.rt.begin(ctx)
		_, err := f.Call(nil, res)
		ae.rt.end()
		if err != nil {
			t.Fatal(err)
		}
	}
	for range 200 {
		run() // warm up: the key loads once, the sound queue grows to fit
	}
	if n := testing.AllocsPerRun(50, run); n != 0 {
		t.Fatalf("%v allocs per call, want 0", n)
	}
}

// TestGameExports: functions a game marks +script:export:ns=game are in
// its scripts' environment after wpix gen.
func TestGameExports(t *testing.T) {
	te := newTestEngine(t, nil)
	e := te.w.NewEntity()
	m := te.load(t, `
func f(e) { return game.Double(21), game.Greet("bob"), game.Same(e, e) }
func g() { return game.Greet("") }
`)
	res, err := te.call(t, m, "f", te.entity(e))
	if err != nil || format(res) != "42 hello bob true" {
		t.Fatalf("f = %s, %v", format(res), err)
	}
	if _, err := te.call(t, m, "g"); err == nil || !strings.HasSuffix(err.Error(), "game.Greet: no name") {
		t.Fatalf("g: error %v", err)
	}
}
