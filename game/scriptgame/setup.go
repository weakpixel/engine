package scriptgame

import (
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/runtime/room"
	"github.com/weakpixel/engine/runtime/script"
)

// Setup installs the script runtime on e with cfg, then adds what the
// description names, in the order of the calls: the engine systems
// (physics, collision, rooms, speech), the script systems and behaviors of
// the root, and the scenes with their systems. The root's behaviors runner and
// the room director are always installed, after the rest when main does not
// call engine.Behaviors or engine.Rooms (the runner in the stage that the
// "scripts.objects" of game.json names, else Simulate). A scene is pushed by a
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

// Start adds the runner that loads the first room: Source.Start, else the
// one the description named.
// The level editor does not call it: the editor opens the room itself.
// A room that cannot be loaded is logged, and the game runs without it.
func (g *Game) Start(e *game.Engine) {
	e.AddRunner(game.StageSimulate, "room loader", roomLoader{first: g.first, chosen: g.chosen})
}

// StartIn is [Game.Start] with the room start instead of the game's own, like
// a game loaded with Source.Start. It does not change what engine.DirectRun
// returned: see [Game.AsksDirectRun].
func (g *Game) StartIn(e *game.Engine, start Start) {
	e.AddRunner(game.StageSimulate, "room loader", roomLoader{chosen: start})
}

// AsksDirectRun reports whether main called engine.DirectRun, so that a game
// that starts in a chosen room must be loaded with Source.Start.
func (g *Game) AsksDirectRun() bool { return g.asksDirect }

// OnError makes fn receive the problems of the room director and of the
// speech system, such as a room that does not load, instead of the log. Call
// it before [Game.Setup].
func (g *Game) OnError(fn func(error)) { g.onError = fn }

// roomLoader opens the game with a room of a world, through the room
// director that Setup installed.
type roomLoader struct{ first, chosen Start }

// Init starts loading the room.
func (l roomLoader) Init(ctx *game.Context) {
	rooms := ecs.GetResource[room.Rooms](ctx.World)
	if c := l.chosen; c.World != "" {
		rooms.StartDirect(room.Place{World: c.World, Room: c.Room}, c.Spawn)
		return
	}
	rooms.Start(l.first.World, l.first.Room, l.first.Spawn)
}

// Run does nothing: the engine spawns the room.
func (roomLoader) Run(*game.Context) {}
