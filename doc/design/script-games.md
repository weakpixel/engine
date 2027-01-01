# Script-only games

Design of games made of goscript only: package [`scriptgame`](../../game/scriptgame/doc.go) and the command [`wpix-runtime`](../../tools/wpix-runtime/main.go).
The guide is [script-games.md](../guide/engine/script-games.md).

## Decisions

- **`main` describes, then the engine starts.**
  `game.gs` is `package main` with `func main()`, run once on a fresh VM with an instruction budget before the engine exists.
  A script cannot touch a half-built engine, and the editor runs the same `main` and skips `Start`.
- **The `engine` namespace is a setup API.**
  Its functions follow the Go API they map to and write into a `Game` description.
  Config literals (`engine.PhysicsConfig{...}`, `engine.SceneOptions{...}`) are goscript host types that wrap the real Go structs field by field; a field left out keeps the default.
  Go callbacks are not offered, because a script call per contact is slow.
- **The first bad call stops `main`.**
  The VM adds the position of the call to a host error, and the engine namespace adds the function name; only whole-description problems (no `Start`) are collected.
- **Every setup a Go `main` does is a call, if it is data or a named script function.**
  Rooms, speech, layers, layer groups, the post chain, the follow camera, the mixer and the time scale each map one call to one Go call, applied in call order by `Setup`.
  Shaders are asset keys loaded into the global scope at `Setup`.
  Group and target values are the `render.TargetID` ints they become, because `Setup` runs the calls on a new engine in the same order: the describer counts groups and targets (three per `Bloom`) and checks a pass against what exists before it.
  The config type of `PostPass` is `engine.Pass`, since a goscript name cannot be a function and a type at once.
  `engine.CameraConfig` flattens the parts of `camera.Rig` (`SmoothTime` is `Rig.Smooth.Time`) so a literal needs no nested types; `Shake` stays nested because it has many fields.
- **Every script game has the room director.**
  A Go game chooses its packages, but a script game cannot leave one out of the build, and a world without the director ignored its exits and open borders without a word.
  `finish` adds the install step when `main` did not call `engine.Rooms`, so the call only changes settings.
  In the editor the director is installed but enters no room, so `room.Current`, `Prop` and `TileAt` fall back to `Engine.ActiveRoom` there.
- **Room hooks are named script functions.**
  `engine.Func(lib, name)` keeps the library, the name and the position of the call (`goscript.Call.Pos`), because the libraries load only after `main` ran.
  The hook calls `script.Runtime.CallFunc` at the transition and reports a missing library or function, or a wrong arity, with that position through `Runtime.Report`.
  The hooks get the room ids and spawn only, not the `game.Room`: a script uses `room.*` calls.
- **Callbacks per frame or per contact stay in Go**: physics and collision callbacks, `room.Config.Spawn`, speech `Sink` and `Reverb`, and every `OnError`.
- **`scriptgame` imports no Ebiten itself and no editor code.**
  `Load` gives the description, `Config` maps it onto `game.Config`, `Setup` installs the script runtime and adds systems and scenes in call order, and `Start` adds the runner that loads the first room.
  The engine builds its frozen action table from the configured bindings file before it creates the input router; the legacy action calls still supply a table when the file has no action declarations.
  A Go game can use the same calls and add Go systems after `Setup`.
- **`wpix-runtime` keeps one `ebiten.Game` that holds the current engine.**
  A restart builds a new engine from the new `game.gs` and `game.json`, swaps it in and closes the old one, so the window stays.
  A version that fails to load is printed once, the old engine keeps running, and the modification times of the files are remembered so the error is not repeated.
- **`game.json` is data beside the description, not a layer over it.**
  Package `gameconfig` parses it with positions, `scriptgame.Load` puts it into the `Game` before `main` runs, and everything after the load knows only the `Game`.
  A setting in both files is an error with both positions, because with a winner an edit in the other file would do nothing without a word.
  The describer collects these conflicts, so moving a game's settings shows every line that is left over at once.
  It is not a part of `.weakpixel.json`: that file belongs to the tools and does not ship.
  `gameconfig` imports only `jsonedit`, so a host can edit the file without Ebiten.
