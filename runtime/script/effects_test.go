package script

import (
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/room"
	"github.com/weakpixel/engine/runtime/tilemap"
)

func TestAnimNamespace(t *testing.T) {
	te := newTestEngine(t, nil)
	e := te.w.NewEntity(gfx.Transform{}, gfx.Sprite{}, gfx.Animator{Speed: 1})
	bare := te.w.NewEntity(gfx.Transform{})
	m := te.load(t, `
func run(e) { anim.Play(e, "chars/hero.aseprite.json#run") }
func idle(e) { anim.Play(e, "chars/hero.aseprite.json#idle") }
func restart(e) { anim.Restart(e) }
func state(e) { return anim.Done(e), anim.Frame(e) }
`)
	an := ecs.GetComp[gfx.Animator](te.w, e)
	if _, err := te.call(t, m, "run", te.entity(e)); err != nil {
		t.Fatal(err)
	}
	run := an.Clip
	if run.IsZero() {
		t.Fatal("Play did not set the clip")
	}
	an.Time, an.Frame, an.Done = time.Second, 3, true
	if _, err := te.call(t, m, "run", te.entity(e)); err != nil || an.Time != time.Second || an.Clip != run {
		t.Fatalf("Play of the playing clip restarted it: Time %v, %v", an.Time, err)
	}
	if res, err := te.call(t, m, "state", te.entity(e)); err != nil || format(res) != "true 3" {
		t.Fatalf("state = %s, %v", format(res), err)
	}
	if _, err := te.call(t, m, "restart", te.entity(e)); err != nil || an.Time != 0 || an.Frame != 0 || an.Done {
		t.Fatalf("Restart: %+v, %v", an, err)
	}
	an.Time = time.Second
	if _, err := te.call(t, m, "idle", te.entity(e)); err != nil || an.Clip == run || an.Time != 0 {
		t.Fatalf("Play of another clip: %+v, %v", an, err)
	}
	if _, err := te.call(t, m, "run", te.entity(bare)); err == nil || !strings.Contains(err.Error(), "anim.Play: entity") || !strings.Contains(err.Error(), "has no Animator") {
		t.Fatalf("Play without an Animator: %v", err)
	}
}

func TestParticlesNamespace(t *testing.T) {
	te := newTestEngine(t, nil)
	m := te.load(t, `
func play() { return particles.Play("fx/spark.fx.json", vec2(3, 4)) }
func stop(e) { particles.Stop(e) }
func restart(e) { particles.Restart(e) }
func overrides(e) { return e.ParticleEmitter.Overrides }
`)
	res, err := te.call(t, m, "play")
	if err != nil {
		t.Fatal(err)
	}
	e, _ := entityOf(te.rt.entityType, res[0])
	c := ecs.GetCompOrNil[gfx.ParticleEmitter](te.w, e)
	if c == nil || !c.DespawnOnDone || c.Effect.IsZero() || ecs.GetComp[gfx.Transform](te.w, e).Pos != (gfx.Vec2{X: 3, Y: 4}) {
		t.Fatalf("spawned emitter %+v", c)
	}
	if te.e.SceneOf(e) != te.e.Root() {
		t.Fatal("the emitter does not belong to the calling scene")
	}
	if _, err := te.call(t, m, "stop", res[0]); err != nil || !c.Stop {
		t.Fatalf("Stop: %v, Stop=%v", err, c.Stop)
	}
	c.Time, c.Done = 2, true
	if _, err := te.call(t, m, "restart", res[0]); err != nil || c.Stop || c.Time != 0 || c.Done {
		t.Fatalf("Restart: %+v, %v", c, err)
	}
	if _, err := te.call(t, m, "stop", goscript.Value{}); err == nil || !strings.Contains(err.Error(), "particles.Stop: entity 0:0 is not alive") {
		t.Fatalf("Stop of nil: %v", err)
	}
	// The per-emitter overrides are a list: not reachable from scripts.
	if _, err := te.call(t, m, "overrides", res[0]); err == nil || !strings.Contains(err.Error(), "is not reachable from scripts") {
		t.Fatalf("reading Overrides: %v", err)
	}
}

func TestRoomNamespace(t *testing.T) {
	te := newTestEngine(t, nil)
	m := te.load(t, `
func state() { return room.Room(), room.Busy(), room.JustEntered() }
`)
	if _, err := te.call(t, m, "state"); err == nil || !strings.Contains(err.Error(), "room.Room: rooms are not installed") {
		t.Fatalf("without room.Install: %v", err)
	}
	room.Install(te.e, room.Config{})
	if res, err := te.call(t, m, "state"); err != nil || format(res) != " false false" {
		t.Fatalf("state = %q, %v", format(res), err)
	}
}

