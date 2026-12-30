package room

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/camera"
	"github.com/weakpixel/engine/runtime/tilemap"
)

const stripKey = "strip/strip.world.json"

// openWorld is a world of rooms with open borders.
func openWorld(defaultRoom string, rooms ...string) *fstest.MapFile {
	f := worldDoc(`[{"id":"actors","kind":"objects"}]`, defaultRoom, rooms...)
	f.Data = []byte(strings.Replace(string(f.Data), `"tileSize"`, `"borders":"open","tileSize"`, 1))
	return f
}

// stripFiles is a world of rooms side by side, 128 by 64: a, b, c, d, e, and
// a cellar far below them. Each has a spawn "door" in its middle; b has a
// barrel. The screen of the tests is 64 by 64.
func stripFiles() fstest.MapFS {
	var rooms []string
	for i, id := range []string{"a", "b", "c", "d", "e"} {
		objs := []string{spawnDoc(64, 32, "door")}
		if id == "b" {
			objs = append(objs, `{"id":"barrel","components":{`+transform(100, 32)+`}}`)
		}
		rooms = append(rooms, worldRoom(id, i*128, 0, 128, 64, objs...))
	}
	rooms = append(rooms, worldRoom("cellar", 0, 5000, 128, 64, spawnDoc(64, 32, "door")))
	return fstest.MapFS{stripKey: openWorld("a", rooms...)}
}

// scrollEnv is an env in a world with open borders that writes down the
// moments of its rooms.
type scrollEnv struct {
	*env
	log []string
}

func newScrollEnv(t *testing.T, files fstest.MapFS, change func(*Config)) *scrollEnv {
	t.Helper()
	s := &scrollEnv{}
	note := func(format string, args ...any) { s.log = append(s.log, fmt.Sprintf(format, args...)) }
	cfg := Config{
		OnLoad:   func(l *game.Room) { note("load %s", l.ID()) },
		OnUnload: func(l *game.Room) { note("unload %s", l.ID()) },
		OnEnter:  func(ev Entered) { note("enter %s from %q", ev.To, ev.From) },
		OnLeave:  func(ev Left) { note("leave %s to %q", ev.From, ev.To) },
	}
	if change != nil {
		change(&cfg)
	}
	s.env = newEnvFiles(t, cfg, files)
	ecs.SetComp(s.e.World(), s.hero, camera.Target{})
	return s
}

// enterStrip starts in the middle of room a of the strip.
func enterStrip(t *testing.T, change func(*Config)) *scrollEnv {
	t.Helper()
	s := newScrollEnv(t, stripFiles(), change)
	s.rooms.Start(stripKey, "a", "door")
	s.idle(t)
	s.update(t, 3)
	return s
}

// walkBy moves the hero to x in steps of at most 4 units, one per tick.
func (s *scrollEnv) walkBy(t *testing.T, x float32, each func()) {
	t.Helper()
	for s.pos().X != x {
		p := s.pos()
		p.X += min(max(x-p.X, -4), 4)
		s.walk(p)
		s.update(t, 1)
		if each != nil {
			each()
		}
	}
}

func (s *scrollEnv) loaded() string {
	var ids []string
	for _, l := range s.rooms.Loaded() {
		ids = append(ids, l.ID())
	}
	slices.Sort(ids)
	return strings.Join(ids, " ")
}

func (s *scrollEnv) wantLog(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(s.log, want) {
		t.Errorf("moments\n\t%s\nwant\n\t%s", strings.Join(s.log, "\n\t"), strings.Join(want, "\n\t"))
	}
	s.log = nil
}

func (s *scrollEnv) noErrors(t *testing.T) {
	t.Helper()
	for _, err := range s.errs {
		t.Error(err)
	}
}

