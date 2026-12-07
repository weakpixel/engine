# Profiling

Design of the timing the stats overlay's timing page and the frame log show: which stage of a tick, and which game system, took the time.
The page and the frame log columns are in the [development tools guide](../guide/engine/dev-tools.md#timing).

## What is measured

The engine times three things while it records:

- each stage of the schedule, from the start of the stage to the start of the next one (the last one ends where the schedule ends);
- each runner of the four game stages: the engine's own runners there (input system, tweens, follow camera) and every game system of the active scenes;
- the whole `Update` and the engine's `Draw` up to the overlay.

`other` is `Update` minus the schedule: the `Tool` tick, scene changes, the startup screen and screenshots.

Decisions:

- **Marks between stages, not a hook in `ecs/system`.**
  Each stage starts with a small mark system that notes `time.Now()` while recording.
  The engine owns the stage list, so the Weakpixel ECS stays unchanged and knows nothing about profiling.
  A stage's time therefore includes the `Commands` the schedule applies at its end, which is where structural changes cost.
- **Per-runner times only in the game stages.**
  Those are the systems a game developer writes and orders; the engine's own stages show as one line each.
  The stage line already says whether the engine or the game is slow.
- **One clock read per runner.**
  The end of one runner is the start of the next, so a stage with n runners reads the clock n+1 times.
  The stage runner checks one flag per stage and per runner when recording is off.
- **Names come from `AddSystem` and `AddRunner`.**
  The name is a required argument, so every line is readable without reflection on function or type names, which give closures names such as `main.main.func3`.
  Names need not be unique: two lines with the same name are two systems.

## Windows instead of a ring

Each stage, runner, `Update` and `Draw` has a `runnerTiming`: the sum, maximum and count of its samples in the current window, and the same for the window before.
A window is one second of ticks (TPS ticks, fixed when recording starts).
A sample from a new window moves the current sums to the previous ones, so closing a window needs no pass over every runner.
A runner that did not run in the last window (its scene was covered or popped) keeps an older window number and reads as zero.

The page shows the last finished window, so its numbers change once a second and can be read, with the worst tick next to the average.
The frame log needs only the last tick, which the stage marks give directly.

Decisions:

- **The timing lives with the runner.**
  A scene's stage lists hold one entry per system (runner, name, scene, timing), and the active lists the stage runners walk point to the same entries.
  A scene that is covered or popped and pushed again keeps its systems' numbers, and rebuilding the active lists copies pointers only.
- **The average is per tick, not per run.**
  A system that runs every other tick shows half its run time, which is what it costs the frame budget.
  `draw` is the exception: it is averaged per frame.
- **Nothing allocates while recording** (`TestTimingTickNoAllocs`).
  Every number lives in a fixed field; sorting the slowest systems and formatting text happen when the page is drawn, once per frame, and only while it is shown.

## The page

The timing page reuses the look of the render page: the text panel moved from `render.StatsOverlay` into `render.TextPanel`, which both pages draw with.
`render` knows nothing about stages or systems; `game` builds the text with a pure function that is tested without a display.
The page lists the six slowest systems by average across the four game stages and every scene on the stack.

## Browser builds

Under js/wasm, `time.Now` is backed by `performance.now`, which browsers coarsen to reduce timing side channels.
Single ticks of short systems then read as zero or one step of the coarse clock; averages over a second are still meaningful, and the guide says so.

## Not built yet

- Per-system lines inside the engine's own stages (each extract, animation versus particles).
- Per-script lines inside `script.Behaviors()`, which runs every behavior script of a scene as one system.
- A read API (`Engine.Timing()`) for a game or an editor panel, and per-system columns in the frame log.
- An export to a trace format (Chrome trace, pprof labels) and GPU time.
