# game.Engine

`game` is the high-level entry point. An `Engine` implements `ebiten.Game` and does the wiring that [rendering.md](rendering.md#without-gameengine) shows by hand: World, asset server with the `render`, `anim`, `tilemap`, `sound` and `input` loaders, GOD resolver, renderer, camera, extract schedule, audio, input, `Layout`, alpha interpolation and shutdown.

```go
e := game.New(game.Config{Width: 320, Height: 180, FS: os.DirFS("assets")})
e.Layers().Set(1, render.LayerOptions{YSort: true})
e.AddSystem(game.StageSimulate, "move", move)
e.Start(func(e *game.Engine) { e.LoadRoom("forest/forest.world.json", "", tilemap.SpawnOptions{}) })

// The Engine is an ebiten.Game; the window is yours to configure.
ebiten.SetWindowSize(640, 360)
ebiten.SetWindowTitle("demo")
ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
err := ebiten.RunGame(e)
e.Close() // stops sounds and asset workers; idempotent
if err != nil {
	log.Fatal(err)
}
```

There is no `Engine.Run`: the engine does not pick the window size, title or resizing mode, so you keep control of the main function (extra Ebiten options, `ebiten.RunGameWithOptions`, your own wrapper `Game`). `Config.Width`/`Height` are the logical resolution only; the window may be any size and `Layout` follows it. Call `Close` after `RunGame` returns, also when it returns an error. `RunGame` returns nil when the game ended through `Engine.Quit` or closing the window.

## Config

Plain struct, every zero value is a default: `Width`/`Height` (640x360), `IntegerScale`, `TPS` (Ebiten's), `FS`, `Library` (none; see below), `Workers` (GOMAXPROCS-1), `CommitBudget` (2ms), `InlineAssets` (off: decode and finish every asset inside `Update`, no workers and no budget, for [tests](getting-started.md#test) and tools), `KeepAlive` (0: released assets unload at once; [keep-alive](assets.md#keep-alive)), `WatchInterval` (off; [asset hot reload](assets.md#hot-reload) for development builds), `OnAssetError` (log), `TransparentPlaceholders`, `NoTextures` (off: load only the sizes of pictures, for a run that never draws), `Background` (black), `Camera` (Zoom 1), `CameraRig` (the follow camera; zero is a hard follow of the `camera.Target` entity, see [camera.md](camera.md)), `World` (new), `Debug`, `StatsOverlay` (`StatsOff`), `SampleRate` (48000, or the rate of an existing Ebiten audio context), `NoAudio` (play through `sound.NullBackend`, never open the device), `FrameLog` (off), `Screenshots` (captures go to `./screenshots`; see [Screenshots](dev-tools.md#screenshots)), `Startup` (none; see [Startup screen](dev-tools.md#startup-screen)), `Input` (see below), `Tool` (none; see [the Tool hook](dev-tools.md#the-tool-hook)).


`Config.Library` uses an [asset library](asset-library.md) instead of `FS`: the engine reads `Library.FS()`, loads `global/` at boot (`e.Boot()`), `e.LoadRoom` mounts the packages a world needs, and `e.LoadPackage(sc, name)` preloads a package.

`Config.Input` (`game.InputConfig`) sets up the [input router](input.md): `Actions` (frozen by `New`; nil is an empty table), `Bindings` (asset key of the default bindings file, loaded on the Global scope and applied when ready), `Players` (1), `Assign` (`input.AssignSingle`), `JoinAction`, `Source` (nil reads Ebiten; set an `input.ManualSource` for tests), `OnError` (log), `HideTouchControls`.

## Tick order

The engine builds the schedule on the first `Update` and fixes the order, so extract can never run before your systems or after the sort:

```
assets, snapshot | input, simulate, camera, post | hierarchy, anim, render-prepare, extract, sort | audio
```

- The `hierarchy` stage writes the world `Transform` and the draw layers of entities with a `hierarchy.Parent` and deletes the children of dead parents; the `assets` stage runs it once more right after a document spawned objects. Like `anim` it runs every tick ([what runs when](#what-runs-when)). See [hierarchy.md](hierarchy.md).
- The `assets` stage also spawns the rooms whose world, map and prefabs became Ready this tick, before the snapshot. The extract stage queues tiles (`tilemap.TilemapExtract`) before sprites, and the particles (`particles.Extract`) right after them. The `anim` stage runs the `AnimationSystem` and then the `particles.System`; like animations, particles keep playing while a Tool pauses the game.
- The `input` stage starts with the engine's `inputsys.InputSystem`: it applies a newly loaded bindings file and runs `Router.Update`, so your input systems read this tick's actions. The extract stage draws the touch regions (`inputsys.TouchControlsExtract`) after labels. See [input.md](input.md).
- `AddSystem(stage, name, fn)` and `AddRunner(stage, name, runner)` add one [game system](#game-systems) to one of the four slots (`StageInput`, `StageSimulate`, `StageCamera`, `StagePost`). Runners get `Init`; plain functions do not. They are the systems of the root [scene](#scenes). The name is what the [timing page](dev-tools.md#timing) shows; it need not be unique, and an empty one panics (`game: AddSystem with an empty name`).
- Adding after the first `Update` panics (`game: AddSystem after the first Update`).
- The engine records `Transform.Prev` and `Camera.Prev` before your systems run. Camera systems just assign `Camera.Pos`, `Zoom` and `Rotation`.
- The `camera` stage starts with the engine's `motion.System`, which starts the tweens of `TweenMotion` components ([tween motion](tweens.md#tween-motion)), then the engine's `tween.System`, which advances the tweens of `Engine.Tweens()` (the `*tween.Tweens` resource): tweens your systems start run in the same tick, and stop while a Tool pauses the game. See [tweens.md](tweens.md).
- Next in the `camera` stage, the engine's `camera.System` moves the camera after the `camera.Target` entity as `CameraRig()` says, and does nothing when there is no target. It sees the tweened position. Your camera systems run after it and can add a shake or override the position for a tick. See [camera.md](camera.md).
- `Hold()` holds `StageSimulate` of every scene until the returned release is called (holds nest; releasing twice is a no-op), and `Held()` reports it. The other stages keep running, so tweens and the follow camera move during, say, a screen transition ([rooms.md](rooms.md#what-happens-in-a-transition)). What else stops a stage: [what runs when](#what-runs-when).
- Systems pass events to each other through typed queues (`system.EventsOf`). See [events](https://github.com/weakpixel/ecs/blob/main/doc/api-systems.md#events).
- A new list of post effects (`ReconfigurePost`) takes effect between two ticks, right after the scene operations and before the `assets` stage ([post-processing.md](post-processing.md#changing-the-effects-while-the-game-runs)).
- `Start(fn)` hooks run once at the first `Update`, after the schedule is built and before tick 0.
- `Quit()` ends the game: `Update` returns `ebiten.Termination`.
- `SetDebug(true)` draws `gfx.DebugShape` and the shapes queued on the World's `gfx.DebugDraw` resource: `Line(a, b, color)`, `Rect(r, color)` and `Circle(center, r, color)` queue a world-space outline for the current tick's frame, which the overlay draws once and forgets. While debug is off the calls do nothing, so debug drawing can stay in a game.
- `SetStatsOverlay(page)` (or `Config.StatsOverlay`) draws a debug page in the top-left corner after each frame: `StatsRender` shows the renderer stats, FPS and TPS ([rendering.md](rendering.md#stats-and-the-overlay)), `StatsTiming` the time of each stage and the slowest systems ([dev-tools.md](dev-tools.md#timing)); `StatsOff` hides it. An unknown page panics (`game: invalid stats page`).
- The `audio` stage moves the `sound.Listener` to the camera and runs the `sound.AudioSystem`, so every sound requested during the tick starts in it. See [audio.md](audio.md).
- `AddAudioRunner(runners...)` adds runners to the `audio` stage, before the `AudioSystem`. They run every tick, whatever the [run controls](#what-runs-when) do, so an audio source can tell that the game froze and silence what it holds (package `speech` releases its notes when its own `StagePost` system did not run). Use it for that, never for game logic. It panics like `AddRunner`.
- `AddExtract(runners...)` adds runners to the extract stage, after the engine's own extract systems (touch controls included) and before the debug shapes and the sort. They push their own `render.Item`s onto the `render.Queue` resource (shapes or text through a shader, custom sprites), and the engine sorts them with the rest. Like the other extract systems they run every tick, whatever the [run controls](#what-runs-when) do, so their items also show in the editor. Use it for drawing only, never for game logic. It panics like `AddRunner`. See [rendering.md](rendering.md#writing-your-own).

## Game systems

A game system is a `game.System` (a plain function) or a `game.Runner` (a struct with `Run`, and `Init` when it implements `game.Initializer`). Each call gets a `*game.Context`:

```go
type HeroSystem struct{ heroes ecs.View2[gfx.Transform, Hero] }

func (s *HeroSystem) Init(ctx *game.Context) {
	s.heroes = ecs.NewView2[gfx.Transform, Hero](ctx.World)
}

func (s *HeroSystem) Run(ctx *game.Context) {
	x, y := ctx.Engine.Input().Player(0).State().Vec2(Move)
	for _, h := range s.heroes.Each() {
		h.Comp1.Pos.X += x * h.Comp2.Speed * ctx.Time.Dt
		h.Comp1.Pos.Y += y * h.Comp2.Speed * ctx.Time.Dt
	}
}

e.AddRunner(game.StageSimulate, "hero", &HeroSystem{})
e.AddRunner(game.StageSimulate, "physics", game.Wrap(physics.NewSystem(e.World(), physics.Config{})))
```

| Field | What |
| --- | --- |
| `World` | The Engine's World. |
| `Commands` | The World's deferred-change buffer (`system.CommandsOf`), applied at the end of every stage. |
| `Time` | `Delta` (the tick in game time, see [time](#time)), `Dt` (`Delta` in seconds), `Unscaled` (the fixed tick, `1s/TPS`) and `Tick` (0 for the first tick). |
| `Engine` | The Engine, with every getter of this page (`Input()`, `Tweens()`, `CameraRig()`, `Quit()`, `Push(s)`, ...). |
| `Scene` | The scene the system belongs to: `Engine.Root()` for the systems added to the Engine, the scene itself for a scene's systems, also in `Init`. |

- `ctx.Spawn(values...)` queues a spawn like `ctx.Commands.Spawn`, makes `ctx.Scene` own the entity, so popping the scene deletes it ([scenes](#scenes)), and returns the entity. It is reserved now and exists after the stage, so a system can keep it or queue more changes for it; a `ctx.Commands.Despawn` of it in the same stage cancels the spawn.
- The `*game.Context` is valid only during the call: keep `ctx.Engine`, `ctx.Scene` or `ctx.World`, not `ctx`, `ctx.Time` or `ctx.Commands`.
- Systems of engine packages (`physics`, `collision`, `animbody`, `hierarchy`, ...) are `system.Runner`s of the ECS: add them with `game.Wrap(r)`, which runs them with the ECS's `system.Context` of the same call and keeps their `Init` and `EditRunner`. `game.Wrap(nil)` panics with `game: nil system`.
- `AddExtract` and `AddAudioRunner` take `system.Runner`s too: they run outside the scenes. There, `game.EngineOf(ctx)` returns the Engine.

## What runs when

Five controls decide whether a game system (one added with `AddSystem` or `AddRunner`, to the Engine or a scene) runs in a tick, and the clock decides what it sees as `ctx.Time.Delta`. The engine's own stages (assets, snapshot, hierarchy, anim, extract, audio, and runners added with `AddExtract` or `AddAudioRunner`) run in every tick under every control.

| This tick | `input`: engine input system / yours | `simulate` | `camera`: tweens and follow camera / yours | `post` | `Delta` |
| --- | --- | --- | --- | --- | --- |
| Normal | yes / yes | yes | yes / yes | yes | scaled tick |
| Your scene is covered: a scene above has `UpdateBelow: false` | yes / no | no | yes / no | no | not run |
| A scene above has `InputBelow: false` (and `UpdateBelow: true`) | yes / no | yes | yes / yes | yes | scaled tick |
| `Engine.Hold` is active (a room transition) | yes / yes | no, in every scene | yes / yes | yes | scaled tick |
| The [startup screen](dev-tools.md#startup-screen) is up | yes / no | no | no / no | no | not run |
| A [Tool](dev-tools.md#the-tool-hook) pauses (`TickPause`: the editor's edit mode, a paused Play) | no / `EditRunner`s | `EditRunner`s, unless held | no / `EditRunner`s | `EditRunner`s | tool clock |
| A Tool steps (`TickStep`) | as Normal | | | | scaled tick |
| Time scale 0, a `PauseTime` scene, or the tool clock stands still | as Normal | | | | 0; a `PauseTime` scene and those above it get the unscaled tick |

- The rows combine: a system runs only when every row that applies lets it.
- `Hold` wins over a Tool pause: an `EditRunner` in `simulate` does not run while held.
- Time never skips a system. It only sets `Delta` ([time](#time)).
- A system that does not run for more than one tick misses the events sent meanwhile ([events](https://github.com/weakpixel/ecs/blob/main/doc/api-systems.md#events)).
- `Engine.Held()` reports a `Hold`, `Engine.ToolPaused()` a Tool pause, `Engine.StartupActive()` the startup screen.

Example: the player opens the pause menu (a scene with the default options) during a room fade.
The gameplay scene is covered, so its systems stop, and so does the room director, which runs in that scene's `post`: the fade waits and the hold stays until the menu closes.
The menu's own `simulate` systems are held too (`Hold` is engine-wide), and its `input`, `camera` and `post` systems run, so read the menu's input in `StageInput`.
In the editor's edit mode, only `EditRunner`s outside `simulate` run.

## Rooms

The rooms of a game are the rooms of its [worlds](worlds.md). `LoadRoom(worldKey, roomID, opts)` loads one room and returns a `*game.Room` at once; `roomID` `""` is the world's default room:

```go
r, err := e.LoadRoom("forest/forest.world.json", "start", tilemap.SpawnOptions{})
```

The room's tile layers and Game Objects spawn in the `assets` stage of the tick in which its world, map and prefabs are Ready, so the game systems of that tick already see them. Assets load in the background (placeholders until ready).

| Method | |
| --- | --- |
| `Spawned()` | true from the tick on in which the entities exist |
| `Progress()`, `Done()` | the assets of the room; use them for a loading screen |
| `Err()` | why the room did not spawn, joined with the assets that failed to load |
| `World()`, `ID()`, `Name()` | the world's key, the room's id and its optional label |
| `Bounds()` | the room's rectangle in the world |
| `Objects()` | the spawned Game Objects, in document order |
| `Map()` | the tile map: its handle, position and layer entities |
| `TileAt(layer, pos)` | the tile at a world position, for its [custom properties](tiled.md#tile-properties) |
| `Props()`, `WorldProps()`, `LayerProps(id)` | the [custom properties](worlds.md#custom-properties) of the room, its world and a layer |

`UnloadRoom(r)` deletes the surviving entities and releases the room's assets. `Rooms()` returns the loaded rooms in load order, as a copy, and `ActiveRoom()` the one whose camera settings are in use.

A game rarely calls `LoadRoom` itself: the opt-in director of package `room` ([rooms.md](rooms.md)) enters the first room and moves between rooms through exits placed in the editor, with a transition. How a room loads in detail: [worlds.md](worlds.md#loading-a-room).

**Menus and overlays.** A full screen such as a title or a menu is a room. What shows on top of a room, such as a HUD or a pause menu, is a [prefab](game-objects.md#prefabs) that your code spawns ([recipe](../recipes/menu-and-overlay.md)).

**For tools.** `LoadDocument(name, data)` spawns the objects of a GOD document in memory as a room without a world and a map: the prefab stage of the editor uses it. `Room.Scope()` is the asset scope the room's keys resolve into, and `Room.SetObjects(objs)` replaces the list `UnloadRoom` deletes. `Room.TakeObjects(owner, entities...)` takes objects out of the room for good: `UnloadRoom` keeps them, and the room does not spawn them again while `owner` lives; `Engine.TakenObjects(id)` finds them by their id. `LoadRoomData` and `SetWorldData` load a world from text ([worlds.md](worlds.md#loading-a-room)).

## Scenes

A game with screens (title, gameplay, pause, inventory) keeps them on a stack of `game.Scene`s. The systems you add with `Engine.AddSystem` and `AddRunner` form the root scene (`Engine.Root()`), always at the bottom: it cannot be popped or replaced, and a game that never pushes a scene only has it.

```go
pause := game.NewScene("pause", game.SceneOptions{DrawBelow: true})
pause.AddSystem(game.StageInput, "close menu", func(ctx *game.Context) { /* Esc: ctx.Engine.Pop() */ })
pause.OnEnter(func(e *game.Engine, s *game.Scene) { s.Own(spawnPanel(e, s.Scope())) })

e.PushOnLayer(pause, e.WorldLayers().Base("menus")) // from a system: the root freezes next tick
```

- `PushOnLayer(s, layer)` and `ReplaceOnLayer(s, layer)` are `Push` and `Replace` for a scene that draws from a render layer on, such as a menu on a [screen layer](screen-layers.md#menus) of the current world. `s.Layer()` returns it, for what the scene spawns; after a plain push it reports false.
- `Push(s)`, `Pop()` and `Replace(s)` only queue the change. `Update` applies the queue in call order at its start, before any system runs, so systems never see a half-switched stack. Called before the first `Update` or from a `Start` hook, they apply before the first tick. `Top()` is the topmost scene, `Scenes()` a copy of the stack, root first.
- `ResetScenes(scenes)` takes the stack back to a copy that `Scenes()` returned before: it drops queued changes, pops at once what was pushed since, and pushes what is missing at the next `Update`. The level editor calls it when Play stops.
- `AddSystem` and `AddRunner` of a scene work like the Engine's and panic with `game: AddSystem after the scene was pushed` once the scene was pushed. A runner's `Init` runs the first time the scene is pushed, once per `Scene` value (on the very first tick, before the root's own `Init`).
- Hooks: `OnEnter` (each push, after `Init`, the scene already on the stack), `OnExit` (pop or replace, before cleanup), `OnCover` (a scene was pushed on top) and `OnUncover` (the scene above was popped). `Replace` is a pop and a push without `OnUncover` and `OnCover` in between.
- Popping deletes what the scene owns: the rooms loaded with `s.LoadRoom` (like the Engine's, but owned), the entities passed to `s.Own(...)` that are still alive, and `s.Scope()` (an asset scope named `scene/<name>`, created on first use). A scene pushed again starts empty; its `Init` does not run again. Entities a system spawns with `ctx.Spawn` are owned by its scene; entities spawned any other way are yours to `Own`.
- `AddScene(s)` makes a scene known by its name and `Scene(name)` returns it (nil when unknown), for code that only has a name, such as a [script](scripting.md#engine-namespaces). Adding does not push. It panics with `game: nil scene`, `game: AddScene: scene has no name` and `game: scene <name> added twice`.
- `Engine.SceneOf(e)` returns the scene that owns `e` (its own entities and those of its rooms' objects and map layers), or the root for every other entity. Systems that run per scene use it to pick their entities; it is a map lookup and allocates nothing, and with only the root on the stack it is one length check.
- Panics: `game: nil scene`, `game: scene already on the stack` (applying a push of a scene that is on it), `game: Pop with only the root scene` (also for `Replace`), `game: Scope before the scene was pushed`.

**Options.** `SceneOptions{UpdateBelow, InputBelow, DrawBelow, PauseTime bool}` say what the scenes below keep doing. The zero value is the pause/menu default: they are frozen, read no input and, below a scene pushed on a layer, are not drawn. Time keeps running unless `PauseTime` is set ([time](#time)).

| Option | When false (default) |
| --- | --- |
| `UpdateBelow` | The scene below, and so every scene under it, does not run. A pause scene freezes the root too. |
| `InputBelow` | Scenes below skip their `StageInput` systems even if `UpdateBelow` keeps them simulating, so the top scene owns the presses. Read intent in `StageInput` (the convention); systems that read the router elsewhere are not filtered. |
| `DrawBelow` | Items on layers below the one the scene was pushed on are not drawn (`render.Queue.SetMinLayer`, counted as culled). After a plain `Push` there is no such layer and everything keeps drawing. |
| `PauseTime` | Time keeps running. When true, the game clock stops while the scene is on the stack ([time](#time)). |

Per tick, a stage runs the root's systems and then those of the active scenes, bottom to top, so an overlay acts after the game below it. The engine's own systems are not per scene: the input system, tweens, follow camera, animations, particles, extraction and audio run once for the whole World, so a frozen game below a pause menu keeps its animations and particles playing unless the menu sets `PauseTime`. A Tool's pause, the startup screen and `Hold()` apply to scene systems exactly as to the root's ([what runs when](#what-runs-when)).

A tick costs 0 allocs with and without scenes; only a stack change allocates. Rooms can live in a scene: `room.Config.Scene` ([rooms.md](rooms.md#config)).

## Time

One clock decides how fast everything that moves on its own advances. A tick is `1s/TPS` long; every stage sees it times the effective time scale as `ctx.Time.Delta`, so game systems, physics, sprite clips, animated tiles, particles, tweens, the follow camera and the shader `Time` uniform all slow down and stop with it.

```go
e.SetTimeScale(0.5) // slow motion
e.Freeze(50 * time.Millisecond) // hit-stop: time goes on by itself
```

- `SetTimeScale(s)` sets the game's scale (default 1); it applies from the next `Update`. `TimeScale()` returns it. A negative scale panics with `game: negative time scale`.
- `Freeze(d)` stops time for `d`, rounded to whole ticks and at least one, then the game goes on at the scale it had. It starts with the next `Update`. During a freeze another one only counts if it lasts longer than the rest of the first; `Freeze(0)` does nothing and `EndFreeze()` ends it early. Ticks of a `PauseTime` scene or a tool pause do not count. A negative time panics with `game: negative freeze`.
- The effective scale is the game's scale, times 0 during a freeze and while a scene with `SceneOptions.PauseTime` is on the stack, times the tool clock (`ToolTime()`, [dev-tools.md](dev-tools.md#the-tool-hook)). Pushing and popping a `PauseTime` scene, or a tool pause, never changes the game's own scale.
- `Time()` returns the clock of the last tick, also the `*gfx.Time` world resource: `Delta` (scaled), `Unscaled` (the fixed tick), `Scale` (effective), `Elapsed` (sum of `Delta`, the shader `Time`) and `UnscaledElapsed`. Systems only read it. Game systems keep running at scale 0 and in a freeze, with a zero delta: do not divide by it, and count real time with `Unscaled`.
- At scale 0 particles stay where they are and no emitter spawns; nothing bursts when time runs again.
- Real time: room transition fades, music fades and streams, the startup screen and the input system do not slow down. Sounds play at normal pitch in slow motion.
- Scripts have `time.Scale()`, `time.SetScale(s)`, `time.Freeze(seconds)` and `time.UnscaledDt()` ([namespaces](scripting.md#engine-namespaces)). The editor's Stop restores the scale from before Play.

**Pausing time under a menu.** A scene with `PauseTime: true` stops the clock while it is on the stack. It and the scenes above it run on real time: their systems see the unscaled tick as `ctx.Time.Delta` (and `Dt`); scenes below it that keep updating (`UpdateBelow`) see 0. Two opt-outs keep the menu's own animations moving:

| Opt-out | Effect |
| --- | --- |
| `gfx.UnscaledTime{}` on an entity | Its sprite clip (`gfx.Animator`) and particles advance by `Unscaled`. A world or prefab file can set it (`UnscaledTime`). |
| `tween.To(...).Unscaled()` | The tween advances by `Unscaled` ([tweens.md](tweens.md)). |

Animated tiles, the follow camera and the shader `Time` have no opt-out. See the [pause menu recipe](../recipes/pause-menu.md) and the [design](../../design/time.md).

## Escape hatches

`World()`, `Assets()`, `Library()` (`Config.Library`), `Boot()` (the load of `global/`), `Camera()`, `CameraRig()` (the follow camera's `*camera.Rig`; also a world resource; [camera.md](camera.md)), `Layers()`, `Groups()` (layer groups, [shaders guide](post-processing.md#layer-groups); also a world resource), `Canvases()` (pre-rendered images for chunked tile layers, [rendering.md](rendering.md#canvases); also a world resource), `Post()` (post-processing passes and the final window-resolution pass, [shaders guide](post-processing.md#post-processing); also a world resource; the engine implements `ebiten.FinalScreenDrawer` for it), `Renderer()` (created lazily: it needs the game goroutine), `Sound()` (the `sound.Queue`), `Mixer()`, `Listener()`, `Audio()` (the `AudioSystem`, for `Stats`), `SampleRate()` (the audio sample rate: the audio context's, or `Config.SampleRate` under `NoAudio`; a stream source must produce PCM at it), `Input()` (the `input.Router`; also the `*input.Router` and `*input.Events` world resources), `TouchControls()`. Everything the engine created is a normal low-level object; you can mix in your own extract systems with `AddExtract(...)`.

## Not covered

Multiple cameras, variable timestep, a clock per scene or per group of entities ([time design](../../design/time.md)).