// TestScrollMoments: walking right loads the rooms ahead, enters each once,
// in order, and unloads the ones behind; the hero stays one, never stops and
// nothing covers the screen.
func TestScrollMoments(t *testing.T) {
	s := enterStrip(t, nil)
	s.wantLog(t, "load a", `enter a from ""`, "load b")
	first := s.rooms.Current()
	s.walkBy(t, 320, func() {
		if s.rooms.Busy() || s.e.Held() {
			t.Fatal("scrolling started a transition or held the game")
		}
	})
	s.wantLog(t, "leave a to \"b\"", `enter b from "a"`, "load c", "leave b to \"c\"", `enter c from "b"`, "unload a", "load d")
	if !first.Unloaded() || s.rooms.Room() != "c" || !s.rooms.Scrolled() {
		t.Errorf("a unloaded %v, room %q, scrolled %v", first.Unloaded(), s.rooms.Room(), s.rooms.Scrolled())
	}
	if n := count(s.rooms.travelers); n != 1 || !s.e.World().IsAlive(s.hero) {
		t.Errorf("%d travelers", n)
	}
	s.noErrors(t)
}

// TestScrollEvents: a scroll sends Left and Entered as events, too.
func TestScrollEvents(t *testing.T) {
	s := enterStrip(t, nil)
	left, entered := system.NewEventReader[Left](s.e.World()), system.NewEventReader[Entered](s.e.World())
	var got []string
	s.walkBy(t, 140, func() {
		for ev := range left.Read() {
			got = append(got, fmt.Sprintf("left %s %s %v", ev.From, ev.To, ev.Scrolled))
		}
		for ev := range entered.Read() {
			got = append(got, fmt.Sprintf("entered %s %s %v %v %v", ev.From, ev.To, ev.Scrolled, ev.World == stripKey, ev.Room == s.rooms.Current()))
		}
	})
	if want := []string{"left a b true", "entered a b true true true"}; !slices.Equal(got, want) {
		t.Errorf("events %q", got)
	}
	if tick, ok := s.rooms.EnteredTick(); !ok || s.e.Tick()-tick > 10 {
		t.Errorf("entered at %d, now %d", tick, s.e.Tick())
	}
}

// TestScrollBorder: a hero that steps back and forth on the border does not
// flip the room, and rooms do not load again on a short way back.
func TestScrollBorder(t *testing.T) {
	s := enterStrip(t, nil)
	s.walkBy(t, 140, nil)
	s.log = nil
	for range 5 {
		s.walkBy(t, 125, nil)
		s.walkBy(t, 131, nil)
	}
	s.wantLog(t)
	s.walkBy(t, 64, nil)
	s.walkBy(t, 200, nil)
	s.wantLog(t, `leave b to "a"`, `enter a from "b"`, `leave a to "b"`, `enter b from "a"`, "load c")
}

// TestScrollClosed: a room with closed borders neither loads a neighbor nor
// lets the hero into one.
func TestScrollClosed(t *testing.T) {
	files := stripFiles()
	files[stripKey].Data = []byte(strings.Replace(string(files[stripKey].Data), `{"id":"b",`, `{"id":"b","borders":"closed",`, 1))
	s := newScrollEnv(t, files, nil)
	s.rooms.Start(stripKey, "a", "door")
	s.idle(t)
	s.walkBy(t, 200, nil)
	s.wantLog(t, "load a", `enter a from ""`)
	if r := s.e.CameraRig().Reach; r != (gfx.Rect{}) {
		t.Errorf("reach %v in a closed room", r)
	}
}

// TestScrollNoExits: with NoExits, as in the editor's Play, borders are
// closed.
func TestScrollNoExits(t *testing.T) {
	s := enterStrip(t, func(c *Config) { c.NoExits = true })
	s.walkBy(t, 200, nil)
	s.wantLog(t, "load a", `enter a from ""`)
}

// TestScrollLateRoom: a hero that is faster than the loading waits, held,
// until its room is there.
func TestScrollLateRoom(t *testing.T) {
	s := enterStrip(t, nil)
	s.walk(gfx.Vec2{X: 128*3 + 64, Y: 32}) // d is out of the loading range
	s.update(t, 1)
	if !s.e.Held() || s.rooms.Room() != "a" {
		t.Fatalf("held %v in %q, want the game held in a", s.e.Held(), s.rooms.Room())
	}
	s.tickUntil(t, "d to be entered", func() bool { return s.rooms.Room() == "d" })
	s.update(t, 1)
	if s.e.Held() {
		t.Error("still held after d was entered")
	}
	s.noErrors(t)
}