- **A chosen room is an argument of the load, not of the game.**
  `scriptgame.Source.Start` carries the room of `wpix-runtime --world`; it wins over `engine.StartWorld`, which such a run does not need, and the player keeps it for every restart.
  The flags are not an environment variable, because an older runtime refuses an unknown flag but would ignore a variable and open the wrong room.
- **The hero is fetched, not made.**
  Most rooms have no hero, since it walks in from another one or the [script of the world](world-script.md) spawns it.
  `room.Rooms.StartDirect` enters the chosen room as the game would, and the director takes a missing hero from the world's default room.
  The room the game starts in is not searched: its hero belongs to another world.
- **`engine.DirectRun()` lets a game leave out its title screen.**
  It is true for a chosen room and in the level editor, and only the game knows which of its systems stand in the way.
- **`package main` is reserved.**
  `script/kinds.go` rejects it in behaviors and libraries; goscript itself gives the package clause no meaning.
- **`project.Load` stops at a folder with a `game.gs`**, like at a `go.mod`, so a script game never reads the settings of an enclosing folder.
- **The editor build is native and reads `game.gs` from disk.**
  How the browser editor receives the text of a `game.gs` outside the asset root is decided with the Studio.

## Releases

Someone without Go makes, runs and ships a script game with the downloads of one GitHub release.

How a release is made, its assets and `tools/release/build.sh` are in [releases.md](releases.md).

- **A script project pins its engine in `.weakpixel.json`** (`engine`, `v` plus a semantic version).
  `wpix new` writes the version the `wpix` was built as (`-ldflags -X`, or the module version under `go run ...@version`; a checkout has none).
  A project with a `go.mod` ignores the key.
- **`release` downloads and caches.**
  `Ensure(version, asset)` fetches the asset and the release's `checksums.txt`, compares the SHA-256 sum, writes to a temporary file and renames it, so a cached file is whole and is used offline without a network call.
  `EnsureWeb` unpacks the web zip the same way.
  `WPIX_RELEASE_URL`, `WPIX_CACHE` and `WPIX_RUNTIME` override the source, the cache folder and the runtime.
  Binaries downloaded by `wpix` carry no quarantine mark, so macOS runs them unsigned.
- **`wpix run` runs the pinned runtime, or `go run .` in a Go project.**
  With `--web` it serves the unpacked web build with the dev server, which also serves `game.gs` and `game.json` and publishes their changes under these keys on the change stream.
- **`wpix-runtime` finds its game in three ways.**
  A folder argument, the working folder when it has a `game.gs`, and otherwise the folder of its own executable (the exported layout: packed library, no hot reload).
  In the browser it reads `game.gs`, `game.json` and the library over HTTP (`websource.go`, the `httpfs` module); only a page opened with `?dev` listens to the change stream, so an exported site makes no requests for changes.
  One `source` interface hides the three behind the player.
- **`wpix export` writes the packs next to the program, not inside it.**
  The program stays a plain file, and code signing and macOS bundles remain possible later.
  Everything that can fail runs before the folder is written.
  A site always gets a `game.json`, because a web host may answer a missing file with something else than 404.
- **`wpix eject` adds `go.mod`, `main.go` and `editor.go`** that load `game.gs` and `game.json` through `scriptgame`, and refuses a folder that has a `go.mod`.
- **`engine.Mapping(name)` is in the setup namespace.**
  A script game cannot push an input mapping any other way, so without it no binding would be active.

### The editor files

A release also carries what a host needs to edit a script project without a Go toolchain: the level editor of the script game and the tool editors, as browser modules.

