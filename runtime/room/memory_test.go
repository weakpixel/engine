package room

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
)

const (
	mineKey  = "mine/mine.world.json"
	otherKey = "other/other.world.json"
)

// mineFiles is a world of the rooms a (at 1000, 0) and b with closed borders,
// and another world. In a are the coin and the crate, which the room
// remembers, a rock, which it does not, a sign that refers to the coin, and a
// gem, an instance of a prefab with a part. b is beside a.
func mineFiles(borders string) fstest.MapFS {
	object := func(id, comps string) string {
		return `{"id":"` + id + `","layer":"actors","components":{` + comps + `}}`
	}
	mine := worldDoc(`[{"id":"back","kind":"objects"},{"id":"actors","kind":"objects"}]`, "a",
		worldRoom("a", 1000, 0, 64, 64, spawnDoc(0, 0, "door"),
			object("coin", transform(10, 10)+`,"Remember":{}`),
			object("crate", transform(20, 20)+`,"Sprite":{"Layer":3},"Remember":{"Components":["Transform","Sprite"]}`),
			object("rock", transform(30, 30)),
			object("sign", transform(0, 0)+`,"Parent":{"Entity":"coin"}`),
			`{"id":"gem","prefab":"mine/gem.prefab.json","layer":"actors"}`),
		worldRoom("b", 1064, 0, 64, 64, spawnDoc(8, 8, "door")))
	mine.Data = []byte(strings.Replace(string(mine.Data), `"tileSize"`, `"borders":"`+borders+`","tileSize"`, 1))
	return fstest.MapFS{
		mineKey:  mine,
		otherKey: worldDoc(`[{"id":"actors","kind":"objects"}]`, "x", worldRoom("x", 0, 0, 64, 64, spawnDoc(0, 0, "door"))),
		"mine/gem.prefab.json": {Data: []byte(`{"objects":[
			{"id":"self","components":{` + transform(0, 0) + `,"Remember":{}}},
			{"id":"glow","components":{` + transform(0, 0) + `,"Parent":{"Entity":"self"}}}]}`)},
	}
}

func startMine(t *testing.T, borders string) *env {
	t.Helper()
	en := newEnvFiles(t, Config{}, mineFiles(borders))
	en.rooms.Start(mineKey, "a", "door")
	en.idle(t)
	return en
}

// find returns the living object id of the current room.
func (en *env) find(id string) (ecs.Entity, bool) {
	for _, o := range en.rooms.Current().Objects() {
		if o.ID == id && en.e.World().IsAlive(o.Entity) {
			return o.Entity, true
		}
	}
	return ecs.Entity{}, false
}

func (en *env) kill(t *testing.T, ids ...string) {
	t.Helper()
	for _, id := range ids {
		o, ok := en.find(id)
		if !ok {
			t.Fatalf("no object %s", id)
		}
		en.e.World().DeleteEntity(o)
	}
}

func (en *env) visit(t *testing.T, id string, opts ...Option) {
	t.Helper()
	if !en.rooms.GoTo(id, "door", append(opts, With("cut"))...) {
		t.Fatalf("GoTo %s refused", id)
	}
	en.idle(t)
	for _, err := range en.errs {
		t.Fatal(err)
	}
}

// expect checks which objects of the current room live.
func (en *env) expect(t *testing.T, want string) {
	t.Helper()
	var got []string
	for _, id := range []string{"coin", "crate", "rock", "gem", "gem/glow"} {
		if _, ok := en.find(id); ok {
			got = append(got, id)
		}
	}
	if s := strings.Join(got, " "); s != want {
		t.Errorf("objects %q, want %q", s, want)
	}
}

const everything = "coin crate rock gem gem/glow"

// TestRememberDeleted: what was deleted stays away, by every way back into
// the room, and an object without Remember comes back.
func TestRememberDeleted(t *testing.T) {
	ways := map[string]func(t *testing.T, en *env){
		"another room":  func(t *testing.T, en *env) { en.visit(t, "b"); en.visit(t, "a") },
		"the same room": func(t *testing.T, en *env) { en.visit(t, "a") },
		"another world": func(t *testing.T, en *env) { en.visit(t, "", InWorld(otherKey)); en.visit(t, "a", InWorld(mineKey)) },
		"save file": func(t *testing.T, en *env) {
			data, err := en.rooms.Memory()
			if err != nil {
				t.Fatal(err)
			}
			en.rooms.Forget()
			if err := en.rooms.SetMemory(data); err != nil {
				t.Fatal(err)
			}
			en.visit(t, "b")
			en.visit(t, "a")
		},
	}
	for name, way := range ways {
		t.Run(name, func(t *testing.T) {
			en := startMine(t, "closed")
			en.kill(t, "coin", "rock", "gem")
			way(t, en)
			en.expect(t, "crate rock")
			// What hangs on a deleted object goes, as when it was deleted.
			en.update(t, 1)
			if _, ok := en.find("sign"); ok {
				t.Error("the sign is there without the coin")
			}
			way(t, en) // a second visit changes nothing
			en.expect(t, "crate rock")
		})
	}
}

