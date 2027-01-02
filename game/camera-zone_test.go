package game

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/runtime/camera"
)

// hallRect is the room of zoneStage; its screen is 100 by 50.
var hallRect = gfx.Rect{Max: gfx.Vec2{X: 1000, Y: 400}}

// zoneStage is a loaded room "hall" with zones and a followed hero.
type zoneStage struct {
	*Engine
	hall   *Room
	hero   ecs.Entity
	errors []error
}

// newZoneStage loads the hall with the camera block and the zones, each the
// JSON of a Transform and a CameraZone, and puts the hero at at.
func newZoneStage(t *testing.T, cfg Config, block string, at gfx.Vec2, zones ...string) *zoneStage {
	t.Helper()
	s := &zoneStage{}
	world := `{"format":"weakpixel.world","version":0,"defaultRoom":"hall","tileSize":{"x":8,"y":8},"tilesets":[],
		"layers":[{"id":"main","kind":"objects"}],"rooms":[
		{"id":"hall","camera":` + block + `,"position":{"x":0,"y":0},"size":{"x":1000,"y":400},"objects":[` + strings.Join(zones, ",") + `]},
		{"id":"side","position":{"x":1000,"y":0},"size":{"x":400,"y":400},"objects":[]}]}`
	cfg.NoAudio, cfg.InlineAssets = true, true
	// Reading the real devices of a display test allocates.
	cfg.Input.Source = &input.ManualSource{}
	cfg.Width, cfg.Height = 100, 50
	cfg.FS = fstest.MapFS{"w.world.json": {Data: []byte(world)}}
	cfg.OnAssetError = func(err error) { s.errors = append(s.errors, err) }
	s.Engine = New(cfg)
	t.Cleanup(s.Close)
	s.hero = ecs.NewEntity2(s.World(), gfx.Transform{Pos: at}, camera.Target{})
	s.hall = mustLoadRoom(t, s.Engine, "w.world.json", "hall")
	s.ticks(t, 2)
	return s
}

func zoneJSON(id, pos, zone string) string {
	return `{"id":"` + id + `","components":{"Transform":{"Pos":` + pos + `},"CameraZone":{` + zone + `}}}`
}

// arena is a zone of 200 by 100 at (400, 100).
func arena(more string) string {
	return zoneJSON("arena", `{"X":400,"Y":100}`, `"Size":{"X":200,"Y":100}`+more)
}

var arenaRect = gfx.Rect{Min: gfx.Vec2{X: 400, Y: 100}, Max: gfx.Vec2{X: 600, Y: 200}}

func (s *zoneStage) ticks(t *testing.T, n int) {
	t.Helper()
	for range n {
		if err := s.Update(); err != nil {
			t.Fatal(err)
		}
	}
}

// walk puts the hero at (x, y) and runs one tick.
func (s *zoneStage) walk(t *testing.T, x, y float32) {
	t.Helper()
	ecs.GetComp[gfx.Transform](s.World(), s.hero).Pos = gfx.Vec2{X: x, Y: y}
	s.ticks(t, 1)
}

func (s *zoneStage) wantBounds(t *testing.T, when string, want gfx.Rect) {
	t.Helper()
	if got := s.CameraRig().Bounds; got != want {
		t.Errorf("%s: bounds %v, want %v", when, got, want)
	}
}

func (s *zoneStage) wantCamera(t *testing.T, when string, x, y, zoom float32) {
	t.Helper()
	if c := s.Camera(); c.Pos.Sub(gfx.Vec2{X: x, Y: y}).Len() > 0.01 || c.Zoom != zoom && !(c.Zoom == 0 && zoom == 1) {
		t.Errorf("%s: camera at %v zoom %v, want (%v, %v) zoom %v", when, c.Pos, c.Zoom, x, y, zoom)
	}
}

