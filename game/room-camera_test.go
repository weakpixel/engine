package game

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/runtime/camera"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/tilemap"
	"github.com/weakpixel/engine/formats/worldfile"
)

var (
	startRect = gfx.Rect{Min: gfx.Vec2{X: -64, Y: 32}, Max: gfx.Vec2{X: 0, Y: 64}}
	loftRect  = gfx.Rect{Max: gfx.Vec2{X: 32, Y: 32}}
)

// cameraWorld is roomWorld with a world camera block and one on the room
// loft (either may be "").
func cameraWorld(world, loft string) string {
	text := roomWorld(roomObjects)
	if world != "" {
		text = strings.Replace(text, `"tileSize":{"x":8,"y":8},`, `"tileSize":{"x":8,"y":8},"runtime/camera":`+world+`,`, 1)
	}
	if loft != "" {
		text = strings.Replace(text, `{"id":"loft",`, `{"id":"loft","runtime/camera":`+loft+`,`, 1)
	}
	return text
}

func newCameraRoomEngine(t *testing.T, world string, cfg Config) *Engine {
	t.Helper()
	cfg.NoAudio, cfg.InlineAssets, cfg.FS = true, true, roomFiles(t, world)
	e := New(cfg)
	t.Cleanup(e.Close)
	return e
}

func loadRoom(t *testing.T, e *Engine, room string) *Room {
	t.Helper()
	return mustLoadRoom(t, e, "w.world.json", room)
}

func TestRoomCameraApplies(t *testing.T) {
	world := cameraWorld(`{"mode":"smooth","zoom":{"mode":"fit","integer":true},"blend":0.5}`, `{"mode":"static","axes":"x"}`)
	e := newCameraRoomEngine(t, world, Config{CameraRig: camera.Rig{Mode: camera.FollowSpring, Axes: camera.AxesY}})
	rig := e.CameraRig()

	start := loadRoom(t, e, "start")
	want := camera.Settings{
		Mode: camera.FollowSmooth, Axes: camera.AxesY,
		Zoom:  camera.Zoom{Mode: camera.ZoomFit, Integer: true},
		Blend: 500 * time.Millisecond,
	}
	if got := rig.Settings(); got != want {
		t.Errorf("start: settings = %+v, want %+v", got, want)
	}
	if rig.Bounds != startRect {
		t.Errorf("start: bounds = %v, want %v", rig.Bounds, startRect)
	}
	if got := start.Camera(); got != want {
		t.Errorf("start.RoomCamera = %+v, want %+v", got, want)
	}

	loadRoom(t, e, "loft")
	want.Mode, want.Axes = camera.FollowStatic, camera.AxesX
	if got := rig.Settings(); got != want {
		t.Errorf("loft: settings = %+v, want %+v", got, want)
	}
	if rig.Bounds != loftRect {
		t.Errorf("loft: bounds = %v, want %v", rig.Bounds, loftRect)
	}
}

func TestRoomCameraWithoutBlocksOnlySetsBounds(t *testing.T) {
	cfg := Config{CameraRig: camera.Rig{Mode: camera.FollowSpring, Zoom: camera.Zoom{Mode: camera.ZoomFixed, Value: 2}}}
	e := newCameraRoomEngine(t, cameraWorld("", ""), cfg)
	before := e.CameraRig().Settings()
	loadRoom(t, e, "start")
	if got := e.CameraRig().Settings(); got != before {
		t.Errorf("settings = %+v, want the game's %+v", got, before)
	}
	if e.CameraRig().Bounds != startRect {
		t.Errorf("bounds = %v, want %v", e.CameraRig().Bounds, startRect)
	}
}

func TestRoomCameraRestoresOnUnload(t *testing.T) {
	cfg := Config{CameraRig: camera.Rig{Mode: camera.FollowSpring}}
	e := newCameraRoomEngine(t, cameraWorld(`{"mode":"static","zoom":{"mode":"fixed","value":3}}`, ""), cfg)
	rig := e.CameraRig()
	before := rig.Settings()
	l := loadRoom(t, e, "start")
	if rig.Settings() == before {
		t.Fatal("the room applied nothing")
	}
	e.UnloadRoom(l)
	if got := rig.Settings(); got != before {
		t.Errorf("after unload settings = %+v, want %+v", got, before)
	}
	if e.CameraBase() != before {
		t.Errorf("CameraBase = %+v, want %+v", e.CameraBase(), before)
	}
	// The next room captures the base again.
	loadRoom(t, e, "loft")
	if rig.Settings().Mode != camera.FollowStatic {
		t.Errorf("mode = %q, want static", rig.Settings().Mode)
	}
}