// TestScrollFailedRoom: a neighbor that does not load is reported once and
// does not hold the game; it is tried again after the hero was away.
func TestScrollFailedRoom(t *testing.T) {
	files := stripFiles()
	files[stripKey].Data = []byte(strings.Replace(string(files[stripKey].Data), `{"id":"c","position":{"x":256,"y":0},"size":{"x":128,"y":64},"objects":[`,
		`{"id":"c","position":{"x":256,"y":0},"size":{"x":128,"y":64},"objects":[{"components":{"Nope":{}}},`, 1))
	s := newScrollEnv(t, files, nil)
	s.rooms.Start(stripKey, "a", "door")
	s.idle(t)
	s.walkBy(t, 300, func() {
		if s.e.Held() {
			t.Fatal("a failed room holds the game")
		}
	})
	if len(s.errs) != 1 || !strings.Contains(s.errs[0].Error(), `loading "c" beside "b"`) {
		t.Fatalf("errors %v, want one for c", s.errs)
	}
	if s.rooms.Room() != "b" {
		t.Errorf("room %q, want b: c is not there", s.rooms.Room())
	}
	s.walkBy(t, 20, nil)
	s.walkBy(t, 200, nil)
	if len(s.errs) != 2 {
		t.Errorf("%d errors after coming back, want a second try", len(s.errs))
	}
}

// TestScrollChasingObject: a room stays loaded while one of its objects is
// near the view, and a traveler does not keep one.
func TestScrollChasingObject(t *testing.T) {
	s := enterStrip(t, nil)
	s.walkBy(t, 200, nil)
	b := s.rooms.Current()
	barrel := s.mustObject(t, "barrel")
	follow := func() { ecs.GetComp[gfx.Transform](s.e.World(), barrel).Pos = s.pos().Add(gfx.Vec2{X: -20}) }
	s.walkBy(t, 600, follow)
	if s.rooms.Room() != "e" || b.Unloaded() || s.rooms.Of(barrel) != b {
		t.Fatalf("room %q, b unloaded %v: want b loaded behind the chasing barrel", s.rooms.Room(), b.Unloaded())
	}
	ecs.GetComp[gfx.Transform](s.e.World(), barrel).Pos = gfx.Vec2{X: 200}
	s.update(t, 1)
	if !b.Unloaded() {
		t.Error("b is loaded after its barrel went back")
	}
}

// TestScrollScreenObject: an object that is fixed to the screen does not keep
// its room loaded, although its screen position, read as a world position, is
// near the view in the first room.
func TestScrollScreenObject(t *testing.T) {
	files := stripFiles()
	hint := `{"id":"hint","layer":"actors","components":{` + transform(4, 6) + `,"Label":{"Text":"c"},"ScreenSpace":{}}}`
	doc := string(files[stripKey].Data)
	room := `{"id":"c","position":{"x":256,"y":0},"size":{"x":128,"y":64},"objects":[`
	if !strings.Contains(doc, room) {
		t.Fatalf("no room c in %s", doc)
	}
	files[stripKey].Data = []byte(strings.Replace(doc, room, room+hint+",", 1))
	s := newScrollEnv(t, files, nil)
	s.rooms.Start(stripKey, "a", "door")
	s.idle(t)
	s.walkBy(t, 320, nil)
	c := s.rooms.Current()
	if s.rooms.Room() != "c" || s.rooms.Of(s.mustObject(t, "hint")) != c {
		t.Fatalf("room %q, want c with its hint", s.rooms.Room())
	}
	s.walkBy(t, 20, nil)
	if !c.Unloaded() {
		t.Errorf("loaded %q, want c unloaded behind the hero", s.loaded())
	}
	s.noErrors(t)
}

