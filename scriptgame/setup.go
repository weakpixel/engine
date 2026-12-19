package scriptgame

import (
	"log"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/room"
	"github.com/weakpixel/engine/script"
	"github.com/weakpixel/engine/tilemap"
)

// Setup installs the script runtime on e with cfg, then adds what the
// description names, in the order of the calls: the engine systems
// (physics, collision, rooms, speech), the script systems and behaviors of
// the root, and the scenes with their systems. A scene is pushed by a
// script (scene.Push) or by Go code. It returns the runtime.
//
// Call it once, before e's first Update, after the game's own packages are
// imported (Install reads the registered components). A Go game adds its
// own systems after it.
func (g *Game) Setup(e *game.Engine, cfg script.Config) *script.Runtime {
	rt := script.Install(e, cfg)
	if len(g.mappings) > 0 {
		router := e.Input()
		for i := range max(g.players, 1) {
			for _, name := range g.mappings {
				router.Player(i).Push(name)
			}
		}
	}
	for _, step := range g.steps {
		step(e)
	}
	for _, sd := range g.scenes {
		s := game.NewScene(sd.name, sd.opts)
		for _, step := range sd.steps {
			step(s)
		}
		e.AddScene(s)
	}
	return rt
}

// Start adds the runner that loads the first level the description named.
// The level editor does not call it: the editor opens the level itself.
// A level that cannot be loaded is logged, and the game runs without it.
func (g *Game) Start(e *game.Engine) {
	if g.world.key != "" {
		e.AddRunner(game.StageSimulate, "level loader", roomLoader{g.world})
		return
	}
	e.AddRunner(game.StageSimulate, "level loader", levelLoader{key: g.start})
}

// roomLoader opens the game with a room of a native world: through the room
// director when engine.Rooms installed one (so exits name rooms of the
// world), else with game.Engine.LoadRoom.
type roomLoader struct{ first firstRoom }

// Init starts loading the room.
func (l roomLoader) Init(ctx *game.Context) {
	if r := ecs.GetResourceOrNil[room.Rooms](ctx.World); r != nil {
		r.StartWorld(l.first.key, l.first.room, l.first.spawn)
		return
	}
	if _, err := ctx.Engine.LoadRoom(l.first.key, l.first.room, tilemap.SpawnOptions{}); err != nil {
		log.Printf("scriptgame: first room %s#%s: %v", l.first.key, l.first.room, err)
	}
}

// Run does nothing: the engine spawns the room.
func (roomLoader) Run(*game.Context) {}

// levelLoader loads the first level when the engine starts.
type levelLoader struct{ key string }

// Init starts loading the level.
func (l levelLoader) Init(ctx *game.Context) {
	if _, err := ctx.Engine.LoadLevel(l.key); err != nil {
		log.Printf("scriptgame: first level %s: %v", l.key, err)
	}
}

// Run does nothing: the engine spawns the level.
func (levelLoader) Run(*game.Context) {}