// TestRoomCameraSwap: the director loads the next room before it unloads
// the old one; the new room's settings stay.
func TestRoomCameraSwap(t *testing.T) {
	e := newCameraRoomEngine(t, cameraWorld(`{"mode":"smooth"}`, `{"mode":"static"}`), Config{})
	rig := e.CameraRig()
	start := loadRoom(t, e, "start")
	loft := loadRoom(t, e, "loft")
	e.UnloadRoom(start)
	if rig.Mode != camera.FollowStatic || rig.Bounds != loftRect {
		t.Errorf("after the swap: mode %q, bounds %v", rig.Mode, rig.Bounds)
	}
	e.UnloadRoom(loft)
	if rig.Mode != "" {
		t.Errorf("mode = %q, want the game's after the last room", rig.Mode)
	}
}

// TestRoomCameraOwnerUnloadsFirst: the newest room unloads while an older
// one stays; the older one's settings come back.
func TestRoomCameraOwnerUnloadsFirst(t *testing.T) {
	e := newCameraRoomEngine(t, cameraWorld(`{"mode":"smooth"}`, `{"mode":"static"}`), Config{})
	rig := e.CameraRig()
	loadRoom(t, e, "start")
	loft := loadRoom(t, e, "loft")
	e.UnloadRoom(loft)
	if rig.Mode != camera.FollowSmooth {
		t.Errorf("mode = %q, want smooth of the room that stays", rig.Mode)
	}
}

func TestRoomCameraNoRoomCamera(t *testing.T) {
	cfg := Config{NoRoomCamera: true, CameraRig: camera.Rig{Mode: camera.FollowSpring}}
	e := newCameraRoomEngine(t, cameraWorld(`{"mode":"static"}`, ""), cfg)
	l := loadRoom(t, e, "start")
	if e.CameraRig().Mode != camera.FollowSpring || e.CameraRig().Bounds != (gfx.Rect{}) {
		t.Errorf("rig = %+v, want it untouched", e.CameraRig().Settings())
	}
	// The game applies it itself.
	if got := l.Camera(); got.Mode != camera.FollowStatic {
		t.Errorf("RoomCamera mode = %q, want static", got.Mode)
	}
	e.UnloadRoom(l)
	if e.CameraRig().Mode != camera.FollowSpring {
		t.Error("unload changed the rig")
	}
}

func TestRoomCameraSetCameraBase(t *testing.T) {
	e := newCameraRoomEngine(t, cameraWorld(`{"mode":"smooth"}`, ""), Config{})
	rig := e.CameraRig()
	// Without a room it sets the rig.
	e.SetCameraBase(camera.Settings{Axes: camera.AxesX})
	if rig.Axes != camera.AxesX {
		t.Fatalf("axes = %q, want x", rig.Axes)
	}
	l := loadRoom(t, e, "start")
	if rig.Mode != camera.FollowSmooth || rig.Axes != camera.AxesX {
		t.Fatalf("room on base: %+v", rig.Settings())
	}
	// Under a room the room's fields stay on top.
	e.SetCameraBase(camera.Settings{Mode: camera.FollowSpring, Axes: camera.AxesY, Blend: time.Second})
	want := camera.Settings{Mode: camera.FollowSmooth, Axes: camera.AxesY, Blend: time.Second}
	if got := rig.Settings(); got != want {
		t.Errorf("settings = %+v, want %+v", got, want)
	}
	if got := e.CameraBase().Mode; got != camera.FollowSpring {
		t.Errorf("CameraBase mode = %q, want spring", got)
	}
	mustPanic(t, `camera: unknown follow mode "x"`, func() { e.SetCameraBase(camera.Settings{Mode: "x"}) })
	e.UnloadRoom(l)
	if rig.Mode != camera.FollowSpring || rig.Axes != camera.AxesY {
		t.Errorf("after unload: %+v, want the new base", rig.Settings())
	}
}

