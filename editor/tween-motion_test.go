package editor

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/runtime/motion"
)

// motionObject is a visual with a TweenMotion that moves it 60 units right
// in half a second, once, without easing.
func motionObject(id string, x, y float32) string {
	return fmt.Sprintf(`{"id":%q,"components":{`+
		`"Transform":{"Pos":{"X":%g,"Y":%g},"Rot":0,"Scale":{"X":1,"Y":1}},`+
		`"TweenMotion":{"Value":{"X":60,"Y":0},"Relative":true,"Seconds":0.5,"Ease":0,"Loop":1}}}`, id, x, y)
}

// TestTweenMotionPlays: an authored tween does not run in edit mode, runs in
// Play from the placed position and starts again from there after Stop.
func TestTweenMotionPlays(t *testing.T) {
	f := newFixture(t, Config{})
	f.open(doc(motionObject("a", 10, 20)))
	for range 5 {
		f.update()
	}
	if p := f.pos("a"); p.X != 10 || p.Y != 20 {
		t.Fatalf("edit mode moved the object to %v", p)
	}
	for i := range 2 {
		f.s.Play()
		for range 90 {
			f.update()
		}
		if p := f.pos("a"); p.X < 69.9 || p.X > 70.1 || p.Y != 20 {
			t.Fatalf("play %d: object at %v, want (70, 20)", i+1, p)
		}
		f.s.Stop()
		f.update()
		if p := f.pos("a"); p.X != 10 || p.Y != 20 {
			t.Fatalf("after Stop %d: object at %v, want its placed position (10, 20)", i+1, p)
		}
	}
}

// TestTweenMotionPrefabInstances: a prefab whose root has a TweenMotion
// moves every instance from where it is placed, its part follows the root,
// and an instance override of Value changes only that instance.
func TestTweenMotionPrefabInstances(t *testing.T) {
	files := testFiles(t)
	files["mover.prefab.json"] = &fstest.MapFile{Data: []byte(`{"objects":[` +
		motionObject("m", 0, 0) + `,` +
		`{"id":"lamp","components":{"Transform":{"Pos":{"X":0,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1}},` +
		`"Parent":{"Entity":"m","Local":{"Pos":{"X":5,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1},"PlaceMode":0,"LayerOffset":0,"LayerMode":1,"YSortSide":0}}}}]}`)}
	f := newFixtureFS(t, Config{}, files)
	f.open(doc(
		`{"id":"p1","runtime/prefab":"mover.prefab.json","components":{"Transform":{"Pos":{"X":0,"Y":0}}}}`,
		`{"id":"p2","runtime/prefab":"mover.prefab.json","components":{"Transform":{"Pos":{"X":0,"Y":100}},"TweenMotion":{"Value":{"X":0,"Y":-40}}}}`))
	if err := f.waitApplied(); err != nil {
		t.Fatal(err)
	}
	f.s.Play()
	for range 90 {
		f.update()
	}
	want := map[string]gfx.Vec2{
		"p1": {X: 60, Y: 0}, "p1/lamp": {X: 65, Y: 0},
		"p2": {X: 0, Y: 60}, "p2/lamp": {X: 5, Y: 60},
	}
	for id, w := range want {
		if p := f.pos(id); p.X < w.X-0.1 || p.X > w.X+0.1 || p.Y < w.Y-0.1 || p.Y > w.Y+0.1 {
			t.Errorf("%s at %v, want %v", id, p, w)
		}
	}
}

// motionDoc is the JSON of an object with a TweenMotion that is not
// relative: its end point is the world position of Value.
func motionAbsolute(id string, x, y, vx, vy float32) string {
	return fmt.Sprintf(`{"id":%q,"components":{`+
		`"Transform":{"Pos":{"X":%g,"Y":%g},"Rot":0,"Scale":{"X":1,"Y":1}},`+
		`"TweenMotion":{"Value":{"X":%g,"Y":%g},"Relative":false,"Seconds":1}}}`, id, x, y, vx, vy)
}

func (f *fixture) motion(id string) *motion.Tween {
	return ecs.GetComp[motion.Tween](f.e.World(), f.entity(id))
}

func TestMotionHandleDragsEndPoint(t *testing.T) {
	f, px := gizmoFixture(t, motionObject("a", 0, 0))
	f.s.Select("a")
	if k, ok := f.s.motionKnob(); !ok || k.Sub(f.e.LogicalToWindow(px(60, 0))).Len() > 0.01 {
		t.Fatalf("knob at %v (ok %v), want the end point (60, 0)", k, ok)
	}
	f.gesture(px(60, 0), px(80, 20), px(100, 40))
	if got, _, _ := f.motion("a").Move(); got != (gfx.Vec2{X: 100, Y: 40}) {
		t.Errorf("Value = %v, want (100, 40)", got)
	}
	if p := f.transform("a").Pos; p != (gfx.Vec2{}) {
		t.Errorf("the drag moved the object to %v", p)
	}
	if f.edits() != 1 {
		t.Fatalf("%d edits, want 1", f.edits())
	}
	ed := f.lastEdit()
	if ed.ID != "a" || ed.Component != "TweenMotion" || !strings.Contains(string(ed.JSON), `"Value":{"X":100,"Y":40}`) {
		t.Errorf("edit %s %s", ed.Component, ed.JSON)
	}
}

