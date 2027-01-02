package editor

import (
	"testing"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/camera"
)

// zoneRoom is a room of 64 by 32 at (-64, 32) with a zone from (-56, 40) to
// (-16, 60) and an object in it, at a zoom where the gizmos are small.
func zoneRoom(t *testing.T, zone string) *fixture {
	t.Helper()
	f := staticRoom(t, `{"mode":"smooth"}`,
		`{"id":"zone","layer":"back","components":{"Transform":{"Pos":{"X":8,"Y":8},"Scale":{"X":2,"Y":2}},"CameraZone":{"Size":{"X":40,"Y":20}`+zone+`}}}`,
		worldObject("hero", "actors", 40, 20, 0))
	f.e.Camera().Zoom = 8
	f.e.Camera().Pos = gfx.Vec2{X: -36, Y: 50}
	f.update()
	f.events = nil
	return f
}

// TestCameraZoneMove: a zone moves by its outline, its icon in the middle and
// its label, whether it was selected or not.
func TestCameraZoneMove(t *testing.T) {
	label := func(f *fixture) gfx.Vec2 {
		r, _ := f.s.zoneLabel("zone", gfx.Rect{Min: gfx.Vec2{X: -56, Y: 40}, Max: gfx.Vec2{X: -16, Y: 60}})
		return f.e.Camera().ScreenToWorld(r.Center(), f.s.screenSize())
	}
	for _, tc := range []struct {
		name string
		from func(f *fixture) gfx.Vec2
	}{
		{"outline", func(*fixture) gfx.Vec2 { return gfx.Vec2{X: -46, Y: 40} }},
		{"icon", func(*fixture) gfx.Vec2 { return gfx.Vec2{X: -36, Y: 50} }},
		{"label", label},
	} {
		for _, selected := range []bool{false, true} {
			t.Run(tc.name, func(t *testing.T) {
				f := zoneRoom(t, "")
				if selected {
					f.s.Select("zone")
				}
				from := tc.from(f)
				f.dragWorld(from, from.Add(gfx.Vec2{X: 3, Y: 2}))
				if got := f.pos("zone"); got != (gfx.Vec2{X: -53, Y: 42}) {
					t.Errorf("selected %v: the zone is at %v, want (-53, 42)", selected, got)
				}
				if z := f.transform("zone"); z.Scale != (gfx.Vec2{X: 2, Y: 2}) || z.Rot != 0 {
					t.Errorf("the drag changed the scale or the rotation: %+v", z)
				}
			})
		}
	}
}

// TestCameraZoneInside: the inside of a zone does not pick it, so the
// objects there stay easy to pick.
func TestCameraZoneInside(t *testing.T) {
	f := zoneRoom(t, "")
	f.clickWorld(gfx.Vec2{X: -24, Y: 52})
	f.wantSelected("on the object", "hero")
	f.clickWorld(gfx.Vec2{X: -50, Y: 55})
	f.wantSelected("on nothing")
	f.clickWorld(gfx.Vec2{X: -46, Y: 60})
	f.wantSelected("on the outline", "zone")
}

// TestCameraZoneGizmos: a zone has no rotate knob and no scale box, and its
// corner resizes it.
func TestCameraZoneGizmos(t *testing.T) {
	f := zoneRoom(t, "")
	f.s.Select("zone")
	o, ok := f.s.handleOrigin()
	if !ok {
		t.Fatal("no gizmo")
	}
	for at, want := range map[gfx.Vec2]gizmo{
		o:                                   gizmoMoveXY,
		o.Add(gfx.Vec2{X: 30}):              gizmoMoveX,
		o.Add(gfx.Vec2{Y: 30}):              gizmoMoveY,
		scaleBox(o, 1):                      0,
		rotateKnob(o, 0, 1):                 0,
		f.s.windowPoint(f.pos("zone")):      gizmoResize,
		o.Add(gfx.Vec2{X: 0, Y: -10 * 8}):   gizmoResize,
		o.Add(gfx.Vec2{X: 100, Y: -10 * 8}): 0,
	} {
		if g, _ := f.s.pickGizmo(at); g != want {
			t.Errorf("at %v: gizmo %d, want %d", at.Sub(o), g, want)
		}
	}
}

// TestCameraViewStages: the dead zone and the look-ahead of a zone's camera,
// with the room's settings where the zone has none.
func TestCameraViewStages(t *testing.T) {
	v := func(x, y float32) gfx.Vec2 { return gfx.Vec2{X: x, Y: y} }
	frame := gfx.Rect{Max: v(200, 100)}
	for _, tc := range []struct {
		name string
		set  camera.Settings
		dead gfx.Vec2 // the size; zero for none
		look gfx.Vec2
	}{
		{"default", camera.Settings{}, v(0, 0), v(0, 0)},
		{"dead zone mode", camera.Settings{Mode: camera.FollowDeadZone}, v(64, 48), v(0, 0)},
		{"added stages", camera.Settings{Mode: camera.FollowSpring, DeadZone: camera.DeadZone{On: true, HalfSize: v(10, 5)}, LookAhead: camera.LookAhead{On: true, Distance: 30}}, v(20, 10), v(30, 30)},
		{"look ahead on X", camera.Settings{Mode: camera.FollowLookAhead, Axes: camera.AxesX, DeadZone: camera.DeadZone{On: true}}, v(64, 100), v(48, 0)},
		{"on Y", camera.Settings{Mode: camera.FollowLookAhead, Axes: camera.AxesY, DeadZone: camera.DeadZone{On: true}}, v(200, 48), v(0, 48)},
		{"static uses none", camera.Settings{Mode: camera.FollowStatic, DeadZone: camera.DeadZone{On: true}, LookAhead: camera.LookAhead{On: true}}, v(0, 0), v(0, 0)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := cameraView{frame: frame, set: tc.set, zoom: 1}
			dead, hasDead := view.deadZone()
			look, hasLook := view.lookAhead()
			if dead.Size() != tc.dead || hasDead != (tc.dead != v(0, 0)) || look != tc.look || hasLook != (tc.look != v(0, 0)) {
				t.Errorf("dead zone %v (%v), look-ahead %v (%v)", dead.Size(), hasDead, look, hasLook)
			}
		})
	}
	f := zoneRoom(t, `,"Mode":"orbit"`)
	if _, ok := f.s.zoneView(camera.Zone{Mode: "orbit", Size: v(40, 20)}, frame); ok {
		t.Error("a zone with a mistake shows a view")
	}
}
