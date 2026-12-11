package editor

import (
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/script"
)

// TestStagePlayStop: a prefab stage plays like a level (the game's systems
// run, Step works in edit mode, Stop deletes what Play spawned and restores
// what it moved) but keeps the editor camera.
func TestStagePlayStop(t *testing.T) {
	f := newFixture(t, Config{Stage: &Stage{Grid: 16}})
	f.open(doc(visual("a", 0, 0, 0)))
	w := f.e.World()
	runs := 0
	var spawned []ecs.Entity
	f.e.AddSystem(game.StageSimulate, "move a", func(*game.Context) {
		runs++
		ecs.GetComp[gfx.Transform](w, f.entity("a")).Pos.X += 1
		spawned = append(spawned, w.NewEntity(gfx.Transform{}))
	})
	f.update()
	if runs != 0 {
		t.Fatalf("game systems ran %d times in edit mode", runs)
	}
	f.s.Step()
	f.update()
	if runs != 1 {
		t.Fatalf("Step in a stage ran the game %d times, want 1", runs)
	}
	f.s.Stop() // a no-op in edit mode
	f.apply(doc(visual("a", 0, 0, 0)))

	cam := gfx.Vec2{X: 7, Y: 3}
	f.e.Camera().Pos = cam
	before := countEntities(w)
	f.s.Play()
	if !f.s.Playing() {
		t.Fatal("Play did not start in a stage")
	}
	f.update()
	f.update()
	if runs != 3 || f.pos("a").X != 3 {
		t.Fatalf("stage Play: runs %d, a at %v", runs, f.pos("a"))
	}
	if f.e.Camera().Pos != cam {
		t.Errorf("stage Play moved the camera to %v", f.e.Camera().Pos)
	}
	f.s.Stop()
	if f.pos("a") != (gfx.Vec2{}) {
		t.Errorf("after Stop: a at %v", f.pos("a"))
	}
	for _, en := range spawned[1:] { // spawned[0] came from Step
		if w.IsAlive(en) {
			t.Fatal("an entity spawned during Play survived Stop")
		}
	}
	if n := countEntities(w); n != before {
		t.Errorf("%d entities after Stop, %d before Play", n, before)
	}
	if f.e.Camera().Pos != cam {
		t.Errorf("Stop moved the stage camera to %v", f.e.Camera().Pos)
	}
}

// TestStagePlayNavigates: the middle button pans and the wheel zooms the
// stage's view in Play, running or paused, and a left click selects
// nothing.
func TestStagePlayNavigates(t *testing.T) {
	f := newFixture(t, Config{Stage: &Stage{Grid: 16}})
	f.open(doc(visual("a", 0, 0, 0)))
	f.update()
	f.unzoom()
	cam := f.e.Camera()
	cam.Pos = gfx.Vec2{}
	f.s.Play()
	f.mouse(100, 100, input.MouseMiddle)
	f.update()
	f.mouse(110, 95, input.MouseMiddle)
	f.update()
	if cam.Pos != (gfx.Vec2{X: -10, Y: 5}) {
		t.Fatalf("camera at %v after panning in Play", cam.Pos)
	}
	f.mouse(40, 30)
	f.src.Frame.Mouse.WheelY = 2
	f.update()
	f.src.Frame.Mouse.WheelY = 0
	if cam.Zoom <= 1 {
		t.Fatalf("zoom %v after wheel up in Play", cam.Zoom)
	}

	f.s.Pause(true)
	f.update()
	at := cam.Pos
	f.mouse(100, 100, input.MouseMiddle)
	f.update()
	f.mouse(120, 100, input.MouseMiddle)
	f.update()
	if cam.Pos == at {
		t.Error("no pan while Play is paused")
	}

	f.mouse(0, 0)
	f.update()
	f.s.Pause(false)
	center := cam.WorldToScreen(gfx.Vec2{}, f.s.screenSize())
	f.mouse(center.X, center.Y, input.MouseLeft)
	f.update()
	f.mouse(center.X, center.Y)
	f.update()
	if len(f.s.Selected()) != 0 {
		t.Errorf("a click in stage Play selected %v", f.s.Selected())
	}
}

// TestSetScriptsLevel: with scripts off a level's behaviors do not run in
// Play; the switch reaches a runtime installed after it was set, and
// turning scripts on during Play resumes them.
func TestSetScriptsLevel(t *testing.T) {
	files := testFiles(t)
	files["walker.gs"] = &fstest.MapFile{Data: []byte(`package behavior
func Update(self, dt) { self.Transform.Pos.X += 1 }`)}
	f := newFixtureFS(t, Config{}, files)
	f.s.SetScripts(false)
	script.Install(f.e, script.Config{OnError: func(err error) { t.Error(err) }})
	f.e.AddRunner(game.StageSimulate, "behaviors", script.Behaviors())
	f.open(doc(`{"id":"w","components":{"Transform":{"Pos":{"X":0,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1}},"Script":{"File":"walker.gs"}}}`))
	f.settle()
	f.s.Play()
	for range 5 {
		f.update()
	}
	if x := f.pos("w").X; x != 0 {
		t.Fatalf("a behavior ran with scripts off: X %v", x)
	}
	if f.s.Scripts() || script.Of(f.e.World()).Enabled() {
		t.Fatal("the runtime is enabled with scripts off")
	}
	f.s.SetScripts(true)
	for range 3 {
		f.update()
	}
	if x := f.pos("w").X; x != 3 {
		t.Errorf("scripts on in Play: X %v, want 3", x)
	}
}