// TestRoomCameraReload: a new world text applies again
// without touching bounds the game set after the spawn.
func TestRoomCameraReload(t *testing.T) {
	text := cameraWorld(`{"mode":"smooth"}`, "")
	e := newCameraRoomEngine(t, text, Config{})
	rig := e.CameraRig()
	l := mustLoadRoomData(t, e, "start", text, tilemap.SpawnOptions{NoObjects: true})
	_ = l
	for range 3 {
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
	}
	// A changed block and a resized room are applied; the engine's bounds follow.
	next := strings.Replace(text, `"runtime/camera":{"mode":"smooth"}`, `"runtime/camera":{"mode":"static","zoom":{"mode":"fit"}}`, 1)
	next = strings.Replace(next, `"size":{"x":64,"y":32}`, `"size":{"x":80,"y":32}`, 1)
	e.SetWorldData("w.world.json", []byte(next))
	tickUntil(t, e, func() bool { return rig.Mode == camera.FollowStatic }, func() {})
	if rig.Zoom.Mode != camera.ZoomFit {
		t.Errorf("zoom = %+v, want fit", rig.Zoom)
	}
	if want := (gfx.Rect{Min: startRect.Min, Max: gfx.Vec2{X: 16, Y: 64}}); rig.Bounds != want {
		t.Errorf("bounds = %v, want %v", rig.Bounds, want)
	}
	// The game takes over the bounds: the next reload leaves them.
	mine := gfx.Rect{Max: gfx.Vec2{X: 5, Y: 5}}
	rig.Bounds = mine
	e.SetWorldData("w.world.json", []byte(strings.Replace(next, `"mode":"static"`, `"mode":"spring"`, 1)))
	tickUntil(t, e, func() bool { return rig.Mode == camera.FollowSpring }, func() {})
	if rig.Bounds != mine {
		t.Errorf("bounds = %v, want the game's %v", rig.Bounds, mine)
	}
}

func TestApplyRoomCamera(t *testing.T) {
	e := newCameraRoomEngine(t, cameraWorld(`{"mode":"smooth"}`, `{"mode":"static"}`), Config{})
	rig := e.CameraRig()
	start := loadRoom(t, e, "start")
	loft := loadRoom(t, e, "loft")
	if rig.Mode != camera.FollowStatic {
		t.Fatalf("mode = %q, want the last room's", rig.Mode)
	}
	e.ApplyRoomCamera(start)
	if rig.Mode != camera.FollowSmooth || rig.Bounds != startRect {
		t.Errorf("after ApplyRoomCamera: mode %q, bounds %v", rig.Mode, rig.Bounds)
	}
	// Unloading a room that is not the owner changes nothing.
	e.UnloadRoom(loft)
	if rig.Mode != camera.FollowSmooth {
		t.Errorf("mode = %q after unloading another room", rig.Mode)
	}
	e.UnloadRoom(start)
	mustPanic(t, "game: ApplyRoomCamera: not a spawned room", func() { e.ApplyRoomCamera(start) })
	mustPanic(t, "game: ApplyRoomCamera: not a spawned room", func() { e.ApplyRoomCamera(nil) })
}

func TestApplyRoomCameraWithNoRoomCamera(t *testing.T) {
	e := newCameraRoomEngine(t, cameraWorld(`{"mode":"smooth"}`, ""), Config{NoRoomCamera: true})
	l := loadRoom(t, e, "start")
	e.ApplyRoomCamera(l)
	if e.CameraRig().Mode != camera.FollowSmooth {
		t.Errorf("mode = %q, want smooth: the call is explicit", e.CameraRig().Mode)
	}
	e.UnloadRoom(l)
	if e.CameraRig().Mode != "" {
		t.Errorf("mode = %q, want the game's after unload", e.CameraRig().Mode)
	}
}

func TestRoomCameraLeavesOtherLevels(t *testing.T) {
	fsys := fstest.MapFS{"lvl.json": {Data: []byte(`{"objects":[]}`)}}
	e := New(Config{NoAudio: true, FS: fsys, CameraRig: camera.Rig{Mode: camera.FollowSpring}})
	defer e.Close()
	l, err := loadDoc(e, "lvl.json")
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Camera(); got != (camera.Settings{}) {
		t.Errorf("RoomCamera of a GOD level = %+v, want zero", got)
	}
	e.UnloadRoom(l)
	if e.CameraRig().Mode != camera.FollowSpring || e.CameraRig().Bounds != (gfx.Rect{}) {
		t.Error("a GOD level touched the rig")
	}
}