// TestRememberComponents: named components come back as they were, with the
// place relative to the room and the layer of the file.
func TestRememberComponents(t *testing.T) {
	en := startMine(t, "closed")
	w := en.e.World()
	crate, _ := en.find("crate")
	ecs.GetComp[gfx.Transform](w, crate).Pos = gfx.Vec2{X: 1040, Y: 50}
	ecs.GetComp[gfx.Sprite](w, crate).FlipX = true
	rock, _ := en.find("rock")
	ecs.GetComp[gfx.Transform](w, rock).Pos = gfx.Vec2{X: 1040, Y: 50}
	for range 2 {
		en.visit(t, "b")
		en.visit(t, "a")
		crate, _ = en.find("crate")
		if p := ecs.GetComp[gfx.Transform](w, crate).Pos; p != (gfx.Vec2{X: 1040, Y: 50}) {
			t.Errorf("crate at %v", p)
		}
		if s := ecs.GetComp[gfx.Sprite](w, crate); !s.FlipX || s.Layer != 103 {
			t.Errorf("crate mirrored %v on layer %d, want true on 103", s.FlipX, s.Layer)
		}
		rock, _ = en.find("rock")
		if p := ecs.GetComp[gfx.Transform](w, rock).Pos; p != (gfx.Vec2{X: 1030, Y: 30}) {
			t.Errorf("rock at %v, want its place in the file", p)
		}
	}
}

func TestForget(t *testing.T) {
	for name, forget := range map[string]func(t *testing.T, en *env){
		"Forget here":      func(t *testing.T, en *env) { en.rooms.Forget(); en.visit(t, "b") },
		"Forget elsewhere": func(t *testing.T, en *env) { en.visit(t, "b"); en.rooms.Forget() },
		"ForgetRoom":       func(t *testing.T, en *env) { en.visit(t, "b"); en.rooms.ForgetRoom("a") },
		"RestartWorld": func(t *testing.T, en *env) {
			en.visit(t, "b")
			en.visit(t, "a")
			en.rooms.RestartWorld("b", "door")
			en.idle(t)
		},
	} {
		t.Run(name, func(t *testing.T) {
			en := startMine(t, "closed")
			en.kill(t, "coin", "gem")
			forget(t, en)
			en.visit(t, "a")
			en.expect(t, everything)
			// The room remembers again from here on.
			en.kill(t, "coin")
			en.visit(t, "b")
			en.visit(t, "a")
			en.expect(t, "crate rock gem gem/glow")
		})
	}
	t.Run("another room", func(t *testing.T) {
		en := startMine(t, "closed")
		en.kill(t, "coin")
		en.visit(t, "b")
		en.rooms.ForgetRoom("b")
		en.visit(t, "a")
		en.expect(t, "crate rock gem gem/glow")
	})
	t.Run("restart in the room", func(t *testing.T) {
		en := startMine(t, "closed")
		en.kill(t, "coin")
		en.rooms.RestartWorld("a", "door")
		en.idle(t)
		en.expect(t, everything)
	})
}

// TestFailedLoadKeepsMemory: the hero stays in the room when the next one
// does not load, and the room still saves what happens then.
func TestFailedLoadKeepsMemory(t *testing.T) {
	en := startMine(t, "closed")
	en.rooms.GoTo("nowhere", "door")
	en.idle(t)
	if len(en.errs) == 0 {
		t.Fatal("no error for an unknown room")
	}
	en.errs = nil
	en.kill(t, "coin")
	en.visit(t, "b")
	en.visit(t, "a")
	en.expect(t, "crate rock gem gem/glow")
}

// TestRememberOpenBorders: a room that unloads because the hero is far away
// remembers, and one that only reloads beside the hero does too.
func TestRememberOpenBorders(t *testing.T) {
	files := stripFiles()
	files[stripKey].Data = []byte(strings.Replace(string(files[stripKey].Data),
		`{"id":"barrel","components":{`, `{"id":"barrel","components":{"Remember":{},`, 1))
	s := newScrollEnv(t, files, nil)
	s.rooms.Start(stripKey, "b", "door")
	s.idle(t)
	s.kill(t, "barrel")
	s.walkBy(t, 570, nil)
	s.update(t, 5)
	if strings.Contains(s.loaded(), "b") {
		t.Fatalf("b is still loaded: %s", s.loaded())
	}
	s.walkBy(t, 192, nil)
	s.update(t, 5)
	if s.rooms.Room() != "b" {
		t.Fatalf("in room %s", s.rooms.Room())
	}
	if _, ok := s.find("barrel"); ok {
		t.Error("the barrel is back")
	}
}

// TestRememberMistakes: a Remember that cannot work is reported once.
func TestRememberMistakes(t *testing.T) {
	files := fstest.MapFS{mineKey: worldDoc(`[{"id":"actors","kind":"objects"}]`, "a",
		worldRoom("a", 0, 0, 64, 64, spawnDoc(0, 0, "door"),
			`{"components":{`+transform(0, 0)+`,"Remember":{}}}`,
			`{"id":"box","components":{`+transform(0, 0)+`,"Remember":{"Components":["Nope"]}}}`,
			`{"id":"gem","prefab":"mine/gem.prefab.json","layer":"actors"}`),
		worldRoom("b", 64, 0, 64, 64, spawnDoc(0, 0, "door"))),
		"mine/gem.prefab.json": {Data: []byte(`{"objects":[{"id":"self","components":{` + transform(0, 0) + `}},
			{"id":"glow","components":{` + transform(0, 0) + `,"Parent":{"Entity":"self"},"Remember":{}}}]}`)}}
	en := newEnvFiles(t, Config{}, files)
	en.rooms.Start(mineKey, "a", "door")
	en.idle(t)
	en.rooms.GoTo("b", "door")
	en.idle(t)
	var got []string
	for _, err := range en.errs {
		got = append(got, err.Error())
	}
	text := strings.Join(got, "\n")
	for _, want := range []string{
		"an object with Remember needs an id",
		"object gem/glow: Remember works on the root of a prefab",
		"object box: remember Nope: unknown component",
	} {
		if strings.Count(text, want) != 1 {
			t.Errorf("want one error %q in:\n%s", want, text)
		}
	}
	if err := en.rooms.SetMemory([]byte("[]")); err == nil || !strings.Contains(err.Error(), "room: SetMemory") {
		t.Errorf("SetMemory: %v", err)
	}
}