- **`game.gs` reaches the browser editor through the host page.**
  `hostlink.GameScript` reads the page field `gameScript`, and `host.Page.GameScript` carries it; `gameConfig` is the same for `game.json`, announced by the capability `game.config`.
  Like `assetList`, `god` and `initial` it is a page field and not a message, so `hostlink.Version` stays 1 and an engine that predates it opens no script game.
  The host sends the current text and reloads the page when one of them changes, except for [post effects](#live-post-effects); the editor build watches nothing.
- **`wpix-runtime` has a js editor main** (`main_editor_js.go`, tags `editor` and js).
  It builds the same `host.Game` as the native editor main, through one `hostGame` over the script text, and takes the assets from the host page.
  A `game.gs` that fails to load shows no game: the page connects with an empty game and sends every error, with its position, as an `error` message right after `ready`.
  A world opened on that page is answered with an error, because the empty game has no asset files.
- **Two more release assets, `wpix-editor_level.zip` and `wpix-editor_tools.zip`**, each with `game.wasm` and the `wasm_exec.js` of the toolchain that built it.
  The `editor-level` zip is `wpix-runtime` built with `-tags editor` for js/wasm.
  The tools zip is `tools/wpix-editor` for js/wasm: the prefab stage, sheets, animations and effects.
  `build.sh editor` builds both through `go run ./tools/release/editor-files`, and the release workflow runs it.
- **`release.EnsureEditor(version)` returns the unpacked folders** (`editor-level` and `editor-tools` in the cache), downloaded and checked like `EnsureWeb`.
  `release.EditorFromSource(engineDir)` builds the same files with the same code (`release.BuildEditorFiles`) into `<engineDir>/build/editor-source/`; a host selects it with `WPIX_ENGINE_DIR`.
  `release` imports only the standard library, so programs in other modules can use it.
- **The native level editor is `wpix-level-editor_<os>_<arch>`**: `wpix-runtime` built with `-tags editor` for the desktop.
  `wpix mcp` runs it for a script game, as Go games have their own editor build; `release.LevelEditor` and `release.ToolEditor` download it and `wpix-editor`, or build them from the checkout of `WPIX_ENGINE_DIR`.
  The MCP server knows the engine's components from the GOD files in its own program (package `godspecs`) and those of the script libraries from their source, because a script game has no generated GOD files.
- **A release needs no compatibility table.**
  Both editors send `version` and `capabilities` in `ready`; the level editor of a script game adds `game.script`, which a host reads before it puts `game.gs` on the page.
  A host refuses a version it does not know and gates each feature on a capability.
  Releases before this protocol are not supported.
- **`tools/release/editor-smoke.cjs` checks the files** in headless Chromium behind a fake host page (`make editor-smoke`): `ready` with `game.script`, the world opens, Play runs a script system, a broken `game.gs` or `game.json` reports its positions, and the tool editor's `ready` carries its capabilities.

### Live post effects

A host can change `post` of `game.json` without a new page, so the world, the camera, the selection and Play stay.

- **The host sends `postEffects` with the list, written as in the file.**
  The capability is `game.post-live`, and `effects` is `[]` when the file has no `post`.
  The list goes through the parser of the file (`scriptgame.ParsePost`) and then to `Engine.ReconfigurePost` ([effects by name](post-processing.md#effects-by-name)).
  A list with problems answers `error` and changes nothing.
- **`gameconfig.Compare` decides between the message and a new page.**
  It compares two parsed files, so formatting is no change, and it says whether only `post` differs.
  A file that does not parse needs a new page, which reports the problems with their positions.
- **It is a message about the state of the game, not an edit.**
  The host has already changed the text of `game.json` and owns it.
- **A page whose game failed to load does not have the capability.**
  Only a new page can repair it, also when `post` was the problem.
- **The capability comes with its handler** (`Bridge.OnPostEffects`), because only a build that reads `game.json` can take the list.

## Not built yet

- Imports of script libraries in `game.gs`, setting system fields from `game.gs`, scene enter and exit hooks from scripts.
- Script calls that change the post chain, groups, layers, the fade or the time scale at run time; `game.gs` sets only their start.