// TestCameraZone: the view glides into the zone within its time, stays inside
// it, and glides back when the hero is 4 units out.
func TestCameraZone(t *testing.T) {
	s := newZoneStage(t, Config{}, `{}`, gfx.Vec2{X: 300, Y: 150}, arena(`,"Zoom":2`))
	s.Camera().Zoom = 1
	s.wantCamera(t, "outside", 300, 150, 1)

	last := s.Camera().Pos
	s.walk(t, 402, 150)
	if d := s.Camera().Pos.Sub(last).Len(); d > 2 || !s.CameraRig().Gliding() {
		t.Errorf("the camera jumped %v into the zone", d)
	}
	s.ticks(t, 31)
	// Half a view at zoom 2 is 25 by 12.5.
	s.wantCamera(t, "inside", 425, 150, 2)
	s.wantBounds(t, "inside", arenaRect)

	s.walk(t, 397, 150)
	s.wantBounds(t, "3 units out", arenaRect)
	s.walk(t, 395, 150)
	s.wantBounds(t, "5 units out", hallRect)
	if z := s.Camera().Zoom; z < 1.9 {
		t.Errorf("the zoom jumped to %v", z)
	}
	s.ticks(t, 32)
	s.wantCamera(t, "outside again", 395, 150, 1)
	if z := s.CameraRig().Zoom; z != (camera.Zoom{}) {
		t.Errorf("zoom policy %+v, want the game's", z)
	}
	s.Camera().Zoom = 3
	s.ticks(t, 2)
	s.wantCamera(t, "the game's zoom", 395, 150, 3)
}

func TestCameraZoneFields(t *testing.T) {
	inside := gfx.Vec2{X: 410, Y: 110}
	tests := []struct {
		name, block, zone string
		x, y              float32
		bounds            gfx.Rect
	}{
		{"plain", `{}`, ``, 450, 125, arenaRect},
		{"free", `{}`, `,"Free":true`, 410, 110, hallRect},
		{"static shows its center", `{}`, `,"Mode":"static"`, 500, 150, arenaRect},
		{"free and static too", `{}`, `,"Mode":"static","Free":true`, 500, 150, hallRect},
		{"over the room's anchor", `{"mode":"static","anchor":{"x":100,"y":100}}`, ``, 500, 150, arenaRect},
		{"axes", `{}`, `,"Axes":"y"`, 500, 125, arenaRect},
		{"larger view is centered", `{}`, `,"Zoom":0.25`, 500, 150, arenaRect},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newZoneStage(t, Config{}, tc.block, inside, arena(tc.zone))
			if s.CameraRig().Gliding() {
				t.Error("a room entered inside a zone glides")
			}
			if c := s.Camera().Pos; c.Sub(gfx.Vec2{X: tc.x, Y: tc.y}).Len() > 0.01 {
				t.Errorf("camera at %v, want (%v, %v)", c, tc.x, tc.y)
			}
			s.wantBounds(t, "inside", tc.bounds)
		})
	}
}

// TestCameraZoneZoom: a fit mode fits the zone, or the room if the zone is
// Free, and the room's own zoom is back outside.
func TestCameraZoneZoom(t *testing.T) {
	for _, tc := range []struct {
		name, zone string
		zoom       float32
	}{
		// The screen is 100 by 50, the zone 200 by 100, the room 1000 by 400.
		{"the room's", ``, 2},
		{"a Zoom alone is fixed", `,"Zoom":3`, 3},
		{"fixed", `,"ZoomMode":"fixed","Zoom":3`, 3},
		{"whole", `,"Zoom":3.7,"WholeZoom":true`, 3},
		{"fit the zone", `,"ZoomMode":"fit","Zoom":3`, 0.5},
		{"fit the room", `,"ZoomMode":"fit","Free":true`, 0.1},
		{"fill the room", `,"ZoomMode":"fill","Free":true`, 0.125},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newZoneStage(t, Config{}, `{"zoom":{"mode":"fixed","value":2}}`, gfx.Vec2{X: 500, Y: 150}, arena(`,"Time":-1`+tc.zone))
			if z := s.Camera().Zoom; z != tc.zoom {
				t.Errorf("zoom %v, want %v", z, tc.zoom)
			}
			s.walk(t, 50, 50)
			s.ticks(t, 2)
			if z := s.Camera().Zoom; z != 2 {
				t.Errorf("zoom %v outside, want the room's 2", z)
			}
		})
	}
}

