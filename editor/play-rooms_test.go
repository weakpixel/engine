package editor

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/camera"
	"github.com/weakpixel/engine/runtime/room"
)

// hero is a traveler the camera follows, at x, y of the room.
func heroObject(x, y float32) string {
	o := worldObject("hero", "actors", x, y, 0)
	return strings.Replace(o, `"components":{`, `"components":{"RoomTraveler":{},"CameraTarget":{},`, 1)
}

// rowText is worldText with loft right of start, open borders, and objects
// in start.
func rowText(objects ...string) string {
	s := worldText(`{"x":-64,"y":0}`, "[0]", objects...)
	return strings.Replace(s, `"tileSize"`, `"borders":"open","tileSize"`, 1)
}

// playFixture opens the room start of rowText in a game with a room director.
func playFixture(t *testing.T, cfg room.Config, objects ...string) (*fixture, *room.Rooms) {
	t.Helper()
	files := worldFiles(t, worldText(startAt, "[0]"))
	f := newFixtureFS(t, Config{Path: "w.world.json#start"}, files)
	if cfg.OnError == nil {
		cfg.OnError = func(err error) { t.Error(err) }
	}
	d := room.Install(f.e, cfg)
	f.update()
	f.open(rowText(objects...))
	f.settleRooms()
	return f, d
}

func (f *fixture) updates(n int) {
	f.t.Helper()
	for range n {
		f.update()
	}
}

func TestPlayLeavesTheRoom(t *testing.T) {
	var log []string
	f, d := playFixture(t, room.Config{
		OnEnter:  func(ev room.Entered) { log = append(log, "enter "+ev.To) },
		OnUnload: func(r *game.Room) { log = append(log, "unload "+r.ID()) },
	}, heroObject(56, 16), worldObject("rock", "actors", 8, 8, 0))
	w := f.e.World()
	f.s.Select("hero")
	entities, rooms := countEntities(w), len(f.e.Rooms())
	cam := *f.e.Camera()

	for range 2 {
		log = nil
		f.s.Play()
		for i := range 8 {
			f.update()
			if n := heroes(w); n < 1 || i > 4 && n != 1 {
				t.Fatalf("tick %d: %d heroes", i, n)
			}
		}
		if d.Room() != "start" || len(d.Loaded()) != 2 || len(f.e.Rooms()) != 3 {
			t.Fatalf("room %q, %d of the director's, %d in the engine", d.Room(), len(d.Loaded()), len(f.e.Rooms()))
		}
		hero, _ := f.s.Entity("hero")
		if f.pos("hero") != (gfx.Vec2{X: -8, Y: 16}) || !w.IsAlive(hero) {
			t.Fatalf("hero at %v", f.pos("hero"))
		}
		ecs.GetComp[gfx.Transform](w, hero).Pos.X = 10
		f.updates(3)
		if d.Room() != "loft" || strings.Join(log, ",") != "enter start,enter loft" {
			t.Fatalf("room %q, log %v", d.Room(), log)
		}

		f.s.Stop()
		if d.Room() != "" || d.Current() != nil || f.pos("hero") != (gfx.Vec2{X: -8, Y: 16}) {
			t.Fatalf("after Stop: room %q, hero at %v", d.Room(), f.pos("hero"))
		}
		if n := layers(f); n < 2 {
			t.Errorf("%d map layers right after Stop: the view goes blank", n)
		}
		f.updates(2)
		f.settleRooms()
		f.update()
		if n := countEntities(w); n != entities || len(f.e.Rooms()) != rooms {
			t.Errorf("after Stop: %d entities and %d rooms, want %d and %d", n, len(f.e.Rooms()), entities, rooms)
		}
		if c := f.e.Camera(); c.Pos != cam.Pos || c.Zoom != cam.Zoom || f.e.Held() {
			t.Errorf("after Stop: camera %v at %v, held %v", c.Pos, c.Zoom, f.e.Held())
		}
		if got := f.s.Selected(); len(got) != 1 || got[0] != "hero" {
			t.Errorf("selection %v", got)
		}
	}
}

// TestPlayStopAtEveryTick: Stop works in every moment of the start.
func TestPlayStopAtEveryTick(t *testing.T) {
	f, _ := playFixture(t, room.Config{}, heroObject(56, 16))
	w := f.e.World()
	entities, rooms := countEntities(w), len(f.e.Rooms())
	for n := range 10 {
		f.s.Play()
		f.updates(n)
		f.s.Stop()
		f.updates(2)
		f.settleRooms()
		f.update()
		if got := countEntities(w); got != entities || len(f.e.Rooms()) != rooms || f.e.Held() {
			t.Fatalf("Stop after %d ticks: %d entities, %d rooms, want %d and %d; held %v", n, got, len(f.e.Rooms()), entities, rooms, f.e.Held())
		}
	}
}