// TestScrollPlacedHero: a hero placed in a room survives the unload of that
// room with its art, and is not there twice when the room loads again.
func TestScrollPlacedHero(t *testing.T) {
	files := returnFiles(t)
	doc := func(id string, x int, objs ...string) string { return worldRoom(id, x, 0, 128, 64, objs...) }
	files[returnKey] = openWorld("a",
		doc("a", 0, spawnDoc(64, 32, "door"), `{"id":"hero","layer":"actors","prefab":"h/hero.prefab.json"}`,
			`{"id":"lamp","layer":"actors","components":{"Transform":{},"Sprite":{"ID":"h/hero.png"},"Parent":{"Entity":"hero","Local":{"Pos":{"X":2}}}}}`),
		doc("b", 128), doc("c", 256), doc("d", 384))
	s := newScrollEnv(t, files, nil)
	s.e.World().DeleteEntity(s.hero)
	s.rooms.Start(returnKey, "a", "door")
	s.idle(t)
	w := s.e.World()
	s.hero = s.mustObject(t, "hero")
	ecs.SetComp(w, s.hero, camera.Target{})
	art := ecs.GetComp[gfx.Sprite](w, s.mustObject(t, "lamp")).ID
	for range 2 {
		s.walkBy(t, 450, nil)
		if strings.Contains(s.loaded(), "a") {
			t.Fatalf("loaded %q, want a unloaded", s.loaded())
		}
		if !s.e.Stores().Sprites().Ready(art) {
			t.Error("the lamp's art is gone")
		}
		s.walkBy(t, 64, nil)
		if n := count(s.rooms.travelers); n != 1 || countParents(w, s.hero) != 2 {
			t.Errorf("%d travelers with %d attached, want 1 with 2", n, countParents(w, s.hero))
		}
	}
	s.noErrors(t)
}

// TestTravelerPanelNotCropped: the panel of an object that goes on into other
// rooms is not cropped to the room it was placed in; one that stays is.
func TestTravelerPanelNotCropped(t *testing.T) {
	files := stripFiles()
	panel := `,"ParallaxPanel":{"Size":{"X":32,"Y":32}}`
	files[stripKey] = openWorld("a", worldRoom("a", 0, 0, 128, 64, spawnDoc(64, 32, "door"),
		`{"id":"window","layer":"actors","components":{`+transform(8, 8)+panel+`}}`,
		`{"id":"ship","layer":"actors","components":{`+transform(40, 8)+panel+`,"RoomTraveler":{}}}`))
	s := newScrollEnv(t, files, nil)
	s.rooms.Start(stripKey, "a", "door")
	s.idle(t)
	s.noErrors(t)
	want, found := map[string]gfx.Rect{"window": {Max: gfx.Vec2{X: 128, Y: 64}}, "ship": {}}, 0
	for _, o := range s.rooms.Current().Objects() {
		p := ecs.GetCompOrNil[gfx.ParallaxPanel](s.e.World(), o.Entity)
		if p == nil {
			continue
		}
		found++
		if p.Room != want[o.ID] {
			t.Errorf("%s is cropped to %v, want %v", o.ID, p.Room, want[o.ID])
		}
	}
	if found != 2 {
		t.Errorf("%d panels, want 2", found)
	}
}

// TestScrollLeader: with several travelers the one the camera follows
// decides, else the one with the lowest id.
func TestScrollLeader(t *testing.T) {
	s := enterStrip(t, nil)
	other := ecs.NewEntity2(s.e.World(), gfx.Transform{Pos: gfx.Vec2{X: 200, Y: 32}}, Traveler{})
	s.update(t, 3)
	if s.rooms.Room() != "a" {
		t.Errorf("room %q, want a: the camera follows the first hero", s.rooms.Room())
	}
	ecs.RemoveComp[camera.Target](s.e.World(), s.hero)
	s.update(t, 3)
	if s.rooms.Room() != "a" {
		t.Errorf("room %q, want a: the first hero has the lower id", s.rooms.Room())
	}
	ecs.SetComp(s.e.World(), other, camera.Target{})
	s.update(t, 3)
	if s.rooms.Room() != "b" {
		t.Errorf("room %q, want b", s.rooms.Room())
	}
}

