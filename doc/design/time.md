# Time

Design of the game clock: the time scale, pausing time under a scene, the tool clock and the opt-outs that keep real time.
The API is in the [engine guide](../guide/engine/engine.md#time); the tool clock is in [dev-tools.md](../guide/engine/dev-tools.md#the-tool-hook).

## The clock

One clock decides how fast everything that moves on its own advances.
The tick stays fixed (`1s/TPS`); only the delta the stages see changes.
`Engine.Update` computes the effective scale, writes the `gfx.Time` resource (`Delta`, `Unscaled`, `Scale`, `Elapsed`, `UnscaledElapsed`) and runs the schedule with the scaled delta.
Systems only read the resource.
Asset loading is the only wall-clock input of a headless tick: decode workers and the commit budget decide on which tick a load ends.
`Config.InlineAssets` decodes and finishes assets inside `Update` without a budget, so with `NoAudio` and a `ManualSource` every tick is reproducible ([testing a game](../guide/engine/getting-started.md#test)).

Decisions:

- **The scaled delta is the default delta.**
  `ctx.Time.Delta` is scaled in every stage, game systems included, as in other engines with a time scale.
  A game's movement, physics, animations, particles, tweens and the follow camera slow down and stop with it without code changes.
  What must keep real time reads `gfx.Time.Unscaled` instead.
- **The resource lives in `gfx`.**
  `anim`, `particles`, `tween` and `camera` cannot import `game`, and every one of them already imports `gfx`, the plain-data package.
- **Four inputs, one product.**
  The effective scale is the game's scale (`SetTimeScale`) times 0 during a `Freeze`, times the pause factor (0 while a `PauseTime` scene is on the stack) times the tool's factor (`ToolTime`).
  No input overwrites another, so popping a pause scene or ending a tool pause restores the game's own scale without the game remembering it.
- **The shader `Time` uniform is `Elapsed`**, the sum of the scaled deltas, interpolated between ticks by `alpha` times the last scaled tick.
  It stands still at scale 0 and slows in slow motion, and needs no special case for a stopped clock.
  `Engine.FrameChanged` counts shader items and post passes as changing only while the last tick's `Delta` was not zero.
- **`Hold` is not time.**
  `Engine.Hold` skips `StageSimulate` (game logic) and leaves the clock alone; a hit-stop is a `Freeze`, not a hold.
- **A freeze is a count of ticks in the engine.**
  Whoever asked for it may be gone when it ends, so nobody has to set a scale back.
  The ticks count only while the clock would run otherwise, so a pause menu does not use up the freeze.
  Two freezes do not add up, because several hits in one tick would stop the game for long.

## Who reads which delta

| Reader | Delta |
| --- | --- |
| Game systems of every stage, physics, the follow camera and shake, speech | Scaled (`ctx.Time.Delta`) |
| Sprite clips, particles | Scaled; `Unscaled` for entities with the `gfx.UnscaledTime` marker |
| Tweens | Scaled; `Unscaled` for tweens started with `Builder.Unscaled` |
| Animated tiles, the shader `Time` | Scaled, no opt-out |
| Systems of a `PauseTime` scene and the scenes above it | `Unscaled` |
| Room transition fades, music fades and streams | `Unscaled` |
| The input system, the startup screen | No delta, or the fixed tick outside the schedule |

Particles at a zero delta keep their pools and do not spawn: an emitter's time would stay at 0 and burst every tick.
The particle system takes the paused path per emitter whenever its delta is 0, so a scale of 0 never bursts.

## Pausing time under a scene

`SceneOptions.PauseTime` is opt-in.
The zero options freeze the scenes below already, and a game that pushes its gameplay scene over an empty root with zero options would otherwise stop all time.

`rebuildActive` records the topmost `PauseTime` scene with the stage lists it already builds.
The stage runner of each game stage hands the runners of that scene and the ones above it a copy of the context with the unscaled delta.
The copy lives in the stage runner, as a context passed to an interface method from the stack would escape and allocate every tick.
Scenes below that keep updating (`UpdateBelow`) see the scaled delta, which is 0.

## Opt-outs

An entity opts out with `gfx.UnscaledTime`, an empty marker component that GOD registers, so a world or prefab can put it on menu entities.
The animation and particle systems iterate two views: one `Without[gfx.UnscaledTime]`, one that requires it.
An entity's delta comes from the view it is in, so there is no per-entity lookup or branch, and an ECS view filter skips whole archetypes.

A tween opts out with `Builder.Unscaled`, a flag on the tween, because tweens are not entities.
`Tweens.Update` takes both deltas and each row picks one; `Speed`, the delay and the ease apply on top.

## The tool clock

Editors and tools drive the same clock through `Engine.ToolTime` (scale, pause, single steps), so there is one mechanism for "stop everything that moves" instead of a frozen flag per system.
The editor pauses it in edit mode with Animate off and while Play is paused, and `Session.Step` adds one step, so a paused Play stops animations and particles as well as the game systems.
Stop restores the game's scale and gravity from before Play and ends a freeze.
The `fx` tool writes it for play, pause, step and speed.

Seeking stays particle-specific: the `particles.Seek` resource restarts every emitter and replays up to 600 unscaled ticks.

`ToolTime` is not `TickPause`: `TickPause` skips the game stages, the tool clock stops the delta that every stage and engine system reads.

## Why one clock

Per-scene clocks would need each engine system to know the scene of an entity, and the World has no such partition.
One World clock plus a marker covers pause menus, slow motion and hit-stop.

The design leaves room for groups.
Each system gets an entity's delta from one place, the view it iterates, so a later `gfx.TimeGroup` component with a per-group scale table in `gfx.Time` replaces the two views with one per group.
`Builder.Unscaled` would become a group on the tween, and a clock per scene would become "a scene sets the group of what it spawns".
The only break would be renaming `gfx.UnscaledTime` in world and prefab files.

## Not built yet

- Time groups and a clock per scene.
- Scaled audio pitch: sounds play at normal speed in slow motion.
- Unscaled animated tiles, an unscaled camera and an unscaled shader `Time` (one clock per tile layer, camera and frame).
