# Script games

This page is the reference of `game.gs` and the script game project; to build one step by step, start with [your first game](../start/first-game.md).

A script game has no Go code: a folder with a `game.gs` and an `assets/` folder.
`game.gs` describes the game, an optional [`game.json`](game-config.md) holds its settings, and the `wpix-runtime` command builds the engine from that description and opens the window.
Go games stay as they are; the two modes share the engine, the assets and the [scripts](scripting.md).

```
mygame/
  game.json
  game.gs
  assets/
    global/lib/mover/mover.gs
    global/input/player.bindings.json
    start/start.world.json
```

## Make, run and ship a game

You need the `wpix` binary of a [release](https://github.com/weakpixel/engine/releases) and nothing else, no Go ([install](../tools.md#installing-wpix-without-go)).

```sh
wpix new mygame                       # game.json, game.gs, assets/, .weakpixel.json pinned to this wpix's version
cd mygame
wpix run                              # downloads wpix-runtime of that version once, opens the window
wpix run --web                        # the same game in the browser, with hot reload
wpix test                             # runs the tests in assets/tests/ and next to the libraries
wpix export --target windows_amd64    # build/export/windows_amd64/: mygame.exe, game files, packed assets
wpix export --target web              # build/export/web/: a static site
wpix eject                            # turns the folder into a Go module that runs the same game.gs
```

- [`wpix new`](../tools.md#new) writes a player that walks, a start room and input bindings, and pins the engine version in [`.weakpixel.json`](../project-file.md) (`"engine": "v0.2.0"`). The version pins the runtime: updating the engine is changing that line.
- [`wpix run`](../tools.md#run) downloads the `wpix-runtime` of that version into a cache folder, checks its checksum, and runs it on the folder. Later runs work offline.
- [`wpix test`](../tools.md#test) runs the game's [tests](script-tests.md) without a window.
- [`wpix export`](../tools.md#export) writes the folder to ship: the runtime of the target platform named after the project, `game.gs`, `game.json`, and the assets as a packed library next to it. Copy the folder anywhere, it runs from any working folder, without hot reload. The `web` target is a static site for any file server.
- [`wpix eject`](../tools.md#eject) is the way to Go: it adds a `go.mod` and a `main.go` that loads `game.gs` through [`scriptgame`](#go-mode), so Go systems and components can join the game.
- Without a release (engine development), `wpix-runtime` also runs from source: `go run github.com/weakpixel/engine/tools/wpix-runtime [dir]`, and `WPIX_RUNTIME` makes `wpix run` use a local binary.
- A release also holds the browser editor of script games, `wpix-editor_level.zip` and `wpix-editor_tools.zip` (`game.wasm` and `wasm_exec.js` each). An editor host downloads them with `release.EnsureEditor` instead of building them with Go; `WPIX_ENGINE_DIR` builds them from a checkout (see [tools](../tools.md#environment-variables)).
- For agents and CI jobs it holds the editors as programs: `wpix-level-editor` and `wpix-editor` of each platform. [`wpix mcp`](../tools.md#mcp) downloads and runs them.

`wpix-runtime` looks for `game.gs` in the folder and for the assets at `assets.root` of the [project file](../project-file.md), else `assets/`.
Loose files are watched: changed assets reload in place.
A changed `game.gs` or `game.json` restarts the game in the same window (the startup screen shows at the first start only).
A version that fails prints its errors and the old game keeps running; at start it prints them and the command exits with 1.
In the browser the game reads these files and the packed assets over HTTP next to the page; with `wpix run --web` (page address with `?dev`) the server pushes changes of them all.

### Running a chosen room

```sh
wpix run --world forest/forest.world.json --room cave --spawn door mygame
```

`--world` opens the game in that world instead of its own first one, to try a room without changing the game.
[`--shot`](dev-tools.md#from-the-command-line) saves a picture of it and quits, and [`--script`](script-from-outside.md) runs a script with it that decides when.
`--room` is the room (default: the world's default room) and `--spawn` the spawn point; both need `--world`.
`wpix-runtime` takes the same flags.
The choice stays when the game restarts, and the startup screen does not show.
The world's [script](worlds.md#the-world-script) runs as always, and a world without a hero gets it from its default room ([rooms](rooms.md#going-to-a-room-from-code)).

`engine.DirectRun()` is true in `main` then, and in the level editor, where the author also picked the room.
A game uses it to leave out a title screen:

```go
if !engine.DirectRun() {
	engine.System(engine.Input, "boot", "global/lib/title", "Boot")
}
```

## game.gs

`game.gs` is `package main` with a `func main()`.
`main` runs once, before the engine exists, and only describes the game by calling the `engine` namespace.
It has no world, no entities and no imports; calling anything outside `engine`, `vec2`, `rgb`, `rgba` and `rect` is an error.
When `main` returns, the command builds the engine, adds what `main` described and loads the first room.
`package main` is reserved for `game.gs`: a behavior or library file with it reports an error.

```go
package main

func main() {
	engine.Title("Mygame")
	engine.Window(960, 540)
	engine.Resolution(160, 90)
	engine.Background(rgb(20, 18, 26))

	engine.Bindings("global/input/player.bindings.json")
	engine.Mapping("gameplay")

	engine.Physics(engine.PhysicsConfig{Gravity: vec2(0, 400)})
	engine.System(engine.Simulate, "mover", "global/lib/mover", "Mover")

	pause := engine.Scene("pause", engine.SceneOptions{DrawBelow: true, PauseTime: true})
	pause.System(engine.Input, "menu", "global/lib/menu", "Pause")

	engine.StartWorld("start/start.world.json", "start", "")
}
```

Every call a game does not make keeps the engine's default.
The first problem in `main` stops it, with the position in `game.gs`; a game that never calls `engine.StartWorld` is an error too.

The settings from `Title` to `Mapping`, and `StartWorld`, can stand in [`game.json`](game-config.md) instead, but not in both files.

| Call | Sets |
| --- | --- |
| `engine.Title(s)`, `engine.Window(w, h)` | Window title and size (default 1280x720) |
| `engine.Resolution(w, h)`, `engine.IntegerScale(on)`, `engine.Zoom(z)`, `engine.PixelSnap(when)` | Logical screen (default 320x180), scaling, camera zoom, and a camera [on whole pixels](rendering.md#pixel-perfect-pixel-art) |
| `engine.TPS(n)`, `engine.Background(color)`, `engine.Startup(on)` | Tick rate, clear color, the startup screen |
| `engine.Bindings(key)` | The bindings file, which declares actions and their default bindings |
| `engine.Players(n)`, `engine.Mapping(name)` | Player count and mappings put on every player's stack at the start (call `Mapping` again for more; scripts and Go code push and pop later) |
| `engine.ButtonAction`, `AxisAction`, `Vec2Action(name, doc)` | Legacy action declarations for bindings files without an `actions` section |
| `engine.Physics(engine.PhysicsConfig{...})` | The physics system: `Gravity`, `Substeps`, `Iterations`, `DefaultMaterial` (`engine.Material{Bounce, Friction, SurfaceVel}`), `Collision` |
| `engine.Collision(engine.CollisionConfig{...})` | Collision without physics: `CellSize`, `Stay`; not together with `Physics` |
| `engine.Rooms(...)`, `engine.Speech(...)` | Settings of the [room director](rooms.md), which every script game has, and the speech system; see [rooms and speech](#rooms-and-speech) |
| `engine.Transition(name, shader)` | A room transition drawn by a post shader; see [transitions](#transitions) |
| `engine.System(stage, name, lib, type)` | A [script system](scripting.md#running-a-script-system) in a stage (`engine.Input`, `Simulate`, `Camera`, `Post`) |
| `engine.Behaviors(stage)` | Places the runner of `Script` components, at most once. Without the call the root runs them in `Simulate`, after the systems of `main`; [`scripts.objects` of `game.json`](game-config.md#scripts) picks another stage or none, and with the call it is an error |
| `engine.Scene(name, engine.SceneOptions{...})` | A scene with its own `System` and `Behaviors` methods; scripts open it with `scene.Push(name)`, or on a layer of the world with [`scene.PushOnLayer(name, layer)`](screen-layers.md#menus) |
| `engine.StartWorld(world, room, spawn)` | The room of a [world](worlds.md) the game opens with; exactly once, here or in `game.json` (`room` `""` is the default room, `spawn` `""` places no traveler): through the room director. The key ends in `.world.json` |
| `engine.DirectRun()` | Sets nothing: true when the room was [chosen by hand](#running-a-chosen-room) |
| `ebiten.Set...` | The window and cursor setters of the [ebiten namespace](ebiten.md): `SetWindowPosition`, `SetWindowSizeLimits`, `SetWindowResizingMode`, `SetWindowDecorated`, `SetWindowFloating`, `SetFullscreen`, `SetWindowClosingHandled`, `SetCursorMode`, `SetCursorShape`, `SetVsyncEnabled`, `SetRunnableOnUnfocused`; `SetWindowTitle` and `SetWindowSize` are `engine.Title` and `engine.Window` (the later call wins) |

The bindings file declares the action names, kinds and descriptions as well as their default control mappings; script systems continue to read those actions by name with `input.Player(0).Vec2("move")` or `input.Player(0).JustPressed("jump")` ([input guide](input.md)). The action table is built before the engine starts its systems.

Systems are added in the order of the calls, and scripts name libraries by their asset path as everywhere else.
`main` can name a namespace under a shorter name, `import e "engine"` and `import eb "ebiten"`, like a script does ([imports](scripting.md#script-libraries)).
The `ebiten` setters run when the window opens and again after a restart only when their call changed, so a window the player moved stays where it is; the level editor ignores them.
Other `ebiten` calls (input, getters, `Quit`) need a running game and fail in `main` with `not available in main`.
The Go callbacks of physics and collision (`Resolver`, `PreSolve`, `PostSolve`, `Filter`) are not offered: use Go mode when a game needs them.

### Rooms and speech

Every script game has the [room director](rooms.md): exits, `room.GoTo` and [open borders](rooms.md#open-borders) work without a call. The hero needs a `RoomTraveler` for them, and a `CameraTarget` for the camera to follow it.
Every script game also runs the scripts of its objects (the [behaviors](scripting.md#behaviors)) in the root; see [`scripts.objects`](game-config.md#scripts) to change the stage.
Call `engine.Rooms(engine.RoomConfig{...})`, at most once, only to change its settings; `engine.Rooms()` is the defaults.
The hooks name a function of a script library with `engine.Func(library, name)`:

```go
engine.Rooms(engine.RoomConfig{
	Default: "fade",
	Out:     0.3, // seconds covering; negative is none
	In:      0.3, // seconds uncovering
	OnEnter: engine.Func("global/lib/rooms", "Enter"),
	OnLeave: engine.Func("global/lib/rooms", "Leave"),
})
```

```go
// global/lib/rooms/rooms.gs
package rooms

func Enter(from, to, spawn string) {
	if to == "cave/cave" {
		sound.PlayMusic("global/music/cave.ogg")
	}
}

func Leave(from, to string) {
	print("leaving", from, "for", to)
}
```

| Field | Type | Meaning |
| --- | --- | --- |
| `Default` | string | The transition of exits and `room.GoTo` calls that name none (default `"fade"`) |
| `Out`, `In` | seconds | Default durations of covering and uncovering; zero keeps the engine default, negative is none |
| `Slide` | seconds | How long the view slides at a border with [`"slide"`](rooms.md#open-borders); zero is 0.5, negative is none |
| `EffectEase` | seconds | How long a room's [layer effects](worlds.md#a-rooms-own-effects) take to change at an open border; zero is 0.5, negative is at once |
| `KeepSimulating` | bool | Leaves `Simulate` running during transitions and slides |
| `OnEnter` | `engine.Func` | Called as `f(from, to, spawn)` after each swap, before the travelers are placed |
| `OnLeave` | `engine.Func` | Called as `f(from, to)` when the travelers leave a room |
| `OnLoad`, `OnUnload` | `engine.Func` | Called as `f(id)` after a room has loaded and right before it unloads: the places to bring back and to save state that the room does not [remember](rooms.md#rooms-that-remember) itself. With [open borders](rooms.md#open-borders) rooms load before the hero reaches them |

`OnEnter` also runs, with an empty `spawn`, when the hero walks across an open border; nothing is placed then.
A hook runs as a script call, with every host call of a system (`room.*`, `sound.*`, `camera.*`).
`main` runs before any library is loaded, so `engine.Func` only checks that its first argument is a library path; the function is looked up when the hook runs.
A library that is not loaded, a missing function or a wrong number of parameters is reported then, with the position of `engine.Func` in `game.gs`, and the transition goes on.
`Spawn` and `OnError` of `room.Config` stay in Go.

#### Transitions

`engine.Transition(name, shader)` registers a room transition drawn by a post shader (`room.Shader`) under `name`, for `RoomExit.Transition`, `room.GoToWith` and `RoomConfig.Default`.
It may come before or after `engine.Rooms`.
[`game.json`](game-config.md#transitions) can define transitions too, and there each one can have its own times.
The shader gets the frame, the last frame of the old room and the progress: see [shader transitions](rooms.md#a-shader).

```go
engine.Transition("dissolve", "global/fx/dissolve.kage")
engine.Rooms(engine.RoomConfig{Default: "dissolve", Out: 0.05, In: 0.7})
```

| Error | When |
| --- | --- |
| `engine.Transition: argument 1: the transition needs a name` | The name is empty |
| `engine.Transition: argument 1: "fade" is built in` | The name is `fade` or `cut` |
| `engine.Transition: argument 2: "<key>" is not a shader: want a .kage asset key` | The key does not end in `.kage` |
| `engine.Transition: argument 1: transition "<name>" is already defined` | The name was registered before |
| `engine.Transition: game.json:<line>:<col> defines the transition "<name>" too; keep one of them` | Both files define it |

`engine.Speech(engine.SpeechConfig{...})` installs [speech](speech.md) with `Bus` (default `engine.BusVoice`; the zero bus means it too), `Volume`, `Voices` and `Buffer` (seconds).
`Reverb`, `Sink` and `OnError` stay in Go.

### Rendering, camera and sound

```go
engine.YSort(10, true)
light := engine.Group(engine.GroupConfig{From: 20, To: 21, Blend: engine.BlendMultiply, Clear: rgba(40, 40, 70, 255)})
engine.PostPass(engine.Pass{Shader: "global/shaders/light.kage", Params: list{0.6}, Extra: list{light}})
engine.Bloom(engine.BloomConfig{Threshold: 0.6})
engine.CameraRig(engine.CameraConfig{Mode: engine.FollowSmooth, SmoothTime: 0.15, Bounds: rect(0, 0, 1600, 900)})
engine.Volume(engine.BusMusic, 0.7)
```

| Call | Sets |
| --- | --- |
| `engine.YSort(layer, on)` | Whether the render layer sorts by Y ([rendering](rendering.md)) |
| `engine.Group(engine.GroupConfig{...})` | A [layer group](post-processing.md): `From`, `To` (layers), `Shader` (asset key), `Params`, `Blend` (`engine.BlendNormal`, `BlendAdditive`, `BlendMultiply`, `BlendScreen`, `BlendSubtract`, `BlendLighten`, `BlendErase`), `Clear` (a color), `SampleBelow`, `NoComposite`. Returns the group's post target. For a layer of a world, write the [`effect`](worlds.md#layers) in its file instead |
| `engine.PostTarget(scale)` | An offscreen image for passes (1 is the screen size, 2 half). Returns its target |
| `engine.PostPass(engine.Pass{...})` | A pass of the post chain: `Shader` (asset key, required), `Params`, `Off`, `Src`, `Extra` (up to 3 targets), `Out` (`engine.TargetChain` or a `PostTarget`) |
| `engine.Bloom(engine.BloomConfig{...})` | The engine's bloom: `Threshold`, `Strength`, `Radius`, `Src` |
| `engine.FinalPass(engine.Pass{...})` | The pass at window resolution; only `Shader`, `Params` and `Off` apply; once |
| `engine.PostFade(color)` | The fade color the chain starts with; zero alpha is no fade |
| `engine.CameraRig(engine.CameraConfig{...})` | The [follow camera](camera.md): `Mode` (`engine.FollowDefault`, `FollowSmooth`, `FollowDeadZone`, `FollowSpring`, `FollowLookAhead`), `SmoothTime`, `DeadZone` (half size), `DeadZoneOn`, `SpringFrequency`, `SpringDamping`, `LookAheadOn`, `LookAheadDistance`, `LookAheadTime`, `LookAheadMinSpeed`, `Bounds` (`rect(x, y, w, h)`), `TeleportDistance`, `Shake` (`engine.ShakeConfig{MaxOffset, MaxAngle, Frequency, Decay, Exponent, InBounds, Off}`); once |
| `engine.Volume(bus, v)`, `engine.Master(v)` | Mixer volumes ([audio](audio.md)); `bus` is `engine.BusSFX`, `BusMusic`, `BusUI`, `BusVoice` or another bus up to 7 |
| `engine.TimeScale(v)` | The game's time scale at the start; scripts change it with `time.SetScale` |

Times are in seconds, and `Params` is a list of up to four numbers (the shader's `Params` vec4; missing ones are 0).
Targets are ints: `engine.TargetChain`, `TargetFrame`, `TargetPrevious`, the value of `engine.Group` or of `engine.PostTarget`.
A pass may only name groups and targets made by calls before it, and the chain runs passes in the order of the calls.
Shaders load into the global scope when the engine is set up; a shader that is missing or fails draws the pass unchanged, as in Go.
These calls set the start; scripts change the camera and sound later with `camera.*` and `sound.*`.

## Editing

[Weakpixel Studio](https://github.com/weakpixel/studio) opens a script game without Go: it downloads the editor files of the release that the project pins ([edit visually](../start/editing.md)).

The [level editor](editor.md) runs the same `main` and runs the script systems in Play.
The first room is not started, because the editor opens its own file.
To build the editor files from source, build `wpix-runtime` with `-tags editor`.

### The level editor as a program

A release has the level editor of script games as a program, `wpix-level-editor_<os>_<arch>`, next to [`wpix-editor`](editor.md#wpix-editor).
It is made for pictures and for [`wpix mcp`](../tools.md#mcp); to edit a game by hand, use the studio.

```bash
wpix-level-editor --open caves/caves.world.json#hall --shot build/hall.png
wpix-level-editor --open caves/caves.world.json#hall --play --shot build/play.png --shot-at 60
wpix-level-editor --open caves/caves.world.json#hall --play --script shots.gs --shots build/shots
wpix-level-editor --open global/prefabs/lamp.prefab.json --shot build/lamp.png --shot-max 400
```

| Flag | Meaning |
| --- | --- |
| `--open <key>` | The world or prefab to open. `#room` opens one room with its objects; a world without it is the overview, which shows the tiles and pictures of every room, without objects |
| `--play` | Starts Play in it |
| `--shot` and its flags | A picture, [as for the game](dev-tools.md#from-the-command-line), without the marks of the editor |
| `--script`, `--shots` | A [script from outside](script-from-outside.md); it needs `--play` |

The folder of the game is the last argument, the current folder without one.
`wpix run --world` with `--room` shows the same room as a player sees it. The editor shows all of it, and prefabs.
From a checkout of the engine, `go build -tags editor -o build/wpix-level-editor ./tools/wpix-runtime` builds the program.

## Go mode

A Go game can load a `game.gs` too: `scriptgame.ReadSource` and `scriptgame.Load`, then `Config`, `Setup` and `Start` on the `game.Engine` it builds, and it adds its own Go systems after `Setup`.