func TestCameraZonePicks(t *testing.T) {
	zone := func(id, pos, size, more string) string {
		return zoneJSON(id, pos, `"Time":-1,"Size":`+size+more)
	}
	s := newZoneStage(t, Config{}, `{}`, gfx.Vec2{X: 50, Y: 50},
		zone("big", `{"X":100,"Y":0}`, `{"X":400,"Y":400}`, ``),
		zone("small", `{"X":200,"Y":0}`, `{"X":100,"Y":400}`, ``),
		zone("first", `{"X":400,"Y":0}`, `{"X":350,"Y":400}`, `,"Priority":1`),
		zone("flat", `{"X":0,"Y":0}`, `{"X":100,"Y":0}`, ``),
		zone("beside", `{"X":900,"Y":0}`, `{"X":300,"Y":400}`, ``),
		zone("wrong", `{"X":800,"Y":0}`, `{"X":50,"Y":400}`, `,"Mode":"orbit","Axes":"z"`),
	)
	rect := func(x0, x1 float32) gfx.Rect {
		return gfx.Rect{Min: gfx.Vec2{X: x0}, Max: gfx.Vec2{X: x1, Y: 400}}
	}
	for _, step := range []struct {
		name string
		x    float32
		want gfx.Rect
	}{
		{"in no zone", 60, hallRect},
		{"in the big one", 150, rect(100, 500)},
		{"the smaller one wins", 250, rect(200, 300)},
		{"back in the big one", 350, rect(100, 500)},
		{"the priority wins over the area", 450, rect(400, 750)},
		{"a zone whose center is in another room", 950, hallRect},
		{"a zone with mistakes", 820, hallRect},
	} {
		s.walk(t, step.x, 200)
		s.wantBounds(t, step.name, step.want)
		if s.CameraRig().Gliding() {
			t.Errorf("%s: a zone with a negative Time glides", step.name)
		}
	}
	s.ticks(t, 2)
	if len(s.errors) != 1 || !strings.Contains(s.errors[0].Error(), `unknown Mode "orbit"`) || !strings.Contains(s.errors[0].Error(), `unknown Axes "z"`) {
		t.Errorf("errors %v, want one with the mode and the axes", s.errors)
	}
}

// TestCameraZoneChanges: the view goes along with a zone that moves, the
// zone stays while the hero is away, and ends with its entity.
func TestCameraZoneChanges(t *testing.T) {
	s := newZoneStage(t, Config{}, `{}`, gfx.Vec2{X: 500, Y: 150}, arena(``))
	en := objectOf(t, s.hall, "arena")
	ecs.GetComp[gfx.Transform](s.World(), en).Pos.X = 410
	s.ticks(t, 1)
	s.wantBounds(t, "moved", gfx.Rect{Min: gfx.Vec2{X: 410, Y: 100}, Max: gfx.Vec2{X: 610, Y: 200}})
	if s.CameraRig().Gliding() {
		t.Error("a zone that moves starts a glide")
	}
	s.World().RemoveComp(s.hero, ecs.RegisterComp[camera.Target]())
	s.ticks(t, 1)
	s.wantBounds(t, "without a target", gfx.Rect{Min: gfx.Vec2{X: 410, Y: 100}, Max: gfx.Vec2{X: 610, Y: 200}})
	s.World().DeleteEntity(en)
	s.ticks(t, 1)
	s.wantBounds(t, "deleted", hallRect)
}

// TestCameraZoneBounds: Bounds the game set itself are back after the zone,
// and ones it sets inside the zone stay.
func TestCameraZoneBounds(t *testing.T) {
	own := gfx.Rect{Max: gfx.Vec2{X: 900, Y: 300}}
	s := newZoneStage(t, Config{}, `{}`, gfx.Vec2{X: 50, Y: 50}, arena(``))
	s.CameraRig().Bounds = own
	s.walk(t, 500, 150)
	s.wantBounds(t, "inside", arenaRect)
	s.walk(t, 50, 50)
	s.wantBounds(t, "outside", own)

	s.walk(t, 500, 150)
	inside := gfx.Rect{Max: gfx.Vec2{X: 700, Y: 300}}
	s.CameraRig().Bounds = inside
	s.walk(t, 50, 50)
	s.wantBounds(t, "set inside", inside)
}