// TestScrollOverlap: overlapping open rooms are reported once, and the
// current one wins where they overlap.
func TestScrollOverlap(t *testing.T) {
	s := newScrollEnv(t, fstest.MapFS{stripKey: openWorld("a",
		worldRoom("a", 0, 0, 128, 64, spawnDoc(64, 32, "door")), worldRoom("b", 100, 0, 128, 64))}, nil)
	s.rooms.Start(stripKey, "a", "door")
	s.idle(t)
	s.walkBy(t, 127, nil)
	if s.rooms.Room() != "a" {
		t.Errorf("room %q inside a", s.rooms.Room())
	}
	s.walkBy(t, 140, nil)
	s.walkBy(t, 105, nil)
	if s.rooms.Room() != "b" {
		t.Errorf("room %q inside b", s.rooms.Room())
	}
	if len(s.errs) != 1 || !strings.Contains(s.errs[0].Error(), `rooms "a" and "b" have open borders and overlap`) {
		t.Errorf("errors %v", s.errs)
	}
}

// TestScrollCamera: the camera follows the hero across borders without a
// jump, between rooms of one height and of different heights.
func TestScrollCamera(t *testing.T) {
	for _, tc := range []struct {
		name string
		b    string
	}{
		{"same height", worldRoom("b", 128, 0, 128, 64)},
		{"higher room", worldRoom("b", 128, -200, 128, 264)},
		{"narrow room", worldRoom("b", 128, 0, 40, 64)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := 256
			if strings.Contains(tc.b, `"x":40`) {
				x = 168
			}
			s := newScrollEnv(t, fstest.MapFS{stripKey: openWorld("a",
				worldRoom("a", 0, 0, 128, 64, spawnDoc(64, 10, "door")), tc.b, worldRoom("c", x, 0, 128, 64))}, nil)
			s.rooms.Start(stripKey, "a", "door")
			s.idle(t)
			s.update(t, 3)
			last := s.e.Camera().Pos
			check := func() {
				t.Helper()
				now := s.e.Camera().Pos
				if d := now.Sub(last); max(d.X, -d.X, d.Y, -d.Y) > 8 {
					t.Fatalf("camera jumped from %v to %v with the hero at %v in %s", last, now, s.pos(), s.rooms.Room())
				}
				last = now
			}
			end := float32(x + 90)
			s.walkBy(t, end, check)
			if s.rooms.Room() != "c" || s.e.Camera().Pos.X != end {
				t.Errorf("camera at %v in %s, want the hero's x %v", s.e.Camera().Pos, s.rooms.Room(), end)
			}
			s.walkBy(t, 64, check)
			for range 60 {
				s.update(t, 1)
				check()
			}
			if p := s.e.Camera().Pos; p != (gfx.Vec2{X: 64, Y: 32}) {
				t.Errorf("camera at %v back in a, want (64, 32)", p)
			}
		})
	}
}

// TestScrollCameraOwnBounds: bounds the game set in OnEnter stay, without a
// reach over them.
func TestScrollCameraOwnBounds(t *testing.T) {
	own := gfx.Rect{Max: gfx.Vec2{X: 70, Y: 64}}
	var s *scrollEnv
	s = newScrollEnv(t, stripFiles(), func(c *Config) { c.OnEnter = func(Entered) { s.e.CameraRig().Bounds = own } })
	s.rooms.Start(stripKey, "a", "door")
	s.idle(t)
	s.update(t, 3)
	if rig := s.e.CameraRig(); rig.Bounds != own || rig.Reach != (gfx.Rect{}) {
		t.Errorf("bounds %v, reach %v", rig.Bounds, rig.Reach)
	}
}

