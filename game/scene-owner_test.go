package game

import (
	"slices"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/tilemap"
)

// spawnRunner spawns one entity with ctx.Spawn in its Init.
type spawnRunner struct{}

func (spawnRunner) Init(ctx *Context) { ctx.Spawn(gfx.Transform{}) }
func (spawnRunner) Run(*Context)      {}

func TestSceneOf(t *testing.T) {
	fsys := mapFiles(t)
	e := newCameraEngine(t, Config{FS: fsys, InlineAssets: true})
	rootDoc, err := e.LoadDocument("root.json", []byte(visualDoc))
	if err != nil {
		t.Fatal(err)
	}
	loose := ecs.NewEntity1(e.World(), gfx.Transform{})

	s := NewScene("s", SceneOptions{})
	s.AddRunner(StageSimulate, "spawn", spawnRunner{})
	var room, other *Room
	var owned ecs.Entity
	s.OnEnter(func(*Engine, *Scene) {
		var err error
		if room, err = s.LoadRoom("m.world.json", "m2", tilemap.SpawnOptions{}); err != nil {
			t.Fatal(err)
		}
		if other, err = s.LoadRoom("m.world.json", "m", tilemap.SpawnOptions{}); err != nil {
			t.Fatal(err)
		}
		owned = ecs.NewEntity1(e.World(), gfx.Transform{})
		s.Own(owned)
	})
	if got := e.SceneOf(loose); got != e.Root() {
		t.Fatalf("before any scene: SceneOf = %v, want the root", got)
	}
	e.Push(s)
	update(t, e, 1)
	tickUntil(t, e, func() bool { return room.Spawned() && other.Spawned() }, func() {})

	check := func(what string, en ecs.Entity, want *Scene) {
		t.Helper()
		if got := e.SceneOf(en); got != want {
			t.Errorf("SceneOf(%s) = %s, want %s", what, got.Name(), want.Name())
		}
	}
	check("a root room object", rootDoc.Objects()[0].Entity, e.Root())
	check("an unowned entity", loose, e.Root())
	check("a scene room object", room.Objects()[0].Entity, s)
	if len(other.Map().Layers) == 0 {
		t.Fatal("the room spawned no layers")
	}
	check("a scene map layer", other.Map().Layers[0], s)
	check("an owned entity", owned, s)
	check("the zero entity", ecs.Entity{}, e.Root())
	spawned := 0
	for en := range e.owners {
		if e.World().IsAlive(en) && !isRoomEntity(en, room, other) && en != owned {
			spawned++
		}
	}
	if spawned != 1 {
		t.Errorf("%d ctx.Spawn entities recorded for the scene, want 1", spawned)
	}

	// A room unloaded before the pop forgets its entities.
	obj := room.Objects()[0].Entity
	e.UnloadRoom(room)
	if _, ok := e.owners[obj]; ok {
		t.Error("an unloaded scene room is still recorded")
	}

	e.Pop()
	update(t, e, 1)
	if len(e.owners) != 0 {
		t.Fatalf("after the pop %d entities are still recorded", len(e.owners))
	}
	// A popped scene records nothing.
	s.Own(loose)
	check("an entity owned by a popped scene", loose, e.Root())
}

func isRoomEntity(en ecs.Entity, rooms ...*Room) bool {
	for _, l := range rooms {
		for _, o := range l.Objects() {
			if o.Entity == en {
				return true
			}
		}
		if slices.Contains(l.Map().Layers, en) {
			return true
		}
	}
	return false
}

func TestSceneOfNoAllocs(t *testing.T) {
	e := newCameraEngine(t, Config{})
	en := ecs.NewEntity1(e.World(), gfx.Transform{})
	s := NewScene("s", SceneOptions{})
	e.Push(s)
	update(t, e, 1)
	s.Own(en)
	if n := testing.AllocsPerRun(100, func() { _ = e.SceneOf(en) }); n != 0 {
		t.Fatalf("SceneOf: %v allocs/op", n)
	}
}
