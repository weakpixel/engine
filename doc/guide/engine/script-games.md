# Script-only games

A script-only game has no Go code: a folder with a `game.gs` and an `assets/` folder.
`game.gs` describes the game, and the `wpix-runtime` command builds the engine from that description and opens the window.
Go games stay as they are; the two modes share the engine, the assets and the [scripts](scripting.md).

```
mygame/
  game.gs
  assets/
    global/lib/mover/mover.gs
    global/input/player.bindings.json
    start/start.level.json
```

Run it from the game's folder (or pass the folder):

```sh
go run github.com/weakpixel/engine/tools/wpix-runtime [dir]
```

`wpix-runtime` looks for `game.gs` in the folder and for the assets at `assets.root` of the [project file](../project-file.md), else `assets/`.
Loose files are watched: changed assets reload in place.
A changed `game.gs` restarts the game in the same window (the startup screen shows at the first start only).
A version of `game.gs` that fails prints its errors and the old game keeps running; at start, a failing `game.gs` prints them and the command exits with 1.

## game.gs

`game.gs` is `package main` with a `func main()`.
`main` runs once, before the engine exists, and only describes the game by calling the `engine` namespace.
It has no world, no entities and no imports; calling anything outside `engine`, `vec2`, `rgb` and `rgba` is an error.
When `main` returns, the command builds the engine, adds what `main` described and loads the first level.
`package main` is reserved for `game.gs`: a behavior or library file with it reports an error.

```go
package main

func main() {
	engine.Title("Mygame")
	engine.Window(960, 540)
	engine.Resolution(160, 90)
	engine.Background(rgb(20, 18, 26))

	engine.Vec2Action("move", "Walk.")
	engine.ButtonAction("pause", "Pause the game.")
	engine.Bindings("global/input/player.bindings.json")

	engine.Physics(engine.PhysicsConfig{Gravity: vec2(0, 400)})
	engine.System(engine.Simulate, "mover", "global/lib/mover", "Mover")

	pause := engine.Scene("pause", engine.SceneOptions{DrawBelow: true, PauseTime: true})
	pause.System(engine.Input, "menu", "global/lib/menu", "Pause")

	engine.Start("start/start.level.json")
}
```

Every call a game does not make keeps the engine's default.
The first problem in `main` stops it, with the position in `game.gs`; a game that never calls `engine.Start` is an error too.

| Call | Sets |
| --- | --- |
| `engine.Title(s)`, `engine.Window(w, h)` | Window title and size (default 1280x720) |
| `engine.Resolution(w, h)`, `engine.IntegerScale(on)`, `engine.Zoom(z)` | Logical screen (default 320x180), scaling, camera zoom |
| `engine.TPS(n)`, `engine.Background(color)`, `engine.Startup(on)` | Tick rate, clear color, the startup screen |
| `engine.ButtonAction`, `AxisAction`, `Vec2Action(name, doc)` | An input action; `engine.Bindings(key)` and `engine.Players(n)` set its bindings file and players |
| `engine.Physics(engine.PhysicsConfig{...})` | The physics system: `Gravity`, `Substeps`, `Iterations`, `DefaultMaterial` (`engine.Material{Bounce, Friction, SurfaceVel}`), `Collision` |
| `engine.Collision(engine.CollisionConfig{...})` | Collision without physics: `CellSize`, `Stay`; not together with `Physics` |
| `engine.Rooms()`, `engine.Speech()` | The room and speech systems with their defaults |
| `engine.System(stage, name, lib, type)` | A [script system](scripting.md#running-a-script-system) in a stage (`engine.Input`, `Simulate`, `Camera`, `Post`) |
| `engine.Behaviors(stage)` | The runner of `Script` components |
| `engine.Scene(name, engine.SceneOptions{...})` | A scene with its own `System` and `Behaviors` methods; scripts open it with `scene.Push(name)` |
| `engine.Start(key)` | The level the game opens with; exactly once |

Systems are added in the order of the calls, and scripts name libraries by their asset path as everywhere else.
The Go callbacks of physics and collision (`Resolver`, `PreSolve`, `PostSolve`, `Filter`) are not offered: use Go mode when a game needs them.

## Editing

Built with `-tags editor`, `wpix-runtime` runs the [level editor](editor.md) host on the game: the same `main` runs, the script systems run in Play, and the first level is not started because the editor opens its own file.
The editor in the browser, and Studio support for script projects, are not built yet.

## Go mode

A Go game can load a `game.gs` too: `scriptgame.Load`, then `Config`, `Setup` and `Start` on the `game.Engine` it builds, and it adds its own Go systems after `Setup`.