// TestScrollBackdrops: only the current room shows its backdrops.
func TestScrollBackdrops(t *testing.T) {
	files := roomFiles(t)
	doc := string(openWorld("a", worldRoom("a", 0, 0, 128, 64, spawnDoc(64, 32, "door")), worldRoom("b", 128, 0, 128, 64)).Data)
	files[stripKey] = &fstest.MapFile{Data: []byte(strings.Replace(doc, `"layers":[`, `"layers":[{"id":"sky","kind":"image","image":"home/t.png","repeatX":true},`, 1))}
	s := newScrollEnv(t, files, nil)
	s.rooms.Start(stripKey, "a", "door")
	s.idle(t)
	check := func(id string) {
		t.Helper()
		if s.rooms.Room() != id || len(s.rooms.Loaded()) != 2 {
			t.Fatalf("in %q with %q loaded", s.rooms.Room(), s.loaded())
		}
		for _, l := range s.rooms.Loaded() {
			for _, en := range l.Map().Layers {
				tl := ecs.GetComp[tilemap.TileLayer](s.e.World(), en)
				if tl.NoBackdrop != (l.ID() != id) || !tl.WorldAnchor {
					t.Errorf("in %s: %s has NoBackdrop %v, WorldAnchor %v", id, l.ID(), tl.NoBackdrop, tl.WorldAnchor)
				}
			}
		}
	}
	s.walkBy(t, 100, nil)
	check("a")
	s.walkBy(t, 140, nil)
	check("b")
}

// TestScrollGoTo: a transition to a loaded neighbor uses it, one to a far
// room loads it, and both show the screen only with the rooms around the
// spawn loaded.
func TestScrollGoTo(t *testing.T) {
	s := enterStrip(t, nil)
	b := s.rooms.neighbor(stripKey, "b")
	s.log = nil
	s.goTo(t, "b")
	s.wantLog(t, `leave a to "b"`, `enter b from "a"`)
	if s.rooms.Current() != b || s.rooms.Scrolled() || s.pos() != (gfx.Vec2{X: 192, Y: 32}) {
		t.Errorf("in another b, scrolled %v, hero at %v", s.rooms.Scrolled(), s.pos())
	}
	if p := s.e.Camera().Pos; p.X != 192 {
		t.Errorf("camera at %v, want the hero", p)
	}

	s.update(t, 3)
	s.log = nil
	s.goTo(t, "cellar")
	if s.log[0] != "load cellar" || s.log[1] != `leave b to "cellar"` || s.log[len(s.log)-1] != `enter cellar from "b"` || s.loaded() != "cellar" {
		t.Errorf("loaded %q after %q; the unloads come between leave and enter", s.loaded(), s.log)
	}
}

// TestScrollGoToShowsNeighbors: a spawn at a border shows the next room, so
// the screen stays covered until that room is there.
func TestScrollGoToShowsNeighbors(t *testing.T) {
	files := stripFiles()
	doc := string(files[stripKey].Data)
	files[stripKey].Data = []byte(strings.Replace(doc, `{"id":"d","position":{"x":384,"y":0},"size":{"x":128,"y":64},"objects":[`,
		`{"id":"d","position":{"x":384,"y":0},"size":{"x":128,"y":64},"objects":[`+spawnDoc(120, 32, "edge")+`,`, 1))
	s := newScrollEnv(t, files, nil)
	s.rooms.Start(stripKey, "a", "door")
	s.idle(t)
	s.rooms.GoTo("d", "edge", Seconds(0, 0))
	s.tickUntil(t, "the screen to uncover", func() bool { return s.rooms.Phase() != Out && s.rooms.Phase() != Wait })
	if s.rooms.neighbor(stripKey, "e") == nil || !strings.Contains(s.loaded(), "e") {
		t.Errorf("uncovered with %q loaded, want e, which the view shows", s.loaded())
	}
	s.idle(t)
	s.noErrors(t)
}

// TestScrollGoToAfterObjectDied: a room object that died (a coin picked up)
// stays in its room's object list; a GoTo while that room is loaded skips
// it instead of asking a dead entity whether it travels.
func TestScrollGoToAfterObjectDied(t *testing.T) {
	s := enterStrip(t, nil)
	s.walkBy(t, 200, nil)
	s.e.World().DeleteEntity(s.mustObject(t, "barrel"))
	s.update(t, 1)
	s.rooms.GoTo("d", "door", Seconds(0, 0))
	s.idle(t)
	if s.rooms.Room() != "d" {
		t.Errorf("room %q, want d", s.rooms.Room())
	}
	s.noErrors(t)
}