func TestMotionHandleSnapAndAbsolute(t *testing.T) {
	f, px := gizmoFixture(t, motionAbsolute("a", 10, 10, 50, 50))
	f.s.SetSnap(SnapGrid)
	f.s.SetGrid(SquareGrid(16))
	f.s.Select("a")
	f.gesture(px(50, 50), px(97, 18))
	if got, _, _ := f.motion("a").Move(); got != (gfx.Vec2{X: 96, Y: 16}) {
		t.Errorf("grid Value = %v, want (96, 16)", got)
	}
	f.keys(input.KeyAltLeft)
	f.gesture(px(96, 16), px(97.4, 18.6))
	if got, _, _ := f.motion("a").Move(); got != (gfx.Vec2{X: 97.4, Y: 18.6}) {
		t.Errorf("Value with Alt = %v, want (97.4, 18.6)", got)
	}
	f.keys(input.KeyControlLeft) // grid mode: Ctrl is pixels
	f.gesture(px(97.4, 18.6), px(97.4, 18.6), px(103.4, 20.6))
	if got, _, _ := f.motion("a").Move(); got != (gfx.Vec2{X: 103, Y: 21}) {
		t.Errorf("Value with Ctrl = %v, want (103, 21)", got)
	}
	f.keys()
	f.s.SetSnap(SnapPixel)
	f.gesture(px(103, 21), px(110.4, 30.6))
	if got, _, _ := f.motion("a").Move(); got != (gfx.Vec2{X: 110, Y: 31}) {
		t.Errorf("pixel Value = %v, want (110, 31)", got)
	}
}

// A relative child's end point lies in its parent's space.
func TestMotionHandleOfChild(t *testing.T) {
	child := `{"id":"c","components":{"Transform":{"Pos":{"X":0,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1}},` +
		`"Parent":{"Entity":"p","Local":{"Pos":{"X":10,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1},"PlaceMode":0,"LayerOffset":0,"LayerMode":1,"YSortSide":0}},` +
		`"TweenMotion":{"Value":{"X":0,"Y":20},"Relative":true,"Seconds":1}}}`
	f, px := gizmoFixture(t, visual("p", 100, 0, 0), child)
	f.settle()
	f.s.Select("c")
	// The child stands at (110, 0); its end point is 20 below it.
	if k, ok := f.s.motionKnob(); !ok || k.Sub(f.e.LogicalToWindow(px(110, 20))).Len() > 0.01 {
		t.Fatalf("knob at %v (ok %v), want (110, 20)", k, ok)
	}
	f.gesture(px(110, 20), px(130, 50))
	if got, _, _ := f.motion("c").Move(); got != (gfx.Vec2{X: 20, Y: 50}) {
		t.Errorf("Value = %v, want (20, 50): the end (130, 50) minus the child's Local.Pos (10, 0), as an offset", got)
	}
}

func TestMotionHandleHidden(t *testing.T) {
	tint := `{"id":"t","components":{"Transform":{"Pos":{"X":0,"Y":0},"Rot":0,"Scale":{"X":1,"Y":1}},` +
		`"Sprite":{"ID":"box.png","Layer":0},"TweenMotion":{"Field":"Sprite.Tint","Value":"#ff0000ff"}}}`
	f, _ := gizmoFixture(t, motionObject("a", 0, 0), visual("plain", 200, 0, 0), tint)
	f.s.Select("plain")
	if _, ok := f.s.motionKnob(); ok {
		t.Error("a knob for an object without a motion")
	}
	f.s.Select("t")
	if _, ok := f.s.motionKnob(); ok {
		t.Error("a knob for a tint motion")
	}
	f.s.Select("a", "plain")
	if _, ok := f.s.motionKnob(); ok {
		t.Error("a knob for two selected objects")
	}
}

// On a prefab instance the drag is reported as an override.
func TestMotionHandleOverride(t *testing.T) {
	files := testFiles(t)
	files["mover.prefab.json"] = &fstest.MapFile{Data: []byte(doc(motionObject("m", 0, 0)))}
	f := newFixtureFS(t, Config{}, files)
	f.open(doc(`{"id":"p1","runtime/prefab":"mover.prefab.json","components":{"Transform":{"Pos":{"X":0,"Y":50}}}}`))
	if err := f.waitApplied(); err != nil {
		t.Fatal(err)
	}
	f.settle()
	f.unzoom()
	f.update()
	f.s.Select("p1")
	px := func(x, y float32) gfx.Vec2 {
		return f.e.Camera().WorldToScreen(gfx.Vec2{X: x, Y: y}, image.Pt(screenW, screenH))
	}
	f.gesture(px(60, 50), px(40, 90))
	ed := f.lastEdit()
	if !ed.Override || ed.Component != "TweenMotion" || !strings.Contains(string(ed.JSON), `"Value":{"X":40,"Y":40}`) {
		t.Errorf("edit %+v %s, want an override with Value (40, 40)", ed.Override, ed.JSON)
	}
}

// TestMotionKnobScales: the motion's knob is picked within its scaled reach.
func TestMotionKnobScales(t *testing.T) {
	f, _ := gizmoFixture(t, motionObject("a", 0, 0))
	f.s.Select("a")
	k, ok := f.s.motionKnob()
	if !ok {
		t.Fatal("no motion knob")
	}
	at := k.Add(gfx.Vec2{Y: 2 * knobRadius})
	if g, ok := f.s.pickGizmo(at); ok && g == gizmoMotion {
		t.Error("picked the knob beyond its reach at 1x")
	}
	f.s.SetGizmoScale(3)
	if g, ok := f.s.pickGizmo(at); !ok || g != gizmoMotion {
		t.Errorf("pick at 3x = %v, %v; want the motion knob", g, ok)
	}
}