func TestPlayEditsWhilePlaying(t *testing.T) {
	f, _ := playFixture(t, room.Config{}, heroObject(56, 16), worldObject("rock", "actors", 8, 8, 0), worldObject("coin", "actors", 24, 8, 0))
	w := f.e.World()
	f.s.Play()
	f.updates(5)
	coin, _ := f.s.Entity("coin")
	w.DeleteEntity(coin)
	text := rowText(heroObject(56, 16), worldObject("rock", "actors", 16, 8, 0), worldObject("coin", "actors", 40, 8, 0), worldObject("new", "actors", 32, 8, 0))
	for range 2 {
		f.apply(text)
		f.updates(2)
	}
	if f.pos("rock") != (gfx.Vec2{X: -48, Y: 8}) || f.pos("new") != (gfx.Vec2{X: -32, Y: 8}) {
		t.Errorf("rock at %v, new at %v", f.pos("rock"), f.pos("new"))
	}
	if _, ok := f.s.Entity("coin"); ok {
		t.Error("an edit brought the picked up coin back")
	}
	f.s.Stop()
	f.updates(2)
	if f.pos("coin") != (gfx.Vec2{X: -24, Y: 8}) || f.pos("rock") != (gfx.Vec2{X: -48, Y: 8}) {
		t.Errorf("after Stop: coin at %v, rock at %v", f.pos("coin"), f.pos("rock"))
	}
}

// TestPlayKeepsTheRoom: with NoExits Play runs the session's own objects.
func TestPlayKeepsTheRoom(t *testing.T) {
	f, d := playFixture(t, room.Config{NoExits: true}, heroObject(56, 16))
	before, _ := f.s.Entity("hero")
	f.s.Play()
	f.updates(5)
	if after, _ := f.s.Entity("hero"); after != before || d.Current() != nil {
		t.Errorf("hero %v became %v, director in %q", before, after, d.Room())
	}
}

// TestPlayFetchesTheHero: Play of a room the hero is not placed in takes it
// from the default room of the open world, and Stop leaves nothing of it.
func TestPlayFetchesTheHero(t *testing.T) {
	spawn := `{"id":"door","components":{"Transform":{"Pos":{"X":4,"Y":20}},"SpawnPoint":{"Name":"door"}}}`
	inLoft := func(text string, objects ...string) string {
		lamp := worldObject("lamp", "back", 4, 4, 0)
		return strings.Replace(text, lamp, strings.Join(append(objects, lamp), ","), 1)
	}
	tests := []struct {
		name, text string
		at         gfx.Vec2
	}{
		{"default room, onto the spawn point", inLoft(rowText(heroObject(56, 16)), spawn), gfx.Vec2{X: 4, Y: 20}},
		{"default room, into the middle", rowText(heroObject(56, 16)), gfx.Vec2{X: 16, Y: 16}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			files := worldFiles(t, worldText(startAt, "[0]"))
			f := newFixtureFS(t, Config{Path: "w.world.json#loft"}, files)
			d := room.Install(f.e, room.Config{OnError: func(err error) { t.Error(err) }})
			f.update()
			f.open(tc.text)
			f.settleRooms()
			w := f.e.World()
			entities, rooms := countEntities(w), len(f.e.Rooms())
			for n := range 12 {
				f.s.Play()
				for i := range n {
					f.update()
					if layers(f) == 0 || f.e.Post().Fade != 0 {
						t.Fatalf("tick %d of Play shows no room", i)
					}
				}
				if n == 11 {
					checkHero(t, f, d, tc.at)
				}
				f.s.Stop()
				f.updates(2)
				f.settleRooms()
				f.update()
				if got := countEntities(w); got != entities || len(f.e.Rooms()) != rooms || heroes(w) != 0 || f.e.Held() {
					t.Fatalf("Stop after %d ticks: %d entities, %d rooms, %d heroes, want %d, %d and 0; held %v",
						n, got, len(f.e.Rooms()), heroes(w), entities, rooms, f.e.Held())
				}
			}
		})
	}
}

// checkHero checks that Play runs in loft with one hero at at, which the
// camera follows.
func checkHero(t *testing.T, f *fixture, d *room.Rooms, at gfx.Vec2) {
	t.Helper()
	w := f.e.World()
	if d.Room() != "loft" || heroes(w) != 1 {
		t.Fatalf("room %q, %d heroes", d.Room(), heroes(w))
	}
	for _, c := range ecs.NewView2[gfx.Transform, room.Traveler](w).Each() {
		if tr, _ := c.Unpack(); tr.Pos != at {
			t.Errorf("hero at %v, want %v", tr.Pos, at)
		}
	}
	rig := f.e.CameraRig()
	if rig.Bounds != d.Current().Bounds() {
		t.Errorf("camera bounds %v", rig.Bounds)
	}
	for _, c := range ecs.NewView2[gfx.Transform, camera.Target](w).Each() {
		tr, _ := c.Unpack()
		tr.Pos.X++
	}
	before := f.e.Camera().Pos
	rig.Bounds, rig.Reach = gfx.Rect{}, gfx.Rect{}
	f.update()
	if got := f.e.Camera().Pos; got == before {
		t.Errorf("the camera stays at %v while the hero moves", got)
	}
}

