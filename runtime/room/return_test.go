package room

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/hierarchy"
	"github.com/weakpixel/engine/runtime/tilemap"
)

const returnKey = "h/h.world.json"

// returnFiles is heroRoom's package with two rooms side by side: hall with a
// placed hero (an instance of the prefab with its sword), a lamp that hangs
// on it, and a barrel; yard with nothing. Both have a spawn "door".
func returnFiles(t *testing.T) fstest.MapFS {
	files := heroRoom(t)
	files[returnKey] = worldDoc(`[{"id":"actors","kind":"objects"}]`, "hall",
		worldRoom("hall", 0, 0, 64, 64,
			`{"id":"lamp","layer":"actors","components":{"Transform":{},"Sprite":{"ID":"h/hero.png"},"Parent":{"Entity":"hero","Local":{"Pos":{"X":2}}}}}`,
			spawnDoc(1, 1, "door"),
			`{"id":"hero","layer":"actors","runtime/prefab":"h/hero.prefab.json"}`,
			`{"id":"barrel","components":{`+transform(9, 9)+`}}`),
		worldRoom("yard", 64, 0, 64, 64, spawnDoc(2, 2, "door")))
	return files
}

// startReturn enters hall. The env's own hero is no traveler here, so the
// placed one is the only one.
func startReturn(t *testing.T, files fstest.MapFS) *env {
	t.Helper()
	en := newEnvFiles(t, Config{}, files)
	en.e.World().DeleteEntity(en.hero)
	if !en.rooms.Start(returnKey, "hall", "door") {
		t.Fatal("Start returned false")
	}
	en.idle(t)
	return en
}

func (en *env) goTo(t *testing.T, id string) {
	t.Helper()
	if !en.rooms.GoTo(id, "door", Seconds(0, 0)) {
		t.Fatalf("GoTo %q refused", id)
	}
	en.idle(t)
	for _, err := range en.errs {
		t.Error(err)
	}
	en.errs = nil
}

// object returns the entity of the current room's object id.
func (en *env) object(id string) (ecs.Entity, bool) {
	for _, o := range en.rooms.Current().Objects() {
		if o.ID == id {
			return o.Entity, true
		}
	}
	return ecs.Entity{}, false
}

func (en *env) mustObject(t *testing.T, id string) ecs.Entity {
	t.Helper()
	e, ok := en.object(id)
	if !ok {
		t.Fatalf("room %q has no object %q", en.rooms.Room(), id)
	}
	return e
}

func countParents(w *ecs.World, of ecs.Entity) int {
	n := 0
	for _, c := range ecs.NewView1[hierarchy.Parent](w).Each() {
		if c.Entity == of {
			n++
		}
	}
	return n
}

// TestReturnKeepsOneTraveler: a hero placed in a room, with what hangs on
// it, is not spawned again when the game comes back to the room or loads the
// room it is in again. Everything else in the room is fresh.
func TestReturnKeepsOneTraveler(t *testing.T) {
	en := startReturn(t, returnFiles(t))
	w := en.e.World()
	hero, barrel := en.mustObject(t, "hero"), en.mustObject(t, "barrel")
	check := func(when string) {
		t.Helper()
		if n := count(en.rooms.travelers); n != 1 || !w.IsAlive(hero) {
			t.Errorf("%s: %d travelers, hero alive %v; want the one hero", when, n, w.IsAlive(hero))
		}
		if n := countParents(w, hero); n != 2 {
			t.Errorf("%s: %d entities hang on the hero, want the sword and the lamp", when, n)
		}
	}
	check("at the start")
	en.goTo(t, "yard")
	check("in the yard")
	for i := range 2 {
		en.goTo(t, "hall")
		check(fmt.Sprintf("back in the hall, visit %d", i+2))
		if b := en.mustObject(t, "barrel"); b == barrel {
			t.Error("the barrel is the old one, want a fresh one")
		}
		en.goTo(t, "yard")
	}
	en.goTo(t, "hall")
	en.goTo(t, "hall")
	check("after loading the hall from the hall")
}

// TestReturnAfterTravelerDied: a dead hero is spawned again with its room.
func TestReturnAfterTravelerDied(t *testing.T) {
	en := startReturn(t, returnFiles(t))
	hero := en.mustObject(t, "hero")
	en.goTo(t, "yard")
	en.e.World().DeleteEntity(hero)
	en.update(t, 1)
	en.goTo(t, "hall")
	if next := en.mustObject(t, "hero"); next == hero || count(en.rooms.travelers) != 1 {
		t.Errorf("hero %v, %d travelers; want one new hero", next, count(en.rooms.travelers))
	}
}

