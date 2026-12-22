package script

import (
	"strings"
	"testing"
	"time"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/room"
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