// TestCameraZoneRooms: the zone ends with the room, and its zoom does not go
// along into the next.
func TestCameraZoneRooms(t *testing.T) {
	s := newZoneStage(t, Config{}, `{"mode":"smooth"}`, gfx.Vec2{X: 50, Y: 50}, arena(`,"Zoom":2,"Mode":"static"`))
	s.Camera().Zoom = 1.5
	s.walk(t, 500, 150)
	s.ticks(t, 40)
	s.wantCamera(t, "inside", 500, 150, 2)

	side := mustLoadRoom(t, s.Engine, "w.world.json", "side")
	s.walk(t, 1200, 200)
	s.ticks(t, 2)
	s.wantBounds(t, "next room", roomRect(side.world.room))
	s.wantCamera(t, "next room", 1200, 200, 1.5)
	if got := s.CameraRig().Settings(); got != (camera.Settings{}) {
		t.Errorf("settings %+v, want the game's", got)
	}
	// Back without a snap, as across an open border, and into the zone.
	s.EnterRoomCamera(s.hall)
	s.walk(t, 500, 150)
	s.wantBounds(t, "back", arenaRect)
	s.UnloadRoom(s.hall)
	s.UnloadRoom(side)
	s.ticks(t, 40) // the glide into the zone ends first
	if got := s.CameraRig().Settings(); got != (camera.Settings{}) {
		t.Errorf("settings without a room %+v, want the game's", got)
	}
}

// TestCameraZoneReload: a reload that changes the room's camera and size
// keeps the zone, and takes effect outside of it.
func TestCameraZoneReload(t *testing.T) {
	s := newZoneStage(t, Config{}, `{"mode":"smooth"}`, gfx.Vec2{X: 500, Y: 150}, arena(``))
	text, _ := s.cfg.FS.(fstest.MapFS)
	changed := strings.NewReplacer(`"mode":"smooth"`, `"mode":"spring"`, `"size":{"x":1000,`, `"size":{"x":960,`).Replace(string(text["w.world.json"].Data))
	s.SetWorldData("w.world.json", []byte(changed))
	s.ticks(t, 2)
	s.wantBounds(t, "inside", arenaRect)
	if m := s.CameraRig().Mode; m != camera.FollowSpring {
		t.Errorf("mode %q, want the new one", m)
	}
	s.walk(t, 50, 50)
	s.wantBounds(t, "outside", gfx.Rect{Max: gfx.Vec2{X: 960, Y: 400}})
}

func TestCameraZoneOff(t *testing.T) {
	s := newZoneStage(t, Config{NoRoomCamera: true}, `{}`, gfx.Vec2{X: 500, Y: 150}, arena(``))
	s.ApplyRoomCamera(s.hall)
	s.ticks(t, 2)
	s.wantBounds(t, "NoRoomCamera", hallRect)
}

func TestCameraZoneAllocs(t *testing.T) {
	s := newZoneStage(t, Config{}, `{}`, gfx.Vec2{X: 500, Y: 150}, arena(`,"Zoom":2,"Mode":"spring","SpringDamping":0.5,"DeadZone":"on","LookAhead":"on","LookAheadDistance":20`))
	s.ticks(t, 40)
	if n := testing.AllocsPerRun(50, func() { s.Update() }); n != 0 {
		t.Errorf("a tick inside a zone allocates %v times", n)
	}
}

func TestRoomCameraAnchor(t *testing.T) {
	s := newZoneStage(t, Config{}, `{"mode":"static","anchor":{"x":300,"y":390}}`, gfx.Vec2{X: 800, Y: 100})
	s.wantCamera(t, "anchor", 300, 375, 1) // the view stays inside the room
	s.ApplyRoomCamera(mustLoadRoom(t, s.Engine, "w.world.json", "side"))
	s.ticks(t, 2)
	if got := s.CameraRig().Settings(); got.Anchored {
		t.Errorf("the next room has the anchor: %+v", got)
	}
}