// TestRoomNamespaceWorld checks room.GoToWorld and room.World on a native
// world.
func TestRoomNamespaceWorld(t *testing.T) {
	te := newTestEngine(t, map[string]string{
		"w.world.json": `{"format":"weakpixel.world","version":0,"defaultRoom":"a","tileSize":{"x":8,"y":8},
			"layers":[{"id":"main","kind":"objects"}],"tilesets":[],
			"rooms":[{"id":"a","position":{"x":0,"y":0},"size":{"x":8,"y":8},
				"objects":[{"components":{"Transform":{"Pos":{"X":1,"Y":1},"Rot":0,"Scale":{"X":1,"Y":1}},"SpawnPoint":{"Name":"s"}}}]}]}`,
	})
	m := te.load(t, `
func enter() bool { return room.GoToWorld("w.world.json", "", "s") }
func where() { return room.World(), room.Room() }
`)
	rooms := room.Install(te.e, room.Config{OnError: func(err error) { t.Error(err) }})
	if res, err := te.call(t, m, "enter"); err != nil || format(res) != "true" {
		t.Fatalf("enter = %q, %v", format(res), err)
	}
	for range 60 {
		if !rooms.Busy() {
			break
		}
		if err := te.e.Update(); err != nil {
			t.Fatal(err)
		}
	}
	if res, err := te.call(t, m, "where"); err != nil || format(res) != "w.world.json a" {
		t.Fatalf("where = %q, %v", format(res), err)
	}
}

// layerEffectWorld has a layer with an effect, lights, and one without.
const layerEffectWorld = `{"format":"weakpixel.world","version":0,"defaultRoom":"a","tileSize":{"x":8,"y":8},
	"layers":[{"id":"main","kind":"objects"},{"id":"lights","kind":"objects","effect":{"params":[0.5,0,0,2],"blend":"multiply","clear":"#ffffff"}}],
	"tilesets":[],"rooms":[{"id":"a","position":{"x":0,"y":0},"size":{"x":8,"y":8},"objects":[]}]}`

// TestRoomLayerEffect: scripts read and change the effect of a world layer
// without allocating, and a wrong use names what is wrong.
func TestRoomLayerEffect(t *testing.T) {
	te := newTestEngine(t, map[string]string{"w.world.json": layerEffectWorld})
	m := te.load(t, `
func get(i) { return room.LayerParam("lights", i) }
func grow() {
	room.SetLayerParam("lights", 1, room.LayerParam("lights", 1) + 0.25)
	room.SetLayerClear("lights", rgba(200, 100, 0, 128))
	room.SetLayerGlow("lights", room.LayerGlow("lights") + 1.5)
}
func unknown() { room.SetLayerParam("nope", 0, 1) }
func none() { room.SetLayerParam("main", 0, 1) }
func noneRead() { return room.LayerParam("main", 0) }
func noneClear() { room.SetLayerClear("main", rgba(1, 2, 3, 255)) }
func noneGlow() { room.SetLayerGlow("main", 1) }
func low() { room.SetLayerParam("lights", -1, 1) }
func high() { return room.LayerParam("lights", 4) }
func clear() { return room.LayerClear("lights") == rgba(200, 100, 0, 128) }
func reset() { room.ResetLayer("lights") }
func resetUnknown() { room.ResetLayer("nope") }
`)
	fails := func(fn, want string) {
		t.Helper()
		if _, err := te.call(t, m, fn); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v, want %q", fn, err, want)
		}
	}
	fails("low", "room.SetLayerParam: no world is loaded")
	rm, err := te.e.LoadRoom("w.world.json", "", tilemap.SpawnOptions{})
	if err != nil {
		t.Fatal(err)
	}
	gametest.StepUntil(t, te.e, 60, "the room spawns", rm.Spawned)

	if res, err := te.call(t, m, "get", goscript.Int(3)); err != nil || format(res) != "2" {
		t.Fatalf("Params.w = %q, %v", format(res), err)
	}
	if _, err := te.call(t, m, "grow"); err != nil {
		t.Fatal(err)
	}
	g, _ := te.e.WorldLayerGroup("lights")
	o := te.e.Groups().Options(g)
	if o.Params != [4]float32{0.5, 0.25, 0, 2} || o.Clear != (color.RGBA{R: 100, G: 50, A: 128}) || o.Blend != render.BlendMultiply || o.Glow != (render.Glow{Threshold: 0.7, Strength: 1.5, Radius: 1}) {
		t.Errorf("group %+v", o)
	}
	fails("unknown", `room.SetLayerParam: the world has no layer "nope"`)
	fails("none", `room.SetLayerParam: layer "main" has no effect in the world file`)
	fails("noneRead", `room.LayerParam: layer "main" has no effect`)
	fails("noneClear", `room.SetLayerClear: layer "main" has no effect`)
	fails("noneGlow", `room.SetLayerGlow: layer "main" has no effect`)
	fails("low", "room.SetLayerParam: param -1 is not in 0..3")
	fails("high", "room.LayerParam: param 4 is not in 0..3")

	fails("resetUnknown", `room.ResetLayer: the world has no layer "nope"`)
	if res, err := te.call(t, m, "clear"); err != nil || format(res) != "true" {
		t.Errorf("LayerClear is what was set: %q, %v", format(res), err)
	}
	if _, err := te.call(t, m, "reset"); err != nil {
		t.Fatal(err)
	}
	if o := te.e.Groups().Options(g); o.Params != [4]float32{0.5, 0, 0, 2} || o.Clear != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Errorf("after ResetLayer: group %+v", o)
	}

	ctx, f := te.ctx(), m.Func("grow")
	run := func() {
		te.rt.begin(ctx)
		_, err := f.Call(nil, nil)
		te.rt.end()
		if err != nil {
			t.Fatal(err)
		}
	}
	run()
	if n := testing.AllocsPerRun(50, run); n != 0 {
		t.Errorf("%v allocs per call, want 0", n)
	}
}