// TestRoomCameraNamesMatch keeps the world file's name lists, which cannot
// import camera, in step with its constants.
func TestRoomCameraNamesMatch(t *testing.T) {
	modes := []camera.FollowMode{camera.FollowDefault, camera.FollowSmooth, camera.FollowDeadZone, camera.FollowSpring, camera.FollowLookAhead, camera.FollowStatic}
	axes := []camera.FollowAxes{camera.AxesBoth, camera.AxesX, camera.AxesY}
	zooms := []camera.ZoomMode{camera.ZoomManual, camera.ZoomFixed, camera.ZoomFit, camera.ZoomFill, camera.ZoomFitWidth, camera.ZoomFitHeight}
	check := func(what string, file []string, consts []string) {
		t.Helper()
		got, want := slices.Sorted(slices.Values(file)), slices.Sorted(slices.Values(consts))
		if !slices.Equal(got, want) {
			t.Errorf("worldfile %s = %v, camera constants = %v", what, got, want)
		}
	}
	str := func(v any) []string {
		var out []string
		switch v := v.(type) {
		case []camera.FollowMode:
			for _, m := range v {
				out = append(out, string(m))
			}
		case []camera.FollowAxes:
			for _, m := range v {
				out = append(out, string(m))
			}
		case []camera.ZoomMode:
			for _, m := range v {
				out = append(out, string(m))
			}
		}
		return out
	}
	check("CameraModes", worldfile.CameraModes, str(modes))
	check("CameraAxes", worldfile.CameraAxes, str(axes))
	check("CameraZoomModes", worldfile.CameraZoomModes, str(zooms))
}

// TestApplyRoomCameraAfterReload: ApplyRoomCamera, SetCameraBase and
// RoomCamera use the room's camera block from the world's current text, not
// the text the room spawned from (the level editor applies the open room's
// camera when Play starts, after camera edits in the same room).
func TestApplyRoomCameraAfterReload(t *testing.T) {
	text := cameraWorld(`{"mode":"smooth"}`, "")
	e := newCameraRoomEngine(t, text, Config{})
	rig := e.CameraRig()
	l := mustLoadRoomData(t, e, "start", text, tilemap.SpawnOptions{NoObjects: true})
	for range 3 {
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
	}
	next := strings.Replace(text, `"runtime/camera":{"mode":"smooth"}`, `"runtime/camera":{"mode":"static","zoom":{"mode":"fit"}}`, 1)
	e.SetWorldData("w.world.json", []byte(next))
	tickUntil(t, e, func() bool { return rig.Mode == camera.FollowStatic }, func() {})

	e.ApplyRoomCamera(l)
	if rig.Mode != camera.FollowStatic || rig.Zoom.Mode != camera.ZoomFit {
		t.Errorf("after ApplyRoomCamera: mode %q, zoom %+v, want the reloaded block", rig.Mode, rig.Zoom)
	}
	if got := l.Camera(); got.Mode != camera.FollowStatic {
		t.Errorf("RoomCamera mode = %q, want static", got.Mode)
	}
	e.SetCameraBase(camera.Settings{Mode: camera.FollowSpring})
	if rig.Mode != camera.FollowStatic {
		t.Errorf("after SetCameraBase: mode %q, want the reloaded room's static", rig.Mode)
	}
}

