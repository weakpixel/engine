# Game systems

Design of the context that game systems get: why `game` has its own `Context`, `System` and `Runner` next to the ECS's `system` package, and how a stage hands it to each system.
The API is in the [engine guide](../guide/engine/engine.md#game-systems).

## Two contexts

The Weakpixel ECS's `system` package runs the schedule.
Its `system.Context` holds the World, the tick's `Time` and the `Commands`, and knows nothing about the engine.
Game code wants more from its argument: the Engine, the scene it runs in and the tick in seconds.

A `Context` that names `*game.Engine` has to live in `game` or above it.
The engine packages below `game` (`physics`, `collision`, `animbody`, `hierarchy`, `particles`, `extract`, `tween`, ...) implement `system.Runner`, and `game` imports several of them, so they cannot take a context from `game` without an import cycle.

Decisions:

- **Game systems get `game.Context`; engine systems keep `system.Context`.**
  Only the systems added to the game stages (`Engine.AddSystem`, `Engine.AddRunner`, the same on a `Scene`) take the `game` types.
  The engine's own runners, the extract and audio runners (`AddExtract`, `AddAudioRunner`) and the packages below `game` keep the ECS types, so nothing below `game` changes and there is no cycle.
- **`ecs/system` stays in the Weakpixel ECS.**
  The engine's needs are met in `game`, so the schedule, `Commands` and events stay generic building blocks that headless code uses without the engine.
- **`ctx.Engine`, not accessors on the context.**
  One way to reach a feature (`ctx.Engine.Input()`), the same getters setup code uses, and no second API to keep in sync with the Engine.
- **The context holds only what the Engine refreshes for every call.**
  Game state lives in World resources, as with `system.Context`.
- **`game.Wrap` instead of a second add method.**
  A `system.Runner` from a package below `game` joins a game stage through `Wrap`.
  One `AddRunner` keeps one ordering rule, and the call site shows which runners get the ECS context.
  The wrapper forwards `system.Initializer` and `EditRunner`, so a wrapped runner behaves as if it were added directly.

## Running a stage

Each game stage has one `stageRunner` (see [scenes.md](scenes.md)).
`rebuildActive` builds, per stage, the flat list of the active scenes' systems when the stack changes; each entry holds the runner, its name, its scene and its timing ([profiling.md](profiling.md)).

In a tick, the stage runner fills one `game.Context` from the schedule's `system.Context` and the clock, then sets `ctx.Scene` before each runner.
From the first runner of a `PauseTime` scene on, it switches to a second `game.Context` (and a second `system.Context` for wrapped runners) with the unscaled delta ([time.md](time.md)).

Decisions:

- **The contexts live on the stage runner, not on the stack.**
  Passed to an interface method, a local would escape and allocate every tick; fields keep a tick at 0 allocations (`TestContextTickNoAllocs`).
- **A wrapped runner gets the ECS context of the same call.**
  The `game.Context` carries a pointer to it, so `Wrap` costs one interface call and no copy.
- **`Init` sees the scene too.**
  The root's runners are initialized by the stage runner before the first tick, a pushed scene's runners when it is first pushed; both get a `game.Context` whose `Scene` is that scene.
- **`ctx.Spawn` is the only sugar.**
  It queues the spawn and makes `ctx.Scene` own the entity, because a system cannot otherwise tie what it spawns to its scene.
  Engine-aware commands (prefabs, deferred scene changes), per-system lifecycle hooks and run conditions are not built yet.
