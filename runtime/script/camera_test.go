package script

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/game/gametest"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/camera"
	"github.com/weakpixel/engine/runtime/room"
	"github.com/weakpixel/engine/xmath"
)

// TestCameraView: what the camera shows follows the zoom and the screen.
func TestCameraView(t *testing.T) {
	te := newTestEngine(t, nil)
	m := te.load(t, `
func view() { r := camera.View(); return camera.ViewSize(), r.Min, r.Max }
func size() { s := camera.ViewSize(); return s.X }
`)
	cam := te.e.Camera()
	w, h := te.e.Layout(0, 0)
	cam.Pos.X, cam.Pos.Y = 10, 20
	for _, zoom := range []float32{0, 1, 2, 0.5} {
		cam.Zoom = zoom
		if zoom == 0 {
			zoom = 1
		}
		size := xmath.V(float32(w)/zoom, float32(h)/zoom)
		want := format([]goscript.Value{Vec2Value(size), Vec2Value(cam.Pos.Sub(size.Mul(0.5))), Vec2Value(cam.Pos.Add(size.Mul(0.5)))})
		res, err := te.call(t, m, "view")
		if err != nil || format(res) != want {
			t.Errorf("zoom %v: %s, %v, want %v", zoom, format(res), err, want)
		}
	}
	size, ctx, res := m.Func("size"), te.ctx(), make([]goscript.Value, 1)
	if n := testing.AllocsPerRun(50, func() {
		te.rt.begin(ctx)
		_, err := size.Call(nil, res)
		te.rt.end()
		if err != nil {
			t.Fatal(err)
		}
	}); n != 0 {
		t.Errorf("camera.ViewSize allocates %v times", n)
	}
}

// TestCameraSetFollow: the settings of a script stay across rooms, and end
// with ResetFollow and with the world.
func TestCameraSetFollow(t *testing.T) {
	files := roomTestFiles()
	files["w.world.json"] = strings.Replace(twoRoomWorld, `"rooms"`, `"camera":{"mode":"smooth"},"rooms"`, 1)
	files["v.world.json"] = twoRoomWorld
	te := newTestEngine(t, files)
	rooms := room.Install(te.e, room.Config{OnError: func(err error) { te.errors = append(te.errors, err) }})
	visit := func(world, id string) {
		t.Helper()
		rooms.GoTo(id, "", room.InWorld(world), room.With("cut"))
		gametest.StepUntil(t, te.e, 60, "the room", func() bool { return !rooms.Busy() })
	}
	m := te.load(t, `
func dash() { camera.SetFollow(dict{"lookAhead": dict{"on": true, "distance": 96, "time": 0.1}}) }
func spring() { camera.SetFollow(dict{"mode": "spring"}) }
func end() { camera.ResetFollow() }
func unknown() { camera.SetFollow(dict{"lookAhead": dict{"far": 3}}) }
func badMode() { camera.SetFollow(dict{"mode": "orbit"}) }
func badType() { camera.SetFollow(dict{"blend": "slow"}) }
func anchor() { camera.SetFollow(dict{"anchor": dict{"x": 1, "y": 2}}) }
`)
	call := func(fn string) {
		t.Helper()
		if _, err := te.call(t, m, fn); err != nil {
			t.Fatal(err)
		}
	}
	want := func(when string, mode camera.FollowMode, look float32) {
		t.Helper()
		rig := te.e.CameraRig()
		if rig.Mode != mode || rig.LookAhead.Distance != look || rig.LookAhead.On != (look > 0) {
			t.Errorf("%s: mode %q, look-ahead %+v, want %q and %v", when, rig.Mode, rig.LookAhead, mode, look)
		}
	}
	visit("w.world.json", "a")
	call("dash")
	want("dash", camera.FollowSmooth, 96)
	call("spring")
	want("both", camera.FollowSpring, 96)
	visit("w.world.json", "b")
	want("the next room", camera.FollowSpring, 96)
	call("end")
	want("reset", camera.FollowSmooth, 0)
	call("dash")
	visit("v.world.json", "a")
	want("the next world", "", 0)

	for fn, text := range map[string]string{
		"unknown": `camera.SetFollow: unknown field "far"`,
		"badMode": `camera.SetFollow: camera.mode: unknown follow mode "orbit"`,
		"badType": "blend",
		"anchor":  "camera.anchor: only a room's camera block can set it",
	} {
		if _, err := te.call(t, m, fn); err == nil || !strings.Contains(err.Error(), text) {
			t.Errorf("%s: %v, want %q", fn, err, text)
		}
	}
	if len(te.errors) > 0 {
		t.Error(te.errors)
	}
}

// twoRoomWorld has two rooms beside each other.
const twoRoomWorld = `{"format":"weakpixel.world","version":0,"defaultRoom":"a","tileSize":{"x":8,"y":8},
	"tilesets":[],"layers":[{"id":"main","kind":"objects"}],
	"rooms":[{"id":"a","position":{"x":0,"y":0},"size":{"x":16,"y":8},"objects":[]},
	{"id":"b","position":{"x":16,"y":0},"size":{"x":16,"y":8},"objects":[]}]}`