// TestRoomNamespaceLayer: room.Layer finds the render layers of the current
// world's layers by id, and a spawned emitter lands on them.
func TestRoomNamespaceLayer(t *testing.T) {
	te := newTestEngine(t, map[string]string{
		"w.world.json": `{"format":"weakpixel.world","version":0,"defaultRoom":"a","tileSize":{"x":8,"y":8},
			"layers":[{"id":"main","kind":"objects"},{"id":"lights","kind":"objects","effect":{"blend":"multiply","clear":"#202040"}}],
			"tilesets":[],"rooms":[{"id":"a","position":{"x":0,"y":0},"size":{"x":8,"y":8},"objects":[]}]}`,
	})
	m := te.load(t, `
func layer(id) { return room.Layer(id) }
func light() { return world.Spawn(comp.Transform{}, comp.ParticleEmitter{Layer: room.Layer("lights") + 5}) }
`)
	fails := func(id, want string) {
		t.Helper()
		if _, err := te.call(t, m, "layer", goscript.String(id)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("layer(%q): error %v, want %q", id, err, want)
		}
	}
	fails("lights", "room.Layer: no world is loaded")

	r, err := te.e.LoadRoom("w.world.json", "a", tilemap.SpawnOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for range 60 {
		if r.Spawned() || r.Err() != nil {
			break
		}
		if err := te.e.Update(); err != nil {
			t.Fatal(err)
		}
	}
	if !r.Spawned() {
		t.Fatalf("the room did not spawn: %v", r.Err())
	}
	for id, want := range map[string]string{"main": "0", "lights": "100"} {
		if res, err := te.call(t, m, "layer", goscript.String(id)); err != nil || format(res) != want {
			t.Errorf("layer(%q) = %s, %v, want %s", id, format(res), err, want)
		}
	}
	fails("nope", `room.Layer: the world has no layer "nope"`)

	res, err := te.call(t, m, "light")
	if err != nil {
		t.Fatal(err)
	}
	e, _ := entityOf(te.rt.entityType, res[0])
	if got := ecs.GetComp[gfx.ParticleEmitter](te.w, e).Layer; got != 105 {
		t.Errorf("the light is on render layer %d, want 105", got)
	}
}

// TestOwnLayerEffect: a script changes the effect of the active room, also of
// a layer that has none in the world.
func TestOwnLayerEffect(t *testing.T) {
	world := strings.Replace(layerEffectWorld, `"objects":[]}`,
		`"objects":[],"effects":{"main":{"params":[1,0,0,0]},"lights":{"off":true}}}`, 1)
	te := newTestEngine(t, map[string]string{"w.world.json": world})
	m := te.load(t, `
func storm() {
	room.SetOwnLayerParam("main", 0, room.OwnLayerParam("main", 0) + 0.5)
	room.SetOwnLayerClear("main", rgba(0, 0, 40, 255))
	room.SetOwnLayerGlow("main", 2)
	return room.OwnLayerParam("main", 0)
}
func clear() { return room.OwnLayerClear("main") == rgba(0, 0, 40, 255) && room.OwnLayerGlow("main") == 2 }
func reset() { room.ResetLayer("main"); return room.OwnLayerParam("main", 0) }
func off() { room.SetOwnLayerParam("lights", 0, 1) }
func high() { room.SetOwnLayerParam("main", 4, 1) }
func unknown() { return room.OwnLayerClear("nope") }
`)
	rm, err := te.e.LoadRoom("w.world.json", "", tilemap.SpawnOptions{})
	if err != nil {
		t.Fatal(err)
	}
	gametest.StepUntil(t, te.e, 60, "the room spawns", rm.Spawned)
	for _, c := range []struct{ fn, want string }{{"storm", "1.5"}, {"storm", "2"}, {"clear", "true"}, {"reset", "1"}} {
		if res, err := te.call(t, m, c.fn); err != nil || format(res) != c.want {
			t.Errorf("%s = %q, %v, want %s", c.fn, format(res), err, c.want)
		}
	}
	for fn, want := range map[string]string{
		"off":     `room.SetOwnLayerParam: layer "lights" has no effect in the active room`,
		"high":    "room.SetOwnLayerParam: param 4 is not in 0..3",
		"unknown": `room.OwnLayerClear: the world has no layer "nope"`,
	} {
		if _, err := te.call(t, m, fn); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v, want %q", fn, err, want)
		}
	}
}
