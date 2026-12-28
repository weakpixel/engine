package host

import (
	"reflect"
	"testing"
	"time"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/script"
)

// glowGOD names the component host.Glow with a float field Level, which no
// package registers: the prefab stage builds it from the schema.
const glowGOD = `{"version":0,"components":[{"group":"host","name":"Glow","schema":{"type":"object",
"properties":{"Level":{"type":"number","format":"float"}},"required":["Level"]}}]}`

// moverDoc is a prefab of two objects: m moves 60 units right in half a
// second, g, attached to m, tweens host.Glow.Level from 0 to 10 in half a
// second.
const moverDoc = `{"objects":[
{"id":"m","components":{"Transform":{"Pos":{"X":0,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1}},
 "TweenMotion":{"Value":{"X":60,"Y":0},"Relative":true,"Seconds":0.5,"Ease":0,"Loop":1}}},
{"id":"g","components":{"Transform":{"Pos":{"X":0,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1}},
 "Parent":{"Entity":"m"},
 "host.Glow":{"Level":0},
 "TweenMotion":{"Field":"host.Glow.Level","Value":10,"Relative":false,"Seconds":0.5,"Ease":0,"Loop":1}}}]}`

// tick runs n ticks of e.
func tick(t *testing.T, e *game.Engine, n int) {
	t.Helper()
	for range n {
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
	}
}

// posX is the X position of the object id.
func posX(t *testing.T, e *game.Engine, s *editor.Session, id string) float32 {
	t.Helper()
	en, ok := s.Entity(id)
	if !ok {
		t.Fatalf("no object %s", id)
	}
	return ecs.GetComp[gfx.Transform](e.World(), en).Pos.X
}

// glowLevel is host.Glow.Level of the object g.
func glowLevel(t *testing.T, e *game.Engine, s *editor.Session) float32 {
	t.Helper()
	en, _ := s.Entity("g")
	c, ok := god.LookupComponent("host", "Glow")
	if !ok {
		t.Fatal("host.Glow is not registered")
	}
	v := e.World().GetCompOrNil(en, c.RuntimeID)
	if v == nil {
		t.Fatal("g has no host.Glow")
	}
	return reflect.ValueOf(v).Elem().FieldByName("Level").Interface().(float32)
}

// TestPrefabStageTweenMotion: in the prefab stage, a TweenMotion on the
// position and one on a schema component's field stand still in edit mode,
// run in Play and are back as written after Stop.
func TestPrefabStageTweenMotion(t *testing.T) {
	e, s, _ := openPrefabFiles(t, PrefabGame(), glowGOD, moverDoc, nil)
	tick(t, e, 30)
	if x, l := posX(t, e, s, "m"), glowLevel(t, e, s); x != 0 || l != 0 {
		t.Fatalf("edit mode moved m to %v and glow to %v", x, l)
	}
	for i := range 2 {
		s.Play()
		tick(t, e, 90)
		if x := posX(t, e, s, "m"); x < 59.9 || x > 60.1 {
			t.Errorf("play %d: m at X %v, want 60", i+1, x)
		}
		if l := glowLevel(t, e, s); l < 9.9 || l > 10.1 {
			t.Errorf("play %d: glow %v, want 10", i+1, l)
		}
		s.Stop()
		tick(t, e, 1)
		if x, l := posX(t, e, s, "m"), glowLevel(t, e, s); x != 0 || l != 0 {
			t.Fatalf("after Stop %d: m at X %v, glow %v", i+1, x, l)
		}
	}
}

// walkerDoc is a prefab whose object runs walker.gs.
const walkerDoc = `{"objects":[{"id":"w","components":{
"Transform":{"Pos":{"X":0,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1}},
"Script":{"File":"global/walker.gs"}}}]}`

const walkerScript = `package behavior
func Update(self, dt) { self.Transform.Pos.X += 1 }`

// TestPrefabStageScripts: a prefab's behavior runs in the stage's Play, not
// in edit mode and not with scripts off; turning them on during Play
// resumes it, and Stop puts the object back.
func TestPrefabStageScripts(t *testing.T) {
	e, s, rec := openPrefabFiles(t, PrefabGame(), "", walkerDoc, map[string]string{"global/walker.gs": walkerScript})
	tick(t, e, 10)
	if x := posX(t, e, s, "w"); x != 0 {
		t.Fatalf("the behavior ran in edit mode: X %v", x)
	}
	s.Play()
	// The script loads over HTTP first.
	for i := 0; posX(t, e, s, "w") == 0; i++ {
		if i == 400 {
			t.Fatalf("the behavior did not run in Play (error %v)", firstOfType(rec.msgs, "error"))
		}
		tick(t, e, 1)
		time.Sleep(5 * time.Millisecond)
	}
	moved := posX(t, e, s, "w")
	s.SetScripts(false)
	tick(t, e, 5)
	if x := posX(t, e, s, "w"); x != moved+1 && x != moved {
		// The tick SetScripts lands in may still be running scripts.
		t.Errorf("scripts off: X %v, was %v", x, moved)
	}
	off := posX(t, e, s, "w")
	tick(t, e, 5)
	if x := posX(t, e, s, "w"); x != off {
		t.Errorf("the behavior ran with scripts off: X %v, was %v", x, off)
	}
	s.SetScripts(true)
	tick(t, e, 3)
	if x := posX(t, e, s, "w"); x != off+3 {
		t.Errorf("scripts on again: X %v, want %v", x, off+3)
	}
	s.Stop()
	tick(t, e, 5) // edit mode, with the script loaded
	if x := posX(t, e, s, "w"); x != 0 {
		t.Errorf("after Stop: X %v", x)
	}
	if m := firstOfType(rec.msgs, "error"); m != nil {
		t.Errorf("error message: %v", m["message"])
	}
}

// TestPrefabStageOwnScripts: a Game.Prefab that installs scripts itself
// keeps its runtime (a second script.Install would panic).
func TestPrefabStageOwnScripts(t *testing.T) {
	g := newTestGame()
	var own *script.Runtime
	g.Prefab = func(e *game.Engine) { own = script.Install(e, script.Config{}) }
	e, _, err := Build(g.Game, Page{Stage: StagePrefab, Path: "a/one.prefab.json"})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if script.Of(e.World()) != own {
		t.Error("the host replaced the game's script runtime")
	}
}