// TestPlayRoomWithoutHero: a room the hero is not placed in plays without a
// report.
func TestPlayRoomWithoutHero(t *testing.T) {
	f, d := playFixture(t, room.Config{}, worldObject("rock", "actors", 8, 8, 0))
	f.s.Play()
	f.updates(150)
	if d.Room() != "start" {
		t.Errorf("room %q", d.Room())
	}
}

// TestPlayRoomWithWarnings: a room the game cannot load, because a drawn
// object has no layer, plays the session's own objects without an error.
func TestPlayRoomWithWarnings(t *testing.T) {
	f, d := playFixture(t, room.Config{}, heroObject(56, 16), worldObject("stray", "", 8, 8, 0))
	f.s.Play()
	f.updates(5)
	if n := heroes(f.e.World()); d.Current() != nil || n != 1 {
		t.Errorf("director in %q, %d heroes", d.Room(), n)
	}
}

func heroes(w *ecs.World) (n int) {
	for range ecs.NewView1[room.Traveler](w).Each() {
		n++
	}
	return n
}

// layers counts the spawned map layers of all rooms.
func layers(f *fixture) (n int) {
	for _, r := range f.e.Rooms() {
		n += len(r.Map().Layers)
	}
	return n
}

// TestPlayWaitsForPrefabs: Play right after Open, before the prefabs of the
// room are loaded, starts once they are, as a later Play does.
func TestPlayWaitsForPrefabs(t *testing.T) {
	hero := `{"id":"hero","layer":"actors","prefab":"hero.prefab.json","components":{"Transform":{"Pos":{"X":56,"Y":16}}}}`
	files := worldFiles(t, rowText(hero))
	files["hero.prefab.json"] = &fstest.MapFile{Data: []byte(`{"objects":[{"id":"hero","components":{"Transform":{},"RoomTraveler":{}}}]}`)}
	f := newFixtureFS(t, Config{Path: "w.world.json#start"}, files)
	d := room.Install(f.e, room.Config{OnError: func(err error) { t.Error(err) }})
	f.open(rowText(hero))
	if !f.s.Pending() {
		t.Fatal("the document does not wait for its prefab")
	}
	// Stop before the prefabs are there leaves an ordinary edit mode.
	f.s.Play()
	f.s.Stop()
	f.s.Play()
	if !f.s.Playing() {
		t.Fatal("not playing")
	}
	f.updates(10)
	if d.Room() != "start" || heroes(f.e.World()) != 1 || f.pos("hero") != (gfx.Vec2{X: -8, Y: 16}) {
		t.Fatalf("room %q, %d heroes, pending %v", d.Room(), heroes(f.e.World()), f.s.Pending())
	}
	f.s.Stop()
	f.updates(2)
	f.settleRooms()
	if d.Room() != "" || heroes(f.e.World()) != 1 || f.pos("hero") != (gfx.Vec2{X: -8, Y: 16}) {
		t.Fatalf("after Stop: room %q, %d heroes", d.Room(), heroes(f.e.World()))
	}
}

// TestPlayForgetsWhatRoomsRemember: a coin taken in Play is gone for the rest
// of it, and there again in the next one.
func TestPlayForgetsWhatRoomsRemember(t *testing.T) {
	coin := strings.Replace(worldObject("coin", "actors", 24, 8, 0), `"components":{`, `"components":{"Remember":{},`, 1)
	f, d := playFixture(t, room.Config{}, heroObject(56, 16), coin)
	has := func() bool { return objectOf(d, "coin") != (ecs.Entity{}) }
	for i := range 2 {
		f.s.Play()
		f.updates(5)
		if !has() {
			t.Fatalf("Play %d: no coin", i)
		}
		f.e.World().DeleteEntity(objectOf(d, "coin"))
		d.GoTo("start", "", room.With("cut"))
		f.updates(8)
		if d.Busy() || d.Room() != "start" || has() {
			t.Fatalf("Play %d: busy %v in %q, coin %v", i, d.Busy(), d.Room(), has())
		}
		f.s.Stop()
		f.settleRooms()
	}
}

// objectOf returns the living object id of the director's current room.
func objectOf(d *room.Rooms, id string) ecs.Entity {
	for _, o := range d.Current().Objects() {
		if o.ID == id && d.Of(o.Entity) != nil {
			return o.Entity
		}
	}
	return ecs.Entity{}
}
