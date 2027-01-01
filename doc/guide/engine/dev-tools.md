# Development tools

`game.Engine` has a few features for developing a game rather than playing it: an opt-in startup screen, a per-frame log, a timing page, screenshots, and the `Tool` hook that the level editor is built on. A game turns each on in its [`Config`](engine.md#config).

## Startup screen

With `Config.Startup` set, the game shows a startup screen from its first frame until the initial assets have loaded, and for at least 5 seconds even when loading is faster. nil, the default, shows none. A project made with `wpix new --go` turns it on in its `main` (not in its tests or editor build), and a script game shows it unless [`game.json`](game-config.md) says `"startupScreen": false`.

```go
// The default: the Weakpixel engine image on a dark background.
cfg.Startup = &game.StartupConfig{}

// Replace the default, or add screens before or after it.
cfg.Startup = &game.StartupConfig{
	MinDuration: 3 * time.Second,
	Screens: []game.StartupScreen{
		{Path: "boot/splash/studio.png", Background: color.White},
		game.WeakpixelScreen(),
		{Draw: loadingBar, Duration: time.Second},
	},
}

func loadingBar(dst *ebiten.Image, s game.StartupState) {
	w := dst.Bounds().Dx()
	if s.Total > 0 {
		w = w * s.Ready / s.Total
	}
	vector.FillRect(dst, 0, float32(dst.Bounds().Dy()-8), float32(w), 8, color.White, false)
}
```

| `StartupConfig` field | Meaning |
| --- | --- |
| `NoSkip` | Input does not skip a screen. |
| `Screens` | The screens, shown in order. Empty means `[]StartupScreen{WeakpixelScreen()}`. |
| `MinDuration` | Minimum time of every screen without its own `Duration`. 0 means 5 s. |
| `Ready` | `func(*Engine) bool`: an extra condition for the end, checked after the initial load is done. |

| `StartupScreen` field | Meaning |
| --- | --- |
| `Image` | The picture, scaled to fit the window (aspect kept, centred, linear filtering). |
| `Path` | A PNG or JPEG that `New` reads from `Config.FS` (or the library, `boot/` and `global/` included) and shows like `Image`. A file that fails is reported through `OnAssetError` and the screen is left out. |
| `Draw` | `func(dst *ebiten.Image, s StartupState)`: draws the screen itself into a window-sized image, cleared to `Background`. `StartupState` has `Screen`, `Screens`, `Elapsed`, `Duration`, `Ready`, `Total` (initial-load progress) and `Alpha`. |
| `Duration` | Minimum time on screen, fades included. 0 means `MinDuration`. |
| `Background` | Fills the window around the image. nil means black. |
| `Fade` | Length of the fade in and of the fade out, from and to black. 0 means 250 ms, negative means none. |

Exactly one of `Image`, `Path` and `Draw` must be set; `New` panics with `game: startup screen <i>: set one of Image, Path or Draw` otherwise.

**Timing.** Each screen fades in, holds and fades out, and stays up for at least its `Duration`. The minimum is per screen, so two 5 s screens take at least 10 s. Earlier screens advance on time alone; the last one stays up until the initial load is done (and `Ready`, if set, returns true), then fades out. Time is simulation time (the sum of tick lengths), so the screen does not run down in a hidden browser tab.

**The initial load** is done when the boot load of `global/` (`e.Boot()`), the global scope and every room loaded so far are done and those rooms have spawned. A failed asset or room counts as done (its error went to `OnAssetError`), so the screen never waits for something broken. Start the loads in a `Start` hook or a system's `Init`: game systems do not run while the screen is up, so a load started in a system's first `Run` comes after the screen. Use `Ready` for anything else.

**Skipping.** Unless `NoSkip` is set, a key, mouse button, touch or pad button ends the current screen early. A key held since launch must be released first. Skipping never skips loading: on the last screen, a press before the initial load is done ends the screen as soon as loading finishes.

**While it is up**, `e.StartupActive()` is true. The game's systems in `StageInput` to `StagePost` do not run; the engine's own stages do, so assets commit, maps spawn and music plays. Nothing of the game is drawn: the screen is drawn at window resolution in `DrawFinalScreen`, without the post chain. The tick in which the last screen ends runs the whole schedule, so gameplay starts then. Afterwards the screen's images are freed and a tick costs one nil check.

**Not shown** when `Config.Tool` is set (the editor). Tests that tick an Engine should leave `Startup` nil, or their systems wait for the screen.

**Cost.** The default image is a 720x720 JPEG of about 50 KB, embedded in every binary that references `WeakpixelScreen`, which `New` does and decoded on first use. In a browser, the [web shell](web.md#the-web-shell) starts the game at the "Click to start" click, so the screen runs in view.

## Frame log

To find stutter, set `Config.FrameLog` to a path, or run any engine game with `WPIX_FRAMELOG=frames.csv` (the config field wins). The engine then writes one CSV row per `Draw` and flushes it on `Close` (and every 120 frames, so a crash loses little). It is a debug tool: it allocates and does file I/O. If the file cannot be created, the engine logs the error and runs without it.

| Column | Meaning |
| --- | --- |
| `frame`, `t_ms` | Draw counter and milliseconds since the first Draw |
| `draw_gap_ms` | Time since the previous Draw (a spike is a late or dropped frame) |
| `ticks` | `Update`s that ran since the previous Draw (normally 1 at 60 Hz; 0 or 2+ is a hitch) |
| `since_update_ms`, `alpha` | Time since the last `Update` ended, and the interpolation alpha the draw used (clamped to 0..1) |
| `update_ms`, `draw_ms` | CPU time of the last `Update` and of this `Draw` (the render calls only; Ebiten submits the GPU work later) |
| `cam_x`, `cam_y`, `cam_prev_x`, `cam_prev_y` | The camera's `Pos` and its position at the start of the tick (`PrevPose().Pos`) |
| `view_x`, `view_y` | The interpolated camera position the frame was drawn at |
| `gc` | Number of completed GC cycles (a step between rows is a GC during that frame) |
| `fps`, `tps` | `ebiten.ActualFPS` and `ebiten.ActualTPS` |
| `origin_x`, `origin_y` | Where the frame drew the world origin, in logical pixels, through the view as drawn (`Camera.PixelSnap` included) |
| `scroll_x`, `scroll_y` | Change of `origin_x`/`origin_y` since the previous row: how far the frame scrolled the world (0 in the first row) |
| `assets_ms` ... `audio_ms`, `other_ms` | Time of each stage of the last `Update`, in [tick order](engine.md#tick-order) (`render_prepare_ms` for `render-prepare`), and of the rest of `Update` outside the stages; a row without a tick repeats the last tick's values, as `update_ms` does |

Reading it: while the camera follows a steady walk, `scroll_x`/`scroll_y` should be the same from row to row (with `PixelSnap` and a whole zoom, the same whole number of pixels). A step that is 0 or twice the others is what the eye sees as a stutter or a jump; look for a `ticks` of 0 or 2+, a `draw_gap_ms` spike or a `gc` change in the same or the previous row. [`framelog`](../tools.md#framelog) lists these rows for you: `wpix framelog frames.csv`.

## Timing

`SetStatsOverlay(game.StatsTiming)` (or `Config.StatsOverlay`) turns the stats overlay into a timing page: how long each part of a tick took, so a slow frame points at a stage and a system.

```text
ms per tick, last 1s        avg    max
update                     2.31   4.10
draw (per frame)           1.02   3.40
  assets                   0.05   0.30
  ...                      one line per stage, in tick order
  other                    0.02   0.05
slowest systems
simulate pause/enemies     0.80   1.20
input player input         0.10   0.20
```

- `avg` is the average per tick over the last finished second (`TPS` ticks; per frame for `draw`), `max` the worst tick in it. The page changes once a second, so it can be read.
- A stage line includes the `Commands` the stage applies at its end. `other` is `Update` outside the stages: the `Tool`, scene changes, the startup screen, screenshots.
- `slowest systems` are the six game systems (and the engine's input system, tweens and follow camera) with the highest average, as `stage scene/name`: the name given to [`AddSystem` or `AddRunner`](engine.md#tick-order), and the scene unless it is the root. Systems of the engine's own stages and the runners added with `AddExtract` and `AddAudioRunner` count in their stage only. A system that runs several scripts, such as `script.Behaviors()`, is one line.
- The engine records while the page is shown or the [frame log](#frame-log) is open. Otherwise it costs one branch per stage and per system; recording reads the clock once per system and stage and allocates nothing. Drawing the page allocates a few strings per frame, like the render page.
- `draw` is the engine's `Draw` up to the overlay, not the overlay itself. The GPU work Ebiten submits later is not measured.
- In a browser, `time.Now` comes from `performance.now`, which browsers coarsen (often to 0.1 ms or more), so one tick of a short system reads as 0 or one step. The averages over a second are still meaningful.

## Screenshots

`Engine.Screenshot` saves what the game shows as a PNG. Call it on the game goroutine, for example from a system that reacts to one of the game's own [input actions](input.md):

```go
e.Screenshot(game.ShotRequest{}) // the next frame, into ./screenshots
e.Screenshot(game.ShotRequest{Scale: 3, Done: func(r game.ShotResult) {
	if r.Err != nil {
		log.Print(r.Err)
	}
}})
```

A request is served by the next `Draw`, inside the real frame: the engine never renders an extra one, so the PNG is the frame the player saw. Requests queue; several in one frame share one readback per target and scale. While the [startup screen](#startup-screen) is up, they wait until it is gone.

| `ShotRequest` field | Meaning |
| --- | --- |
| `Target` | `game.ShotGame` (default): the logical frame at `Config.Width` x `Config.Height`, with layer groups, post passes and `PostChain.Fade`. `game.ShotWindow`: the frame as the window shows it, at window resolution, with the final pass (or Ebiten's default scaling) and the letterbox bars of `IntegerScale`. Pixel-art captures want the first; a final-pass effect such as CRT only shows in the second. |
| `Scale` | Enlarges a `ShotGame` capture by a whole multiple (1..8, 0 means 1) with nearest-neighbour filtering. Ignored for `ShotWindow`. |
| `MaxSize` | Scales the picture down, in its shape and with a smooth filter, until its longer side has at most this many pixels; a smaller picture stays as it is. 0 means the full size. For pictures as large as a window; pixel art loses its single pixels. |
| `KeepAlpha` | Keeps the frame's alpha. By default the PNG is opaque: the frame over black, as the window shows it. |
| `Path` | The file to write natively (folder created, file overwritten). Empty means a new name in `Config.Screenshots.Dir`. |
| `ID` | An opaque tag echoed in `ShotResult.ID`; the editor protocols use it to match answers to requests. |
| `Done` | Receives the `ShotResult` on the game goroutine at the start of a later `Update` (or in `Close`). Without `Done`, the engine logs the file written or the error. |

A capture never contains the stats overlay or anything a [development tool](#the-tool-hook) draws in `DrawFinal` (an editor's selection, markers and outlines, a tool's grid and panels). Debug shapes and touch controls are part of the frame and are captured.

`ShotResult` has `Path` (the file written, `""` when none was), `PNG` (the encoded image), `ID`, `Width`, `Height`, `Tick` (the number of `Update`s before the frame) and `Err`. `Screenshot` never panics: an unknown target, a scale outside 1..8, a negative `MaxSize` or an image larger than 4096 pixels (or Ebiten's lower device limit, `ebiten.MaxImageSize`) on a side are reported in `Err`.

Where the PNG goes (`Config.Screenshots`):

| Build | Default |
| --- | --- |
| Native | A file. `Dir` (default `screenshots`, relative to the working directory, created on first use) and the name `screenshot-YYYYMMDD-HHMMSS-<tick>.png` in local time; an existing name gets `-2`, `-3` before `.png`. |
| Browser | A download with the same name. `Dir` and `Path` are ignored and `ShotResult.Path` stays empty. |

`Screenshots.Sink func(game.ShotResult) error` replaces both: it receives every successful capture (with `PNG`, without `Path`) on the game goroutine before `Done`, and a returned error becomes `Err`. `Engine.SetScreenshotSink` sets it later. Editors use it to send captures to their host: under the [level editor and the tools](../../design/editor-protocol.md#protocol) the game never writes a file.

### From the command line

`wpix run`, `wpix-runtime`, `wpix-editor` and the level editor of script games save a picture and quit:

```bash
wpix run --shot build/start.png
wpix run --world caves/caves.world.json --room hall --shot build/hall.png --shot-at 1,60
wpix-editor assets/global/fx/fire.fx.json --shot build/fire.png --shot-max 800
```

| Flag | Meaning |
| --- | --- |
| `--shot <file.png>` | The picture: the logical frame (`game.ShotGame`). An existing file is overwritten |
| `--shot-at <ticks>` | The tick, 1 (the default) for the first one after the initial load. With several, such as `1,60`, the files are `hall-1.png` and `hall-60.png` |
| `--shot-max <pixels>` | `MaxSize` |
| `--timeout <duration>` | The longest time it may take, `60s` by default |
| `--show` | Runs the game as usual, with its window, sound and startup screen, to watch it |

Without `--show` the run is hidden: no visible window, no sound, no input from the devices, no startup screen, and assets finish in the tick that loads them.
The game stands still while the picture of a tick is taken.
So the same command shows the same state of the game on a slow machine and on a fast one; colors can still differ a little between graphics cards, so don't compare pictures of different machines byte by byte.

The exit code is 0 when every picture was written.
It is 1 when a picture failed, the time was up, the game ended first, or a script game or a tool reported an error.

Linux draws only with a display. On a machine without one, such as a CI runner, put `xvfb-run -a` in front; it needs no graphics card and no sound device:

```yaml
      - name: Take a picture of every start
        run: |
          xvfb-run -a ./wpix run --shot build/start.png
          xvfb-run -a ./wpix run --world caves/caves.world.json --shot build/caves.png
      - uses: actions/upload-artifact@v4
        with:
          name: pictures
          path: build/*.png
```

The [level editor of a script game](script-games.md#the-level-editor-as-a-program) takes pictures of a room or a prefab as the editor shows it, or of Play.

To take the picture when the game reaches a state, and not at a tick you have to guess, use a [script from outside](script-from-outside.md).

A Go game gets the flags of `wpix run` as the variables below, so its `main` needs no change, as long as it ends with an exit code when `ebiten.RunGame` returns an error.
In a browser, take the picture with the tool that drives it, as in [web.md](web.md#pictures-of-a-page).

### Hotkey and environment variables

`Config.Screenshots.Key` (an `input.Key`, zero for none) is a development hotkey: every press, the edge from up to down of the raw key state, takes one `ShotGame` capture (`KeyTarget` picks `ShotWindow` instead). It needs no input action and works in any game. It also works while a [development tool](#the-tool-hook) pauses the game; keys the tool's own UI used never reach it. `game.DevScreenshotKey()` is F12, or F9 in a browser, which keeps F12 for its developer tools. The [starter project](../tools.md) turns it on, and so do the `wpix-editor` tools.

Without code changes:

| Variable | Effect |
| --- | --- |
| `WPIX_SCREENSHOT_KEY` | A key name such as `F12`: turns the hotkey on. A `Key` set in code wins. |
| `WPIX_SCREENSHOT_AT` | Comma-separated tick numbers, counted from the first tick after the startup screen and the initial load. Each takes one `ShotGame` capture of exactly that tick. |
| `WPIX_SCREENSHOT_DIR` | Overrides `Config.Screenshots.Dir`. |
| `WPIX_SCREENSHOT_FILE` | The file of the `WPIX_SCREENSHOT_AT` captures (tick 1 without it), with the tick in the name when there are several. |
| `WPIX_SCREENSHOT_MAX` | Their `MaxSize`. |
| `WPIX_SCREENSHOT_QUIT` | `1`: quit after the last `WPIX_SCREENSHOT_AT` capture was written. `Update`, and so `ebiten.RunGame`, returns an error when one failed or did not come. |
| `WPIX_SCRIPT` | The path of a [script from outside](script-from-outside.md), which ends the game. Its pictures go to `WPIX_SCREENSHOT_DIR`. |
| `WPIX_TIMEOUT` | With `WPIX_SCREENSHOT_QUIT` or `WPIX_SCRIPT`, the longest time until then, such as `60s`. |
| `WPIX_HIDDEN` | `1`: the hidden run described above, with or without captures. `game.IsHidden()` reports it. |

A bad value is logged and ignored. They work for every program built on `game.Engine`, the `wpix-editor` tools included.

### Host variables

A native program that drives an editor build or a `wpix-editor` tool (the [MCP server](../tools.md#the-game) does both) sets these instead of a browser page; `editor/host`, `editor/bridge` and the native `wpix-editor` read them. The names are constants of `editor/hostlink`. They share no name with the variables above, and unset they change nothing.

| Variable | Effect |
| --- | --- |
| `WPIX_BRIDGE` | `host:port` of the host's TCP listener. The editor bridge connects to it, sends `WPIX_BRIDGE_TOKEN` and a newline, then speaks the [editor protocol](../../design/editor-protocol.md#protocol) as JSON lines. `wpix-editor` connects the same way and speaks the [tool protocol](../../design/tool-protocol.md); the file to open stays its argument. When the host closes the connection the game or tool quits. A host that cannot be reached is logged and the editor runs plain. |
| `WPIX_BRIDGE_TOKEN` | The secret the game sends first; the host refuses a connection that does not present it. |
| `WPIX_STAGE` | `world` or `prefab`: the editor stage. `wpix-editor` ignores it. |
| `WPIX_PATH` | The asset key of the first file. `wpix-editor` ignores it. |
| `WPIX_HEADLESS` | `1`: no visible window, no sound, no input from the devices. Needs `WPIX_BRIDGE` (the game or tool ends with the connection). Screenshots work where the machine has a display; on a Linux machine without one (`xvfb-run -a` gives it one) nothing is drawn and a screenshot is answered with an error. |

Costs: a frame without a request does no extra work and allocates nothing. A capture frame copies the frame once on the GPU and waits for the GPU to finish it (`ReadPixels`), one stall on the game goroutine. The PNG is encoded and written on another goroutine; natively that keeps the frames that follow smooth, in a browser (one thread) the encode takes time from them. `ShotWindow` runs the final pass a second time.

## The Tool hook

`Config.Tool` attaches a `game.Tool`, an interface for development tools such as a level editor. The engine only calls it; a game without a tool links no tool code and pays one nil check per `Update` and `Draw`.

| Method | Called |
| --- | --- |
| `Init(e)` | Once, at the end of `New`. |
| `Input(src) input.Source` | Once, in `New` before `Init`, with the device source. The router reads the returned source, so a tool can hide the clicks its own UI used. |
| `Tick(e) TickMode` | At the start of every `Update` (after the first one's `Start` hooks). |
| `DrawFinal(e, screen)` | At the end of `DrawFinalScreen`, after the final pass, in window pixels. |

`Tick` returns `game.TickRun` (normal tick), `TickPause` or `TickStep` (one full tick, then the tool returns `TickPause` again). A paused tick skips the game stages and still runs the engine's own, so the paused scene keeps drawing, with live sprites, and the shader `Time` keeps advancing (unless the tool clock stands still, below); [what runs when](engine.md#what-runs-when) has the full table. `Engine.ToolPaused()` reports the mode of the current tick.

A runner that implements `game.EditRunner` (`RunsWhilePaused() bool`) and returns true keeps running in the game stages while the tool pauses, in its place among the other runners (not in `simulate` while `Engine.Hold` is active). It is asked when the schedule is built and whenever the scene stack changes. Use it for setup and presentation work an edited scene needs (placing the hero once the world has spawned), never for simulation; it has no effect without a tool.

A tool may also implement `game.DrawGate` (`DrawFrame(e) bool`) to skip frames: `Draw` calls it once per frame and, when it returns false, leaves the screen as it is. Ebitengine then keeps showing the last frame and, after a few skipped frames, stops presenting and calling `DrawFinalScreen`. The engine draws anyway while the startup screen is up or a capture waits for a frame, and does not ask then. Skipped frames only keep their image when the screen is not cleared between frames, so whoever runs the game calls `ebiten.SetScreenClearedEveryFrame(false)` (`editor/host.Run` does); a drawn frame fills the whole screen first. The interface is checked once, in `New`. The editor uses it to draw only after a tick that changed the picture ([pacing](editor.md#pacing)).

`Engine.FrameChanged()` tells a gate whether a `Draw` now would show something new: the render queue of the last `Update` differs from the last drawn one item by item, or the camera, background, `Post().Fade` or window size changed, or an asset finished loading or reloaded since (an image can change behind the same handle). A frame that depends on time is always new: an item with a shader, a post-processing pass or a final pass (their `Time` uniform moves every tick). It is true before the first drawn frame. With a gate set, `Draw` keeps a copy of the queue for it (no allocation once its capacity has grown); it costs about one copy of the queue per call.

`Engine.ToolTime()` is the tool clock, the tool's input to the game [clock](engine.md#time): a `*game.ToolTime{Scale float32; Paused bool; Step int}` that only tools write, typically from `Tick`. `Scale` multiplies the game's time scale (0 means 1); `Paused` stops the clock; each count of `Step` runs one paused tick at `Scale`, and the engine counts it down. While it stands still, every stage sees a zero delta: sprite clips keep their frame (one set or loaded meanwhile shows its frame at its time), animated tiles keep theirs, particles stay where they are and no emitter spawns, tweens and the follow camera stop, and the shader `Time` uniform stays at its value. `FrameChanged` then compares items with a shader and the post chain's passes and final pass by value, so a scene that stands still reports no change. It never changes the game's own `TimeScale()`. The editor pauses it in edit mode with Animate off and while Play is paused ([pacing](editor.md#pacing)); the `fx` tool drives it for play, step and speed, and seeks with the `particles.Seek` resource.

`Engine.SetLayout(render.Layout{Width, Height, Integer})` replaces the logical resolution of `Config` and returns the one before, for a tool that works at the size of its window and plays the game at the game's own. Systems see the new size in the same tick; the frame whose image still has the old size is skipped. It panics with `game: SetLayout: width and height must be positive`.

`Engine.WindowToLogical(p)` maps a window pixel (`ebiten.CursorPosition` as a tool sees it, and the space `DrawFinal` draws in) to logical pixels, the input of `Camera().ScreenToWorld`. It inverts the transform of the last `DrawFinalScreen` (the identity before the first frame). `Engine.LogicalToWindow(p)` is its inverse, for drawing over a world position in `DrawFinal`. The level editor core built on this hook is [`editor`](editor.md).