func TestSetCameraFollow(t *testing.T) {
	yes, far := true, 96.0
	look := worldfile.Camera{LookAhead: &worldfile.CameraLookAhead{On: &yes, Distance: &far}}
	s := newZoneStage(t, Config{}, `{"mode":"smooth"}`, gfx.Vec2{X: 50, Y: 50}, arena(`,"Zoom":2,"Time":-1`))
	s.Camera().Zoom = 1
	before := s.CameraRig().Settings()
	if err := s.SetCameraFollow(look); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCameraFollow(worldfile.Camera{Mode: "spring", Zoom: &worldfile.CameraZoom{Mode: "fixed", Value: 3}}); err != nil {
		t.Fatal(err)
	}
	want := before
	want.LookAhead, want.Mode = camera.LookAhead{On: true, Distance: 96}, camera.FollowSpring
	want.Zoom = camera.Zoom{Mode: camera.ZoomFixed, Value: 3}
	check := func(when string) {
		t.Helper()
		if got := s.CameraRig().Settings(); got != want {
			t.Errorf("%s: settings %+v, want %+v", when, got, want)
		}
	}
	check("calls add up")
	s.walk(t, 500, 150)
	want.Anchor, want.Anchored = arenaRect.Center(), true
	check("over the zone")
	s.ResetCameraFollow()
	if got := s.CameraRig().Settings(); got.Mode != camera.FollowSmooth || got.LookAhead.On || got.Zoom.Value != 2 {
		t.Errorf("reset inside the zone: %+v", got)
	}
	s.walk(t, 50, 50)
	s.ticks(t, 2)
	s.wantCamera(t, "the zoom is the game's again", 50, 50, 1)
	if got := s.CameraRig().Settings(); got != before {
		t.Errorf("settings %+v, want %+v", got, before)
	}

	for text, block := range map[string]worldfile.Camera{
		"camera.mode":   {Mode: "orbit"},
		"camera.anchor": {Anchor: &worldfile.Vec{}},
	} {
		if err := s.SetCameraFollow(block); err == nil || !strings.Contains(err.Error(), text) {
			t.Errorf("error %v, want %q", err, text)
		}
	}
	if got := s.CameraRig().Settings(); got != before {
		t.Errorf("a mistake changed the settings to %+v", got)
	}

	// Without a room it goes over the game's own.
	s.UnloadRoom(s.hall)
	if err := s.SetCameraFollow(look); err != nil {
		t.Fatal(err)
	}
	if s.CameraBase().LookAhead.On || !s.CameraRig().LookAhead.On {
		t.Error("without a room: the base has the look-ahead or the rig does not")
	}
	s.ResetCameraFollow()
	s.CameraRig().Mode = camera.FollowSpring
	if s.CameraBase().Mode != camera.FollowSpring {
		t.Error("the base is still held after the reset")
	}
}

// TestCameraZoneEvents: CameraZone and the events follow the camera's own
// choice of a zone, and a change that keeps the zone sends nothing.
func TestCameraZoneEvents(t *testing.T) {
	s := newZoneStage(t, Config{}, `{}`, gfx.Vec2{X: 50, Y: 50},
		arena(`,"Time":-1`), zoneJSON("pit", `{"X":550,"Y":100}`, `"Time":-1,"Priority":1,"Size":{"X":200,"Y":100}`))
	entered := system.NewEventReader[camera.ZoneEntered](s.World())
	left := system.NewEventReader[camera.ZoneLeft](s.World())
	arena, pit := objectOf(t, s.hall, "arena"), objectOf(t, s.hall, "pit")
	none := ecs.Entity{}
	check := func(when string, zone, wantLeft, wantEntered ecs.Entity) {
		t.Helper()
		target := s.hero
		if zone == none {
			target = none
		}
		if z, tg := s.CameraZone(); z != zone || tg != target {
			t.Errorf("%s: CameraZone %v, %v, want %v, %v", when, z, tg, zone, target)
		}
		var out, in ecs.Entity
		for ev := range left.Read() {
			if out != none || ev.Target != s.hero {
				t.Errorf("%s: left %+v", when, ev)
			}
			out = ev.Zone
		}
		for ev := range entered.Read() {
			if in != none || ev.Target != s.hero {
				t.Errorf("%s: entered %+v", when, ev)
			}
			in = ev.Zone
		}
		if out != wantLeft || in != wantEntered {
			t.Errorf("%s: left %v and entered %v, want %v and %v", when, out, in, wantLeft, wantEntered)
		}
	}
	check("outside", none, none, none)
	s.walk(t, 500, 150)
	check("into the arena", arena, none, arena)
	s.walk(t, 398, 150)
	check("on its edge", arena, none, none)
	s.walk(t, 410, 150)
	ecs.GetComp[camera.Zone](s.World(), arena).Zoom = 2
	s.ApplyRoomCamera(s.hall)
	s.ticks(t, 1)
	check("a new zoom and the room again", arena, none, none)
	s.walk(t, 560, 150)
	check("into the pit", pit, arena, pit)
	s.World().DeleteEntity(pit)
	if z, _ := s.CameraZone(); z != none {
		t.Errorf("CameraZone is the deleted %v", z)
	}
	s.ticks(t, 1)
	check("the pit is gone", arena, pit, arena)
	s.UnloadRoom(s.hall)
	s.ticks(t, 1)
	check("the room is gone", none, arena, none)
}