func TestCameraSettingsStages(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	b := func(v bool) *bool { return &v }
	base := camera.Settings{
		Spring:           camera.Spring{Frequency: 9},
		TeleportDistance: 7,
	}
	world := worldfile.Camera{
		Smooth:    &worldfile.CameraSmooth{Time: f(0.2)},
		DeadZone:  &worldfile.CameraDeadZone{On: b(true), Size: &worldfile.CameraSize{X: 64, Y: 48}},
		Spring:    &worldfile.CameraSpring{Frequency: f(3), Damping: f(1)},
		LookAhead: &worldfile.CameraLookAhead{On: b(true), Distance: f(40), Time: f(0.5), MinSpeed: f(5)},
		Teleport:  f(200),
	}
	room := worldfile.Camera{
		Spring:    &worldfile.CameraSpring{Damping: f(0.5)},
		DeadZone:  &worldfile.CameraDeadZone{On: b(false)},
		LookAhead: &worldfile.CameraLookAhead{MinSpeed: f(0)},
		Teleport:  f(0),
	}
	tests := []struct {
		name string
		c    worldfile.Camera
		want camera.Settings
	}{
		{"nothing set keeps the base", worldfile.Camera{}, base},
		{"world block", world, camera.Settings{
			Smooth:           camera.Smooth{Time: 200 * time.Millisecond},
			DeadZone:         camera.DeadZone{On: true, HalfSize: gfx.Vec2{X: 32, Y: 24}},
			Spring:           camera.Spring{Frequency: 3, Damping: 1},
			LookAhead:        camera.LookAhead{On: true, Distance: 40, Time: 500 * time.Millisecond, MinSpeed: 5},
			TeleportDistance: 200,
		}},
		{"room over world, zeros are values", world.Merge(&room), camera.Settings{
			Smooth:           camera.Smooth{Time: 200 * time.Millisecond},
			DeadZone:         camera.DeadZone{On: false, HalfSize: gfx.Vec2{X: 32, Y: 24}},
			Spring:           camera.Spring{Frequency: 3, Damping: 0.5},
			LookAhead:        camera.LookAhead{On: true, Distance: 40, Time: 500 * time.Millisecond, MinSpeed: 0},
			TeleportDistance: 0,
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := base
			if tc.name != "nothing set keeps the base" {
				in = camera.Settings{}
			}
			if got := CameraSettings(in, tc.c); got != tc.want {
				t.Errorf("CameraSettings = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestRoomCameraStagesApply: the stage options of the world's block and of
// the room's merge field by field on the rig when the room spawns.
func TestRoomCameraStagesApply(t *testing.T) {
	world := cameraWorld(
		`{"mode":"spring","spring":{"frequency":3,"damping":1},"deadZone":{"on":true,"size":{"x":64,"y":48}},"teleport":200}`,
		`{"spring":{"damping":0.5},"deadZone":{"on":false},"lookAhead":{"on":true,"distance":40}}`)
	e := newCameraRoomEngine(t, world, Config{})
	rig := e.CameraRig()

	loadRoom(t, e, "start")
	if rig.Spring != (camera.Spring{Frequency: 3, Damping: 1}) || !rig.DeadZone.On ||
		rig.DeadZone.HalfSize != (gfx.Vec2{X: 32, Y: 24}) || rig.TeleportDistance != 200 {
		t.Errorf("start: rig %+v", rig.Settings())
	}
	loadRoom(t, e, "loft")
	if rig.Spring != (camera.Spring{Frequency: 3, Damping: 0.5}) || rig.DeadZone.On ||
		rig.DeadZone.HalfSize != (gfx.Vec2{X: 32, Y: 24}) || !rig.LookAhead.On || rig.LookAhead.Distance != 40 {
		t.Errorf("loft: rig %+v", rig.Settings())
	}
}

// TestKeepCamera: a room loaded beside the current one leaves the camera
// alone until EnterRoomCamera, which eases instead of snapping.
func TestKeepCamera(t *testing.T) {
	e := newCameraRoomEngine(t, cameraWorld(`{"mode":"smooth","blend":0.5}`, `{"mode":"spring"}`), Config{})
	rig := e.CameraRig()
	start := loadRoom(t, e, "start")
	ecs.NewEntity2(e.World(), camera.Target{}, gfx.Transform{Pos: gfx.Vec2{X: -30, Y: 48}})
	update(t, e, 1)
	before, zoom := e.Camera().Pos, e.Camera().Zoom

	loft, err := e.LoadRoom("w.world.json", "loft", tilemap.SpawnOptions{KeepCamera: true})
	if err != nil {
		t.Fatal(err)
	}
	update(t, e, 5)
	if !loft.Spawned() {
		t.Fatalf("loft did not spawn: %v", loft.Err())
	}
	if rig.Mode != camera.FollowSmooth || rig.Bounds != startRect || e.Camera().Pos != before || e.Camera().Zoom != zoom {
		t.Errorf("after a quiet load: mode %q, bounds %v, camera %v (was %v)", rig.Mode, rig.Bounds, e.Camera().Pos, before)
	}
	if e.ActiveRoom() != start {
		t.Errorf("active room %v, want start", e.ActiveRoom().ID())
	}

	rig.Reach = gfx.Rect{Max: gfx.Vec2{X: 500, Y: 500}}
	e.EnterRoomCamera(loft)
	if rig.Mode != camera.FollowSpring || rig.Bounds != loftRect || rig.Reach != (gfx.Rect{}) || e.ActiveRoom() != loft {
		t.Errorf("after EnterRoomCamera: mode %q, bounds %v, reach %v", rig.Mode, rig.Bounds, rig.Reach)
	}
	update(t, e, 1)
	if got := e.Camera().Pos; got == loftRect.Center() {
		t.Errorf("camera jumped to %v, want it to ease", got)
	}
	e.UnloadRoom(loft)
	mustPanic(t, "game: EnterRoomCamera: not a spawned room", func() { e.EnterRoomCamera(loft) })
}