// TestGoToSpawnPastDeadObject: looking for a spawn in a room whose objects
// include a dead one skips it.
func TestGoToSpawnPastDeadObject(t *testing.T) {
	s := enterStrip(t, nil)
	s.walkBy(t, 200, nil)
	s.e.World().DeleteEntity(s.mustObject(t, "barrel"))
	s.update(t, 1)
	if _, ok := s.rooms.findSpawn("nowhere"); ok {
		t.Error("found the spawn nowhere")
	}
	if _, ok := s.rooms.findSpawn("door"); !ok {
		t.Error("no spawn door in b")
	}
}

// TestScrollToAnotherWorld: leaving for another world unloads every room of
// the old one.
func TestScrollToAnotherWorld(t *testing.T) {
	files := stripFiles()
	for k, f := range worldFiles() {
		files[k] = f
	}
	s := newScrollEnv(t, files, nil)
	s.rooms.Start(stripKey, "a", "door")
	s.idle(t)
	s.update(t, 5)
	s.log = nil
	s.rooms.GoTo("hall", "entry", InWorld(cavesKey), Seconds(0, 0))
	s.idle(t)
	s.update(t, 2)
	s.wantLog(t, "load hall", `leave a to "hall"`, "unload a", "unload b", `enter hall from "a"`)
	if n := len(s.e.Rooms()); n != 1 || s.e.CameraRig().Reach != (gfx.Rect{}) {
		t.Errorf("%d rooms loaded, reach %v", n, s.e.CameraRig().Reach)
	}
	s.noErrors(t)
}

// TestScrollSameRoomAgain: GoTo of the current room loads it fresh and keeps
// its neighbors.
func TestScrollSameRoomAgain(t *testing.T) {
	s := enterStrip(t, nil)
	old := s.rooms.Current()
	s.log = nil
	s.goTo(t, "a")
	s.wantLog(t, "load a", `leave a to "a"`, "unload a", `enter a from "a"`)
	if !old.Unloaded() || s.loaded() != "a b" {
		t.Errorf("old a unloaded %v, loaded %q", old.Unloaded(), s.loaded())
	}
}

func TestScrollQueries(t *testing.T) {
	s := enterStrip(t, nil)
	b := s.rooms.neighbor(stripKey, "b")
	barrel := b.Objects()[1].Entity
	shot := ecs.NewEntity1(s.e.World(), gfx.Transform{Pos: gfx.Vec2{X: 200, Y: 10}})
	lost := ecs.NewEntity1(s.e.World(), gfx.Transform{Pos: gfx.Vec2{X: 200, Y: 900}})
	for _, tc := range []struct {
		what      string
		got, want *game.Room
	}{
		{"At a", s.rooms.At(gfx.Vec2{X: 10, Y: 10}), s.rooms.Current()},
		{"At b", s.rooms.At(gfx.Vec2{X: 150, Y: 10}), b},
		{"At a room that is not loaded", s.rooms.At(gfx.Vec2{X: 500, Y: 10}), nil},
		{"Of the hero", s.rooms.Of(s.hero), s.rooms.Current()},
		{"Of the barrel", s.rooms.Of(barrel), b},
		{"Of a shot over b", s.rooms.Of(shot), b},
		{"Of an entity outside", s.rooms.Of(lost), nil},
		{"Of no entity", s.rooms.Of(ecs.Entity{}), nil},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: %v, want %v", tc.what, tc.got, tc.want)
		}
	}
	if !s.rooms.Owns(b) || s.rooms.Owns(nil) {
		t.Error("Owns is wrong")
	}
}

// TestScrollAllocs: a tick of the director with three rooms loaded and
// nothing to load allocates nothing.
func TestScrollAllocs(t *testing.T) {
	s := enterStrip(t, nil)
	s.walkBy(t, 192, nil)
	s.update(t, 10)
	if s.loaded() != "a b c" {
		t.Fatalf("loaded %q", s.loaded())
	}
	if n := testing.AllocsPerRun(100, s.rooms.scrollRooms); n != 0 {
		t.Errorf("%v allocs per tick, want 0", n)
	}
}
