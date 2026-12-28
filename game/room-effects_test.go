package game

import (
	"image/color"
	"strings"
	"testing"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/tilemap"
	"github.com/weakpixel/engine/runtime/worldmap"
	"github.com/weakpixel/engine/formats/worldfile"
)

// effectWorld is roomWorld with a red clear color on fx, and blue in loft.
var effectWorld = strings.NewReplacer(`"clear":"#00000000"`, `"clear":"#ff0000"`,
	`{"id":"loft",`, `{"id":"loft","effects":{"fx":{"clear":"#0000ff"}},`).Replace(roomWorld(`[]`))

var (
	worldRed = color.RGBA{R: 255, A: 255}
	loftBlue = color.RGBA{B: 255, A: 255}
)

// fxClear returns the clear color that the layer fx shows.
func fxClear(t *testing.T, e *Engine) color.RGBA {
	t.Helper()
	g, ok := e.WorldLayerGroup("fx")
	if !ok {
		t.Fatal("no group for fx")
	}
	return e.Groups().Options(g).Clear
}

func TestRoomEffects(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, effectWorld), nil)
	want := func(when string, c color.RGBA) {
		t.Helper()
		if got := fxClear(t, e); got != c {
			t.Errorf("%s: clear %v, want %v", when, got, c)
		}
	}
	start := loadRoom(t, e, "start")
	want("start", worldRed)
	loft, err := e.LoadRoom("w.world.json", "loft", tilemap.SpawnOptions{KeepEffects: true})
	if err != nil {
		t.Fatal(err)
	}
	mustPanic(t, "game: ApplyRoomEffects: not a spawned room", func() { e.ApplyRoomEffects(loft) })
	update(t, e, 5)
	if !loft.Spawned() {
		t.Fatal("loft did not spawn")
	}
	want("loft beside start", worldRed)

	e.ApplyRoomEffects(loft)
	want("loft applied", loftBlue)
	e.SetWorldLayerClear("fx", gfx.RGBA(0, 255, 0, 255))
	want("the world's value set in loft", loftBlue)
	e.UnloadRoom(loft)
	want("back in start", color.RGBA{G: 255, A: 255})
	e.ResetWorldLayer("fx")
	want("reset", worldRed)

	// A room that only ever stood beside takes over from no one.
	beside, err := e.LoadRoom("w.world.json", "loft", tilemap.SpawnOptions{KeepEffects: true})
	if err != nil {
		t.Fatal(err)
	}
	update(t, e, 5)
	e.UnloadRoom(start)
	want("start gone", worldRed)

	e.ApplyRoomEffects(beside)
	if n := testing.AllocsPerRun(50, func() { e.ApplyRoomEffects(beside); e.syncRoomEffects() }); n != 0 {
		t.Errorf("%v allocs, want 0", n)
	}
	e.UnloadRoom(beside)
	mustPanic(t, "game: ApplyRoomEffects: not a spawned room", func() { e.ApplyRoomEffects(beside) })
}

