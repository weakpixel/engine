package game

import (
	"slices"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/hierarchy"
)

// TestWorldObjects: what a scene spawns while a world is current goes with
// that world, children included; what was there before, what Go code creates
// itself and what another scene spawns stays.
func TestWorldObjects(t *testing.T) {
	for _, tt := range []struct {
		name string
		push bool
	}{{"root", false}, {"pushed scene", true}} {
		t.Run(tt.name, func(t *testing.T) {
			e := newCameraEngine(t, Config{})
			s, other := e.Root(), NewScene("other", SceneOptions{UpdateBelow: true})
			if tt.push {
				s = NewScene("play", SceneOptions{})
				e.Push(s)
			}
			e.Push(other)
			update(t, e, 1)
			w := e.World()
			spawn := func(s *Scene) ecs.Entity {
				en := ecs.NewEntity1(w, gfx.Transform{})
				s.Own(en)
				return en
			}
			before := spawn(s)
			if old := e.BeginWorld(s); len(old) != 0 {
				t.Fatalf("%d entities before the first world", len(old))
			}
			mine, foreign, loose := spawn(s), spawn(other), ecs.NewEntity1(w, gfx.Transform{})
			child := ecs.NewEntity2(w, gfx.Transform{}, hierarchy.Parent{Entity: mine})
			grandchild := ecs.NewEntity2(w, gfx.Transform{}, hierarchy.Parent{Entity: child})
			dead := spawn(s)
			w.DeleteEntity(dead)
			hero := ecs.NewEntity1(w, gfx.Transform{})
			e.AddWorldObjects(hero)

			old := e.BeginWorld(s)
			next := spawn(s)
			e.DeleteWorldObjects(old)
			for name, en := range map[string]ecs.Entity{"spawned": mine, "child": child, "grandchild": grandchild, "added": hero} {
				if w.IsAlive(en) {
					t.Errorf("%s is alive after its world", name)
				}
			}
			for name, en := range map[string]ecs.Entity{"before the first world": before, "another scene's": foreign, "Go code's": loose, "the next world's": next} {
				if !w.IsAlive(en) {
					t.Errorf("%s is gone", name)
				}
			}
			if old := e.BeginWorld(nil); !slices.Equal(old, []ecs.Entity{next}) {
				t.Errorf("the second world has %v, want %v", old, next)
			}
			e.AddWorldObjects(hero)
			if old := e.BeginWorld(nil); len(old) != 0 {
				t.Errorf("recorded %v without a world", old)
			}
		})
	}
}

// TestWorldObjectsStayFew: a world in which things come and go for hours keeps
// a short record.
func TestWorldObjectsStayFew(t *testing.T) {
	e := newCameraEngine(t, Config{})
	w := e.World()
	e.BeginWorld(e.Root())
	var keep []ecs.Entity
	for range 100 {
		en := ecs.NewEntity1(w, gfx.Transform{})
		e.Root().Own(en)
		keep = append(keep, en)
	}
	longest := 0
	for range 100_000 {
		en := ecs.NewEntity1(w, gfx.Transform{})
		e.Root().Own(en)
		w.DeleteEntity(en)
		longest = max(longest, cap(e.worldObjects.entities))
	}
	if longest > 1000 {
		t.Errorf("the record grew to %d", longest)
	}
	old := e.BeginWorld(nil)
	for _, en := range keep {
		if !slices.Contains(old, en) {
			t.Fatalf("%v is alive and not recorded", en)
		}
	}
	if len(e.Root().owned) != 0 {
		t.Errorf("the root keeps %d entities", len(e.Root().owned))
	}
}

// TestPopTo: it pops what is above the scene when it applies, whatever was
// queued before it.
func TestPopTo(t *testing.T) {
	e := newCameraEngine(t, Config{})
	play, pause, options := NewScene("play", SceneOptions{}), NewScene("pause", SceneOptions{}), NewScene("options", SceneOptions{})
	for _, s := range []*Scene{play, pause, options} {
		e.Push(s)
	}
	update(t, e, 1)
	e.Pop()
	e.PopTo(play)
	update(t, e, 1)
	if e.Top() != play {
		t.Errorf("top is %s, want play", e.Top().Name())
	}
	e.PopTo(pause) // not on the stack
	e.PopTo(play)
	update(t, e, 1)
	if e.Top() != play {
		t.Errorf("top is %s, want play still", e.Top().Name())
	}
	e.PopTo(e.Root())
	update(t, e, 1)
	if e.Top() != e.Root() {
		t.Errorf("top is %s, want the root", e.Top().Name())
	}
}