// TestReturnResolvesReferences: an object of the room that refers to the
// hero gets the living one.
func TestReturnResolvesReferences(t *testing.T) {
	files := returnFiles(t)
	// The banner refers to the hero, but is detached before the hero leaves.
	doc := string(files[returnKey].Data)
	files[returnKey] = &fstest.MapFile{Data: []byte(strings.Replace(doc, `{"id":"barrel",`,
		`{"id":"banner","components":{"Transform":{},"Parent":{"Entity":"hero/sword"}}},{"id":"barrel",`, 1))}
	en := startReturn(t, files)
	w := en.e.World()
	sword := en.mustObject(t, "hero/sword")
	ecs.RemoveComp[hierarchy.Parent](w, en.mustObject(t, "banner"))
	en.goTo(t, "yard")
	en.goTo(t, "hall")
	if p := ecs.GetComp[hierarchy.Parent](w, en.mustObject(t, "banner")); p.Entity != sword {
		t.Errorf("banner hangs on %v, want the living sword %v", p.Entity, sword)
	}
}

// TestReturnWithoutIDs: records without an id are told apart by their place
// and text.
func TestReturnWithoutIDs(t *testing.T) {
	files := returnFiles(t)
	hero := `{"components":{` + transform(3, 3) + `,"RoomTraveler":{}}}`
	files[returnKey] = worldDoc(`[{"id":"actors","kind":"objects"}]`, "hall",
		worldRoom("hall", 0, 0, 64, 64, spawnDoc(1, 1, "door"), hero, `{"components":{`+transform(9, 9)+`}}`),
		worldRoom("yard", 64, 0, 64, 64, spawnDoc(2, 2, "door")))
	en := startReturn(t, files)
	en.goTo(t, "yard")
	en.goTo(t, "hall")
	if n, objs := count(en.rooms.travelers), len(en.rooms.Current().Objects()); n != 1 || objs != 2 {
		t.Errorf("%d travelers and %d objects, want 1 and 2", n, objs)
	}
}

// TestCarriedArtSurvivesTwoRooms: what hangs on the hero keeps its art also
// in the room after the next, when no room it was an object of is loaded.
func TestCarriedArtSurvivesTwoRooms(t *testing.T) {
	files := returnFiles(t)
	files["h/lamp.png"] = files["h/hero.png"]
	files[returnKey] = &fstest.MapFile{Data: []byte(strings.Replace(string(files[returnKey].Data), "h/hero.png", "h/lamp.png", 1))}
	en := startReturn(t, files)
	w, sprites := en.e.World(), en.e.Stores().Sprites()
	art := ecs.GetComp[gfx.Sprite](w, en.mustObject(t, "lamp")).ID
	en.tickUntil(t, "the lamp's art to load", func() bool { return sprites.Ready(art) })
	for _, id := range []string{"yard", "hall", "yard"} {
		en.goTo(t, id)
		en.update(t, 2)
		if !sprites.Ready(art) {
			t.Fatalf("the lamp's art is gone in %s", id)
		}
	}
}

// TestSpawnOfTheCurrentRoom: with a second room loaded, a spawn point is
// the current room's; one made by code is found when the room has none.
func TestSpawnOfTheCurrentRoom(t *testing.T) {
	en := startReturn(t, returnFiles(t))
	en.goTo(t, "yard")
	hall, err := en.e.LoadRoom(returnKey, "hall", tilemap.SpawnOptions{KeepCamera: true})
	if err != nil {
		t.Fatal(err)
	}
	en.tickUntil(t, "the hall to spawn", hall.Spawned)
	if p, ok := en.rooms.findSpawn("door"); !ok || p != (gfx.Vec2{X: 66, Y: 2}) {
		t.Errorf("door at %v, want the yard's (66, 2)", p)
	}
	ecs.NewEntity2(en.e.World(), gfx.Transform{Pos: gfx.Vec2{X: 70, Y: 7}}, Spawn{Name: "made"})
	if p, ok := en.rooms.findSpawn("made"); !ok || p != (gfx.Vec2{X: 70, Y: 7}) {
		t.Errorf("made at %v, %v", p, ok)
	}
	if en.e.CameraRig().Bounds != en.rooms.Current().Bounds() {
		t.Errorf("camera bounds %v, want the yard's", en.e.CameraRig().Bounds)
	}
}
