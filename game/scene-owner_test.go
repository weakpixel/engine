package game

import (
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/tilemap"
)

// spawnRunner spawns one entity with ctx.Spawn in its Init.
type spawnRunner struct{}

func (spawnRunner) Init(ctx *Context) { ctx.Spawn(gfx.Transform{}) }
func (spawnRunner) Run(*Context)      {}

func TestSceneOf(t *testing.T) {
	fsys := mapFiles(t)
	fsys["lvl.json"] = &fstest.MapFile{Data: []byte(visualDoc)}
	e := newCameraEngine(t, Config{FS: fsys, InlineAssets: true})
	rootLevel, err := e.LoadLevelData("root.json", []byte(visualDoc))
	if err != nil {
		t.Fatal(err)
	}
	loose := ecs.NewEntity1(e.World(), gfx.Transform{})

	s := NewScene("s", SceneOptions{})
	s.AddRunner(StageSimulate, "spawn", spawnRunner{})
	var lvl, mapLvl *Level
	var owned ecs.Entity
	s.OnEnter(func(*Engine, *Scene) {
		var err error
		if lvl, err = s.LoadLevel("lvl.json"); err != nil {
			t.Fatal(err)
		}
		if mapLvl, err = s.LoadMap("m.tmj", tilemap.SpawnOptions{}); err != nil {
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
	tickUntil(t, e, func() bool { return mapLvl.Spawned() }, func() {})

	check := func(what string, en ecs.Entity, want *Scene) {
		t.Helper()
		if got := e.SceneOf(en); got != want {
			t.Errorf("SceneOf(%s) = %s, want %s", what, got.Name(), want.Name())
		}
	}
	check("a root level object", rootLevel.Objects()[0].Entity, e.Root())
	check("an unowned entity", loose, e.Root())
	check("a scene level object", lvl.Objects()[0].Entity, s)
	if len(mapLvl.Maps()) == 0 || len(mapLvl.Maps()[0].Layers) == 0 {
		t.Fatalf("the map level spawned %d maps", len(mapLvl.Maps()))
	}
	check("a scene map layer", mapLvl.Maps()[0].Layers[0], s)
	check("an owned entity", owned, s)
	check("the zero entity", ecs.Entity{}, e.Root())
	spawned := 0
	for en := range e.owners {
		if e.World().IsAlive(en) && !isLevelEntity(en, lvl, mapLvl) && en != owned {
			spawned++
		}
	}
	if spawned != 1 {
		t.Errorf("%d ctx.Spawn entities recorded for the scene, want 1", spawned)
	}

	// A level unloaded before the pop forgets its entities.
	obj := lvl.Objects()[0].Entity
	e.UnloadLevel(lvl)
	if _, ok := e.owners[obj]; ok {
		t.Error("an unloaded scene level is still recorded")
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

func isLevelEntity(en ecs.Entity, levels ...*Level) bool {
	for _, l := range levels {
		for _, o := range l.Objects() {
			if o.Entity == en {
				return true
			}
		}
		for _, m := range l.Maps() {
			for _, x := range m.Layers {
				if x == en {
					return true
				}
			}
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
