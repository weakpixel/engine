package editor

import (
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
)

// TestStopClosesScenes: a scene the game opened during Play does not stay
// open over the document, and the next Play runs the game below it again.
func TestStopClosesScenes(t *testing.T) {
	f := newFixture(t, Config{})
	w := f.e.World()
	title := game.NewScene("title", game.SceneOptions{Layer: 1000})
	title.OnEnter(func(e *game.Engine, s *game.Scene) {
		s.Own(ecs.NewEntity1(e.World(), gfx.Transform{}))
	})
	// The title freezes the root, so this pushes once per Play.
	f.e.AddSystem(game.StageInput, "open title", func(ctx *game.Context) { ctx.Engine.Push(title) })
	f.update()
	entities := countEntities(w)
	for range 2 {
		f.s.Play()
		f.updates(4)
		if f.e.Top() != title {
			t.Fatalf("in Play the top scene is %q", f.e.Top().Name())
		}
		f.s.Stop()
		if f.e.Top() != f.e.Root() {
			t.Fatalf("after Stop the top scene is %q", f.e.Top().Name())
		}
		f.updates(2)
		if n := countEntities(w); n != entities {
			t.Errorf("after Stop: %d entities, want %d", n, entities)
		}
	}
}