// TestRoomEffectsReload: a reload changes the active room's values in place,
// together with the world's.
func TestRoomEffectsReload(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, effectWorld), nil)
	loadRoom(t, e, "loft")
	for _, tt := range []struct {
		name, old, new string
		want           color.RGBA
	}{
		{"another color", `"#0000ff"`, `"#00ff00"`, color.RGBA{G: 255, A: 255}},
		{"the world's color", `"#ff0000"`, `"#ffffff"`, loftBlue},
		{"removed", `"effects":{"fx":{"clear":"#0000ff"}},`, ``, worldRed},
		{"back", ``, ``, loftBlue},
	} {
		e.SetWorldData("w.world.json", []byte(strings.Replace(effectWorld, tt.old, tt.new, 1)))
		update(t, e, 5)
		if got := fxClear(t, e); got != tt.want {
			t.Errorf("%s: clear %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestRoomEffectsOtherWorld: a room's values are for its own world's layers,
// also when the installed world has a layer of the same id.
func TestRoomEffectsOtherWorld(t *testing.T) {
	files := roomFiles(t, effectWorld)
	other := *files["w.world.json"]
	other.Data = []byte(strings.Replace(roomWorld(`[]`), `"clear":"#00000000"`, `"clear":"#ffffff"`, 1))
	files["v.world.json"] = &other
	e := newRoomEngine(t, files, nil)
	loadRoom(t, e, "loft")
	if _, err := e.LoadRoom("v.world.json", "start", tilemap.SpawnOptions{KeepEffects: true}); err != nil {
		t.Fatal(err)
	}
	update(t, e, 5)
	if got := fxClear(t, e); got != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Errorf("clear %v, want the installed world's", got)
	}
}

// TestLayerEffectMethods: the methods on world layers and screen layers read
// and change the effect without allocating, and name a wrong use.
func TestLayerEffectMethods(t *testing.T) {
	cfg := Config{NoAudio: true, InlineAssets: true, FS: roomFiles(t, effectWorld),
		ScreenLayers: []worldmap.ScreenLayer{{ID: "actors"}, {ID: "fx", Effect: &worldfile.Effect{Clear: "#ff0000"}}}}
	e := New(cfg)
	t.Cleanup(e.Close)
	mustPanic(t, `game: SetWorldLayerParam: unknown layer "fx"`, func() { e.SetWorldLayerParam("fx", 0, 1) })
	loadRoom(t, e, "start")

	red, green := gfx.RGBA(255, 0, 0, 255), gfx.RGBA(0, 255, 0, 255)
	for _, m := range []struct {
		kind     string
		setParam func(string, int, float32)
		param    func(string, int) float32
		setClear func(string, gfx.Color)
		clear    func(string) gfx.Color
		setGlow  func(string, float32)
		glow     func(string) float32
		reset    func(string)
	}{
		{"WorldLayer", e.SetWorldLayerParam, e.WorldLayerParam, e.SetWorldLayerClear, e.WorldLayerClear, e.SetWorldLayerGlow, e.WorldLayerGlow, e.ResetWorldLayer},
		{"ScreenLayer", e.SetScreenLayerParam, e.ScreenLayerParam, e.SetScreenLayerClear, e.ScreenLayerClear, e.SetScreenLayerGlow, e.ScreenLayerGlow, e.ResetScreenLayer},
	} {
		t.Run(m.kind, func(t *testing.T) {
			change := func() { m.setParam("fx", 3, m.param("fx", 3)+1); m.setClear("fx", green); m.setGlow("fx", 2) }
			change()
			if m.param("fx", 3) != 1 || m.clear("fx") != green || m.glow("fx") != 2 {
				t.Errorf("param %v, clear %v, glow %v", m.param("fx", 3), m.clear("fx"), m.glow("fx"))
			}
			m.reset("fx")
			if m.param("fx", 3) != 0 || m.clear("fx") != red || m.glow("fx") != 0 {
				t.Errorf("after the reset: param %v, clear %v, glow %v", m.param("fx", 3), m.clear("fx"), m.glow("fx"))
			}
			if n := testing.AllocsPerRun(50, func() { change(); m.reset("fx") }); n != 0 {
				t.Errorf("%v allocs, want 0", n)
			}
			m.reset("actors") // a layer without an effect has its visibility
			mustPanic(t, "game: Set"+m.kind+`Param: layer "actors" has no effect`, func() { m.setParam("actors", 0, 1) })
			mustPanic(t, "game: Set"+m.kind+"Param: param 4 is not in 0..3", func() { m.setParam("fx", 4, 1) })
			mustPanic(t, "game: "+m.kind+"Param: param -1 is not in 0..3", func() { m.param("fx", -1) })
			mustPanic(t, "game: Set"+m.kind+`Clear: unknown layer "nope"`, func() { m.setClear("nope", red) })
			mustPanic(t, "game: "+m.kind+`Clear: layer "actors" has no effect`, func() { m.clear("actors") })
			mustPanic(t, "game: Set"+m.kind+`Glow: layer "actors" has no effect`, func() { m.setGlow("actors", 1) })
			mustPanic(t, "game: "+m.kind+`Glow: unknown layer "nope"`, func() { m.glow("nope") })
			mustPanic(t, "game: Reset"+m.kind+`: unknown layer "nope"`, func() { m.reset("nope") })
		})
	}
}

// stormWorld gives the room loft, and only it, an effect on the layer back.
var stormWorld = strings.Replace(effectWorld, `"effects":{"fx":{"clear":"#0000ff"}}`,
	`"effects":{"fx":{"off":true},"back":{"params":[1,0,0,0],"clear":"#0000ff"}}`, 1)

// TestRoomLayerValues: game code changes the effect of the active room, the
// change stays while other rooms load beside it, and it ends with the room.
func TestRoomLayerValues(t *testing.T) {
	e := newRoomEngine(t, roomFiles(t, stormWorld), nil)
	mustPanic(t, `game: SetRoomLayerParam: unknown layer "back"`, func() { e.SetRoomLayerParam("back", 0, 1) })
	if e.RoomLayerEffect("back") {
		t.Error("an effect without a world")
	}
	start := loadRoom(t, e, "start")
	mustPanic(t, `game: SetRoomLayerParam: layer "back" has no effect in the active room`, func() { e.SetRoomLayerParam("back", 0, 1) })
	e.SetRoomLayerClear("fx", gfx.RGBA(0, 255, 0, 255))
	if got := fxClear(t, e); got != (color.RGBA{G: 255, A: 255}) || e.WorldLayerClear("fx") != gfx.RGBA(255, 0, 0, 255) {
		t.Errorf("fx shows %v, the world's is %v", got, e.WorldLayerClear("fx"))
	}

	loft := loadRoom(t, e, "loft")
	if e.RoomLayerEffect("fx") || !e.RoomLayerEffect("back") || e.RoomLayerParam("back", 0) != 1 {
		t.Fatal("loft does not show its own effects")
	}
	mustPanic(t, "game: RoomLayerParam: param 4 is not in 0..3", func() { e.RoomLayerParam("back", 4) })
	mustPanic(t, `game: SetWorldLayerParam: layer "back" has no effect`, func() { e.SetWorldLayerParam("back", 0, 1) })
	e.SetRoomLayerParam("back", 0, 5)
	e.UnloadRoom(start)
	if _, err := e.LoadRoom("w.world.json", "start", tilemap.SpawnOptions{KeepEffects: true}); err != nil {
		t.Fatal(err)
	}
	update(t, e, 5)
	if got := e.RoomLayerParam("back", 0); got != 5 {
		t.Errorf("param %v after a room loaded beside, want 5", got)
	}

	// A reload that leaves the room's entry alone keeps the change.
	e.SetWorldData("w.world.json", []byte(strings.Replace(stormWorld, `"#ff0000"`, `"#ffffff"`, 1)))
	update(t, e, 5)
	if got := e.RoomLayerParam("back", 0); got != 5 {
		t.Errorf("param %v after a reload of something else, want 5", got)
	}
	e.SetWorldData("w.world.json", []byte(strings.Replace(stormWorld, `[1,0,0,0]`, `[2,0,0,0]`, 1)))
	update(t, e, 5)
	if got := e.RoomLayerParam("back", 0); got != 2 {
		t.Errorf("param %v after a reload of the entry, want 2", got)
	}

	e.SetRoomLayerParam("back", 0, 5)
	e.ApplyRoomEffects(loft)
	if got := e.RoomLayerParam("back", 0); got != 2 {
		t.Errorf("param %v after entering again, want 2", got)
	}
	e.UnloadRoom(loft)
	if e.RoomLayerEffect("back") || !e.RoomLayerEffect("fx") {
		t.Error("the loft's effects show without it")
	}
}
