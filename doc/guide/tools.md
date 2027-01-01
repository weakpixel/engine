# Tools

The engine's command-line tools are subcommands of one command, `wpix`. It runs with `go run`, so nothing needs installing. The commands below run from the repository root; from another module, use the full import path (`go run github.com/weakpixel/engine/tools/wpix gen`).

| Command | Does |
| --- | --- |
| [`wpix gen`](#gen) | Generates Game Object code and the package's GOD file from `+game:*` markers |
| [`wpix doc`](#doc) | Merges the GOD files of a project into one GOD, or documents them as HTML or Markdown |
| [`wpix script`](#script) | Goscript tools, currently formatting `.gs` files with `wpix script fmt` |
| [`wpix anim`](#anim) | Validates and creates `*.anim.json` animation definitions |
| [`wpix assets`](#assets) | Checks, lists, catalogs and packs an asset library |
| [`wpix tileset`](#tileset) | Packs a texture atlas of differently sized sprites into a uniform-tile sheet and a Tiled tileset |
| [`wpix schema`](#schema) | Writes JSON Schemas for the game's JSON files, so editors complete and check them |
| [`wpix framelog`](#framelog) | Summarizes a frame log and lists the frames that stutter |
| [`wpix serve`](#serve) | Serves a browser build for development and pushes asset changes to the open page |
| [`wpix new`](#new) | Creates a script game, or with `--go` a Go module that runs, tests, builds for the browser and opens in the level editor |
| [`wpix run`](#run) | Runs the game project in a folder: a script game on the downloaded `wpix-runtime`, a Go game with `go run .`; `--web` serves it to a browser |
| [`wpix test`](#test) | Runs the tests of a script game, without a window |
| [`wpix export`](#export) | Writes the folder that ships a script game: for a platform, or a static web site |
| [`wpix eject`](#eject) | Turns a script game into a Go module that runs the same `game.gs` |
| [`wpix mcp`](#mcp) | Serves the project to an AI agent over the Model Context Protocol: components, presets and features, assets, worlds and prefabs |
| `wpix help [command]`, `wpix version` | Lists the commands or shows one command's usage; prints the module version |
| [`wpix-runtime`](engine/script-games.md) | Runs a script-only game: a folder with `game.gs` and `assets/` (its own command, `tools/wpix-runtime`; `wpix run` and `wpix test` download and start it) |
| [Editors](#editors) | Weakpixel Studio and `wpix-editor` |

Every subcommand exits 0 on success, 1 on errors in the input and 2 on a usage error. The commands are built on [Cobra](https://github.com/spf13/cobra): flags are GNU style (`--long`, and `-o` where a command has an output file), may stand before or after the arguments, and a single-dash long flag such as `-format` is a usage error. `wpix help <command>` (or `<command> --help`) lists a command's flags. Shell completion scripts are not provided.

## Installing wpix without Go

A [release](https://github.com/weakpixel/engine/releases) has one `wpix` binary per platform (`wpix_linux_amd64`, `wpix_darwin_arm64`, `wpix_windows_amd64.exe`, ...). Download it, make it executable and put it on your `PATH`; nothing else is needed to make, run and ship a [script game](engine/script-games.md). Releases are not signed: macOS asks to confirm a downloaded binary once (System Settings, Privacy and Security, Open Anyway, or `xattr -d com.apple.quarantine wpix`), and Windows SmartScreen shows "More info", "Run anyway". The programs `wpix` downloads itself carry no such mark.

Every command except `wpix new --go`, `wpix eject` and the Go tools needs no Go.

### Environment variables

| Variable | Does |
| --- | --- |
| `WPIX_RUNTIME` | Path of a local `wpix-runtime` binary. `wpix run` and `wpix export` use it instead of downloading the pinned release (engine development, CI) |
| `WPIX_CACHE` | The folder downloaded releases are kept in, `<version>/` below it; default `weakpixel/engine` in the user cache folder (`os.UserCacheDir`) |
| `WPIX_RELEASE_URL` | Base URL of the releases, `<base>/<version>/<asset>`; default `https://github.com/weakpixel/engine/releases/download`. For a mirror, or tests |
| `WPIX_ENGINE_DIR` | An engine checkout. A host that edits script projects (the Studio) builds the editor files from it, into `build/editor-source/` below the checkout, instead of downloading them, and so does `wpix mcp` in a script project. It needs Go |

A downloaded file is checked against the release's `checksums.txt` before it is kept, and a cached file is used without the network. A `wpix` built from a checkout has no version and cannot download: set `WPIX_RUNTIME`, or run `go run ./tools/wpix-runtime`.

## Using it in a game

`go run github.com/weakpixel/engine/tools/wpix <command>` always works and uses the engine version in your `go.mod`. To type less, register it once as a Go tool and call it as `go tool wpix`:

```sh
go get -tool github.com/weakpixel/engine/tools/wpix
go tool wpix doc
```

The `//go:generate` lines below also work as `//go:generate go tool wpix gen` once the tool is registered.

## gen

```go
//go:generate go run github.com/weakpixel/engine/tools/wpix gen
```

Put the directive in a package that declares `+game:*` markers, run `go mod tidy` once (the generator needs `golang.org/x/tools`) and `go generate`. It writes `zz__gen.go` next to the sources and the package's GOD file into the project's specs folder as `<group>.god.json` (`god.specs` of [`.weakpixel.json`](project-file.md), found by walking up from the package directory), or, without that key, into `build/god` below the module root (build output: it stays out of git, and a fresh clone needs `go generate` once before an editor shows the game's own components). `zz__gen.god.json` files from earlier versions next to the sources are removed. A package with functions marked `+script:export` also gets `zz__script.go`, their binding for scripts ([scripting](engine/scripting.md#exporting-go-functions)). It removes stale files it wrote earlier, and refuses to overwrite another package's file in the specs folder (two packages with the same group). Problems are reported all at once as `file:line:col: message`. Markers and the generated API: [Game Object API](god/api-game-object.md). The JSON file: [GOD](god/game-object-definition.md#2-god-json-schema).

```go
//go:generate go run github.com/weakpixel/engine/tools/wpix gen --scripts
```

`wpix gen --scripts` writes the GOD file of the components and resources that script libraries declare: it reads every library file under the asset root (`assets.root` of `.weakpixel.json`), `<package>/lib/<name>/*.gs` and `lib/<name>/*.gs`, and writes their `+game:component` and `+game:resource` structs as `scripts.god.json` (`"package": "scripts"`) in the specs folder, or removes that file when no library declares either. A component's schema is the one the generator writes for the equivalent Go struct. Every problem is reported, `file:line:col: message`: a field type a component cannot have, a library file whose package clause is not its folder's name, a key two libraries declare. `wpix new` puts the line next to `wpix gen`.

## doc

`wpix doc` merges the GOD files of a project into one GOD or one document.

```sh
go run github.com/weakpixel/engine/tools/wpix doc                       # docs from .weakpixel.json: god.specs -> godDoc.out/index.html
go run github.com/weakpixel/engine/tools/wpix doc --format god          # merged project GOD -> god.out
go run github.com/weakpixel/engine/tools/wpix doc ./...                 # god-doc.html (without a .weakpixel.json)
go run github.com/weakpixel/engine/tools/wpix doc -o docs.md ./...      # Markdown
go run github.com/weakpixel/engine/tools/wpix doc --split -o docs ./... # Markdown, one file per group
```

- Defaults come from the project's [`.weakpixel.json`](project-file.md) (found by walking up from the working directory); flags and inputs override them.
- Inputs are GOD files (`*.god.json`), directories (searched recursively) or patterns ending in `...` (default: `god.specs`, else `build/god` when it exists, else `./...`). A walk skips merged GOD files that `--format god` wrote (`"generator": "wpix doc"`); named explicitly, they are read. The filesystem is walked directly, so no module loading happens and nested modules are included. Below the root of a search, `vendor`, `testdata`, `node_modules` and directories starting with `.` or `_` are skipped; a root named explicitly is always searched. An input that matches no file is an error.
- All inputs are merged: components, features and presets by key. Identical definitions (docs ignored) collapse into one; a different definition under the same key is an error naming both files (`b.god.json: component g.C differs from the one in a.god.json`). An `objects` array of a GOD file from before object classes left the GOD is ignored. All problems are reported at once.
- The document has an index of all component types by key, each with its Go type, whether it is [internal](god/features.md#internal-components) and the features that add it, the [resources](engine/scripting.md#declaring-a-resource-in-a-library) of script libraries, and the features and presets. A field of a [`+game:enum`](god/game-object-definition.md#enums) type has the type `enum (A, B, ...)` and lists each value with its name and doc. A field with a [`+game:default`](god/game-object-definition.md#defaults) shows `Default: <value>` in its description (an enum by constant name). Output is deterministic.
- `--format html|md|god` (default: from the `-o` extension, `.md`/`.markdown` is Markdown, `.god.json` is god, else HTML), `-o file` or `--output file` (`-` is stdout; default `index.html`/`god.md` in `godDoc.out`, else `god-doc.html`/`god-doc.md`; for `god`, `god.out`, which it then requires), `--title text`. `--split` (Markdown only) makes `-o` a directory (default `godDoc.out`, else `god-doc/`) holding `index.md`, `components.md` and, when there are any, `resources.md` and `features.md`.
- `god` writes the merged GOD: the [GOD layout](god/game-object-definition.md#2-god-json-schema) without `package`, with `"generator": "wpix doc"`.
- HTML is one self-contained file (inline CSS and JS, no network); the filter box, the Components tab and the light/dark toggle are optional enhancements. The page follows the browser's color scheme until the user toggles it; the choice is kept in `localStorage`. Markdown is GitHub-flavoured with tables.
- Only `version` 0 files are read; regenerate others with `wpix gen`.

## script

`wpix script` groups tools for goscript. The core language's Go API is documented from its source comments and examples in the [goscript package reference](https://pkg.go.dev/github.com/weakpixel/engine/goscript).

### fmt

```sh
go run github.com/weakpixel/engine/tools/wpix script fmt
go run github.com/weakpixel/engine/tools/wpix script fmt systems/movement.gs
go run github.com/weakpixel/engine/tools/wpix script fmt systems/
```

`fmt` formats `.gs` files in place with Go's formatter. With no paths, it searches the current directory recursively. Explicit directories are also searched recursively, and non-`.gs` files found during a search are skipped. Explicit file paths must end in `.gs`. Formatting checks Go syntax, not the goscript language subset. Errors name the affected path.

## anim

```bash
go run ./tools/wpix anim validate chars/player.anim.json [more.anim.json ...]
go run ./tools/wpix anim create --file chars/player.json [-o chars/player.anim.json | -o -] [--force]   # --file is also -f
```

`validate` checks a definition against its Aseprite sheet with the loader's rules; `create` writes a starter definition. Output, levels and flags: [Animation: wpix anim](engine/animation.md#tooling-wpix-anim).

## assets

```bash
go run ./tools/wpix assets check   [--json] [root]
go run ./tools/wpix assets ls      [--ignored] [root]
go run ./tools/wpix assets catalog [root] [-o file|-]
go run ./tools/wpix assets pack    [root] [-o out]          # default build/assets
go run ./tools/wpix assets keys    [root] [--pkg name] [-o file|-]
go run ./tools/wpix assets embed   [root] [--pkg name] [--var name] [--tags constraint] [-o file|-]
```

`check` reports missing references, [collision categories](engine/collision.md#names) that a collider reacts to and nothing has, old collision fields, shaders of its [transitions](engine/game-config.md#transitions) that do not exist, rooms and tilesets that do not fit [the tile grid](engine/worlds.md#the-tile-grid) of their world, case mismatches, rooms using each other's files, bad names and oversized textures (`check --json` prints the findings as JSON for editors); `catalog` and `pack` write the catalog and the packed build (`pack -o` must be empty or missing, default `build/assets`); `keys` writes optional Go constants for the keys ([generated keys](engine/asset-library.md#generated-keys-optional)); `embed` writes the `go:embed` file of the library without the files `.assetignore` ignores, and `ls --ignored` lists those files ([ignoring files](engine/asset-library.md#ignoring-files)). `<root>` may be left out when [`assets.root`](project-file.md) is set. Exit codes 0 ok, 1 errors, 2 usage. Details: [Asset library: wpix assets](engine/asset-library.md#wpix-assets).

## tileset

```bash
go run ./tools/wpix tileset from-atlas [-o out.png] [--tile WxH] [--columns n] [--margin n] [--spacing n] [--align center|topleft|bottomleft] [--image atlas.png] [--name s] <atlas.xml>...
```

`from-atlas` reads one or more packed Starling/ShoeBox `TextureAtlas` (`<SubTexture>` XML plus its PNG) and writes a PNG in which every sub-texture sits in a cell of one size, plus a Tiled JSON tileset (`.tsj`) next to it. Load the `.tsj` as a [tileset](engine/tiled.md) or open it in Tiled. To use the sub-textures as they are, trimmed and by name, load the XML itself as an [atlas](engine/asset-kinds.md#textureatlas-xml); convert it when you need a tileset or the atlas has rotated sub-textures.

- The cell is the largest frame of the atlas unless `--tile` sets it. A sub-texture larger than the cell is an error, never cropped. Smaller ones are placed by `--align` (default `center`; frames that already fill the cell are unaffected), the rest of the cell is transparent. Trim offsets (`frameX`/`frameY`) are honoured.
- Tile ids follow the order of the XML. Each tile has a string property `name` with its sub-texture name, to find a tile again after packing.
- `--columns` (default 16, at most the tile count), `--margin` and `--spacing` (default 0) set the grid. `-o` or `--out` (default `<atlas>.tiles.png`) must end in `.png`; the tileset is written as `<out>.tsj`, named by `--name` (default the output name without `.png`). The PNG is non-premultiplied RGBA.
- The image is `--image`, else the XML's `imagePath` next to it, else the XML's name with `.png` (exports often name a stale `imagePath`).
- Rotated sub-textures (`rotated="true"`, or a frame that is the rect with width and height swapped, which ShoeBox writes without the flag) are turned back upright, counter-clockwise (the atlas stores them clockwise). Errors (a sub-texture larger than the cell, a rect outside the image, a frame that does not hold the pixels) are reported all at once with the sub-texture name. Only PNG is read. Several atlases (`from-atlas *.xml`) are converted one by one, each to its own `<atlas>.tiles.png` and `.tsj`; `-o`, `--image` and `--name` then are errors, and a failing atlas does not stop the others (exit 1). Quoted patterns are expanded by the tool. Exit codes 0 ok, 1 errors, 2 usage.

## schema

```bash
go run ./tools/wpix schema [-o dir] [god inputs...]   # -o is also --out
```

Writes `<kind>.schema.json` (JSON Schema draft-07) for `anim`, `atlas` (TexturePacker), `bindings`, `game` ([`game.json`](engine/game-config.md)), `library`, `weakpixel` (`.weakpixel.json`), and `prefab` and `world`. The first six have a fixed shape; `prefab` and `world` come from the project's GOD files: every registered component is a property of `components` with its field types, `x-enum` names, asset kinds and doc comments, no component is required, and an object with `prefab` takes overrides. A `world` ([world](engine/worlds.md)) describes the document's fields and its rooms' objects, which are a prefab's objects plus `layer`; the cross references (layer, tileset and room ids, tile counts) are checked by the engine when it loads, not by the schema. Point your editor's JSON Schema setting at the files. The GOD inputs are files, directories or `./...` patterns as for `wpix doc`, default `god.specs` of [`.weakpixel.json`](project-file.md), else `./...`; without GOD files `prefab` and `world` are skipped. Output folder: `-o`, else `schema.out`, else `build/schema`. The files are generated: don't edit them.

## framelog

```bash
WPIX_FRAMELOG=/tmp/frames.csv go run .   # play, then quit
go run ./tools/wpix framelog [--skip 60] /tmp/frames.csv
```

Reads a [frame log](engine/dev-tools.md#frame-log) and prints the frame count, histograms of the draw gaps (whole milliseconds) and of the ticks per frame, then one line per hitch with its reasons:

| Reason | Meaning |
| --- | --- |
| `N ticks` | the frame ran 0 or 2+ `Update`s instead of 1 |
| `late`, `early` | the draw gap is above 1.5x or below 0.75x the median |
| `gc` | a GC cycle finished during the frame |
| `scroll S, around E` | while the world scrolls, the frame's scroll step differs from the median of the 5 frames on each side by more than max(1 px, E/4) |

`--skip` drops the first rows (default 60, about one second), where window creation and asset loading make every frame late. A cut-off last line (the game was killed while writing) is ignored with a note. Logs from before the scroll columns are read without the scroll check. A log with the [stage columns](engine/dev-tools.md#frame-log) adds to each hitch line the `Update` time and the slowest stage of that tick, such as `update 9.50 (simulate 8.50)`; older logs leave it out. Exit codes: 0 ok, 1 unreadable or unparsable log, 2 usage error.

## serve

```bash
go tool wpix serve [--addr :8080] [--assets <dir>] <dir>
```

Serves `<dir>` (the page and `game.wasm`) at `/` and the `--assets` directory at `/assets/`, both with `Cache-Control: no-cache`. It polls the asset tree every 250 ms (modtime and size) and sends the keys of new, changed and removed files, slash-separated and relative to the asset directory, as server-sent events on `/_weakpixel/changes`: one `data: {"paths": [...]}` per batch, the [change-event format](https://github.com/weakpixel/asset/blob/main/doc/guide.md#change-events) `httpfs.WatchChanges` reads. The game side is `httpfs.WatchChanges` and `game.Config.AssetChanges` ([hot reload](engine/assets.md#hot-reload)). A browser cannot list directories, so `/assets/assets.catalog.json` is answered from a scan of the asset directory on every request, unless the directory has its own catalog; a file added while the page is open shows after a reload of the page. `make web-dev` of a new game runs it. Exit codes: 0 ok, 1 the server failed, 2 usage error.

## new

```sh
wpix new [flags] <dir>
```

Creates a **script game** in `<dir>`: no Go, nothing to install but `wpix`. It writes the files and runs `git init` (skipped with `--no-git`, or when `git` is not installed). With `--go` it creates a [Go module](#new---go) instead.

| Path | What |
| --- | --- |
| `game.json` | The [game's settings](engine/game-config.md): title, window, screen, input and the first room |
| `game.gs` | The rest of the [game's description](engine/script-games.md#gamegs): the `walker` system |
| `.weakpixel.json` | [Project settings](project-file.md): `engine`, the release of the engine this `wpix` belongs to (`wpix run` downloads that version), and `assets.root` `assets` |
| `assets/` | The [library layout](engine/asset-library.md#the-layout): `global/lib/walker/walker.gs` (a [script system](engine/scripting.md) that walks the player by the `move` action, faster with `run`), `global/input/player.bindings.json`, `global/sprites/player.png` (a placeholder the tool draws) and the first world `start/start.world.json` |
| `README.md`, `.gitignore` | The commands and files; ignores `build/` |
| `.mcp.json`, `.claude/skills/weakpixel-mcp/SKILL.md` | Registers [`wpix mcp`](#mcp) for Claude Code (`wpix` must be on the `PATH`), and a skill that tells the agent how to use it. A script game has no editor package, so the game and tool tools are not available |

A `wpix` built from a checkout has no release version: the project file then has no `engine` key, `wpix new` says so, and `wpix run` needs `WPIX_RUNTIME`. Exit codes: 0 ok, 1 an existing file or a failed `git init`, 2 a usage error. `--module`, `--replace` and `--no-run` belong to `--go` and are usage errors without it. Existing files are never overwritten: if any file the tool would write exists, it names every one and writes nothing.

| Flag | Default | Does |
| --- | --- | --- |
| `--go` | off | Creates a Go module instead |
| `--force` | off | Writes into a directory that is not empty |
| `--no-git` | off | Skips `git init` |

### new --go

```sh
go run github.com/weakpixel/engine/tools/wpix@latest new --go [flags] <dir>
```

Creates a game module in `<dir>` and makes it ready to open: it writes the files, then runs `git init`, `go mod tidy`, `go generate ./...` and `go build ./...` in it. The new module requires the engine at the version the tool runs as (a pseudo-version of `main` under `@latest`, a release tag under `@v0.1.0`) and registers the tool, so every other command runs there as `go tool wpix <command>` at that version.

| Flag | Default | Does |
| --- | --- | --- |
| `--module path` | the base name of `<dir>` | The module path |
| `--replace path` | none | Adds `replace github.com/weakpixel/engine => <path>` (absolute) for a local engine checkout. Required when the tool runs from a checkout (`go run ./tools/wpix new --go`), where its version is unknown |
| `--force` | off | Writes into a directory that is not empty. Existing files are never overwritten: if any file the tool would write exists, it names every one and writes nothing, with or without `--force` |
| `--no-git` | off | Skips `git init` (it is also skipped, with a note, when `git` is not installed) |
| `--no-run` | off | Only writes the files: no `git init`, `go mod tidy`, `go generate` or `go build` |

All problems with the flags are reported at once. Exit codes: 0 ok, 1 an existing file or a failed step (its output is printed), 2 a usage error.

What it creates:

| Path | What |
| --- | --- |
| `go.mod` | The module, requiring the engine, with `tool github.com/weakpixel/engine/tools/wpix` |
| `.weakpixel.json` | [Project settings](project-file.md): `god.specs` `build/god` (the default), `god.out` `build/god/project.god.json`, `godDoc.out` `build/god-doc`, `assets.root` `assets`, `editor.snap` `pixel` |
| `main.go` | Opens the window and runs the game (not in the editor build). `-assets <dir>` reads loose files with hot reload, `-pack <dir>` writes the [packed build](engine/asset-library.md#packs) |
| `assets.go`, `assets_web.go` | The asset library: embedded, or packs over HTTP in the browser build with the `webassets` tag |
| `editor.go` | The [editor build](engine/editor.md#making-a-game-editable) (`-tags editor`) on `editor/host` |
| `main_test.go`, `editor_test.go` | The game and the editor build ticked without a window: the player walks, the editor opens the room |
| `game/` | Package `game`: `game.go` (settings, input actions, `AddSystems`, `EnterFirstRoom`), `components.go` (a `PlayerControl` component and a `Player` Game Object), `player-system.go`; `zz__gen.go` is generated |
| `<god.specs>/<group>.god.json` | Generated by `go generate` |
| `assets/` | The [library layout](engine/asset-library.md#the-layout): `global/input/player.bindings.json`, `global/prefabs/player.prefab.json`, `global/sprites/player.png` (a placeholder the tool draws), and the first world `start/start.world.json`, which places the player prefab |
| `web/index.html` | The [web shell](engine/web.md) |
| `Makefile` | `run`, `dev` (loose assets, hot reload), `generate`, `test`, `check`, `doc`, `web`, `web-packed`, `web-dev` (browser build with hot reload), `editor`, `serve`, `clean` |
| `README.md`, `CLAUDE.md` | What each file is and the commands; short notes for coding agents that point to this guide |
| `.gitignore` | Ignores `build/` and `*.wasm` |
| `.mcp.json`, `.claude/skills/weakpixel-mcp/SKILL.md` | Registers [`go tool wpix mcp`](#mcp) for Claude Code, and a skill that tells the agent how to read and edit documents, run the game and drive the editor tools through it |

The first world is `start/start.world.json` in the package `start`. `game.AddSystems` installs the [room director](engine/rooms.md) and `game.EnterFirstRoom` enters its room `start`, which mounts the package first (at once from embedded files, after its pack is mounted in the `webassets` build); the editor build does not call it, because the editor opens the world itself.

## run

```sh
wpix run [--web] [--addr :8080] [dir]
wpix run --world <key> [--room <id>] [--spawn <name>] [dir]
wpix run --shot <file.png> [--shot-at <ticks>] [dir]
wpix run --script <file.gs> [--shots <folder>] [dir]
```

Runs the game project in `dir` (default: the working folder).

- **A script game** (a `game.gs`, no `go.mod`) runs on the `wpix-runtime` of the engine version that `engine` in [`.weakpixel.json`](project-file.md) pins. The first run downloads it into the cache and checks its checksum; later runs work offline. The window opens with hot reload of `game.gs`, `game.json` and the assets (see [script games](engine/script-games.md)). Standard input, output and error go through, and the runtime's exit code is the command's.
- **`--world`** (script games, in a window) opens the game in that world instead of its own first one, in the room `--room` (else the world's default room) and on the spawn point `--spawn`; see [running a chosen room](engine/script-games.md#running-a-chosen-room). It needs an engine release whose `wpix-runtime` has these flags.
- **`--shot`** saves a picture of the game and quits, without a visible window or a sound device. It works with `--world` and for a Go game, not with `--web`, and needs an engine release after v0.7.2; [the flags and exit codes](engine/dev-tools.md#from-the-command-line).
- **`--script`** runs a goscript file with the game that is not part of it: it takes pictures when a state is reached and ends the game; see [a script from outside](engine/script-from-outside.md).
- **A Go game** (a `go.mod`) runs with `go run .` in `dir`; its exit code is passed on as 1 when it fails (`go run` reports any failing program that way).
- **`--web`** (script games) downloads the web build of that release, unpacks it into the cache and serves it with [`wpix serve`](#serve)'s server, with the project's `game.gs`, `game.json` and assets at the page's base. It prints the address with `?dev` added; open that. Saved changes of `game.gs` and `game.json` restart the game in the open page, and changed assets reload in place. The same page without `?dev` (a static server, as in an [export](#export)) never asks the server for changes.

Exit codes: 0 ok, 1 failure (a download that fails or does not match its checksum, a `game.gs` that fails to start), 2 a usage error (not a game folder, `--web` or `--world` on a Go game, `--shot` or `--script` with `--web`, `--room` without `--world`).

## test

```sh
wpix test [--run <regexp>] [--shots <folder>] [-v] [--json] [dir]
```

Runs the tests of the script game in `dir` (default: the working folder): the functions `TestName(t)` in its `*_test.gs` files. [Tests of a script game](engine/script-tests.md) explains how to write them.
They run on the `wpix-runtime` of the engine version that the project pins, downloaded as for [`wpix run`](#run), each test in a new game without a window. The release must be newer than v0.7.0.

- **`--run`** runs only the tests whose function name matches the regular expression.
- **`--shots`** saves the [pictures of `t.Shot`](engine/script-tests.md#take-pictures) in the folder and lists the files. It needs a display and an engine release after v0.7.2.
- **`-v`** also lists the tests that passed, and what they printed.
- **`--json`** writes one object per line, for editors and other tools: `event` is `start`, `pass`, `fail`, `skip` or `end`, with `package`, `test`, `key` and `line` of the test, `problems` (each with `key`, `line`, `col`, `message`, `callers`), `log`, `seconds`, and `shots`, the picture files. The last line is always `end`, with the counts `passed`, `failed` and `skipped` or a `message` why nothing ran; output without it is of a run that broke off. Go programs read it with `testreport.Read` (package `support/testreport`).

Exit codes: 0 all tests passed, 1 a test failed, a file does not compile or no test was found, 2 a usage error (not a game folder, a Go game, a bad `--run`).

## export

```sh
wpix export --target <target> [-o <dir>] [dir]
```

Writes the folder that ships the script game in `dir`. Targets are `linux_amd64`, `linux_arm64`, `darwin_amd64`, `darwin_arm64`, `windows_amd64`, `windows_arm64` and `web`. The programs come from the release that `engine` pins, so an export needs no compiler for any target.

| Target | The folder holds |
| --- | --- |
| a platform | the `wpix-runtime` of that platform, named after the project folder (`.exe` on Windows), `game.gs`, `game.json` if there is one, and `assets/`, the [packed library](engine/asset-library.md#packs) (a catalog and one pack per group) |
| `web` | `index.html`, `wasm_exec.js`, `wpix-runtime.wasm`, `game.gs`, `game.json` (an empty one if the project has none) and the packed `assets/`: a static site for any file server ([web](engine/web.md)) |

The exported program runs from any working folder: with no folder argument and no `game.gs` in the working folder, `wpix-runtime` uses the folder of its own executable. It reloads nothing. The packs sit next to the program, not inside it, so it stays a plain file for code signing and app bundles. The output is `build/export/<target>/` below the project, replaced on every run; with `-o` the folder must not exist or be empty, and nothing is overwritten. `WPIX_RUNTIME` ships a local `wpix-runtime` binary for a platform target.

`wpix assets check` problems stop the export before anything is written. Exit codes: 0 ok, 1 failure, 2 a usage error (an unknown target, a Go project).

## eject

```sh
wpix eject [--replace <engine checkout>] [--no-tidy] [dir]
```

Turns the script game in `dir` into a Go module that runs the same `game.gs`: it adds `go.mod` (requiring the engine version `engine` pins, and registering the tools), `main.go` (loads `game.gs` and `game.json` with [`scriptgame`](engine/script-games.md#go-mode) and opens the window) and `editor.go` (the [editor build](engine/editor.md)), then runs `go mod tidy`. `game.gs` and `assets/` stay; add the game's Go systems in `main.go` after `Setup`. The module is named after the folder. It refuses a folder that already has a `go.mod`, and never overwrites a file. The project file keeps its `engine` key, which a project with a `go.mod` ignores. Exit codes: 0 ok, 1 failure, 2 a usage error.

## mcp

```sh
go tool wpix mcp [--project dir] [--game dir] [--tags editor,...]
```

An [MCP](https://modelcontextprotocol.io) server on stdin and stdout for an AI agent such as Claude Code. It serves one client until stdin closes. stdout carries only protocol messages; diagnostics go to stderr. It speaks the protocol revision 2026-07-28 (stateless: no handshake, `server/discover`, the version in each request's `_meta`) and, for older clients, 2025-11-25 and 2025-06-18 through `initialize`. It offers tools only: no resources, prompts or subscriptions. It is written on the standard library; no MCP SDK is linked.

Register it in a Go game made by [`wpix new --go`](#new) (in a script game the command is `wpix mcp`):

```sh
claude mcp add weakpixel -- go tool wpix mcp
```

or with a `.mcp.json` at the project root:

```json
{
  "mcpServers": {
    "weakpixel": {"command": "go", "args": ["tool", "wpix", "mcp"]}
  }
}
```

`wpix new` writes it, with the command of the project's kind (`wpix mcp` for a script game), and a Claude Code skill (`.claude/skills/weakpixel-mcp/SKILL.md`) that tells the agent how to work with the tools.

| Flag | Default | Does |
| --- | --- | --- |
| `--project dir` | the working directory | Where the lookup of [`.weakpixel.json`](project-file.md) starts. The project root is the folder of that file, else the Go module root |
| `--game dir` | `editor.game` | Package of the editor build that `game_start` builds and runs; without either, the nearest `package main` at or above the opened document |
| `--tags list` | `editor.tags`, else `editor` | Build tags of that build |

The server reads:

- **The GOD** from `god.specs` (else every `*.god.json` below the project root) and the `godspecs/` folder of the engine module the project uses (`go list -m github.com/weakpixel/engine`), so engine components a room adds are known even when the game's own GOD files do not list them. It reloads the files when one changes. A script game has no such files: the server knows the components of its own engine version, and reads those of the [script libraries](engine/scripting.md#script-libraries) from their source.
- **The asset library** at `assets.root`, else the first folder at or up to three levels below the project root that holds a `global/` folder or a `library.json`.

Tools. The project and document tools only read; the edit tools further down change files.

| Tool | Returns |
| --- | --- |
| `project_info` | Project root, asset root, GOD inputs and any load error, editor package, tags, snap mode and the world and prefab grid steps, whether a game runs, warnings about missing settings |
| `list_components`, `describe_component` | Component types by key (`Name` or `group.Name`, optional `group` filter); one type's JSON schema with its `x-editor` hints, the initial value an editor writes, its doc and the features that add it |
| `list_presets` | Presets (key, label, category, doc, features, the component keys an object made from it gets) and features (key, label, category, `oneOf`, requirements, components), optional `group` filter |
| `list_assets` | Asset keys with their kind, filtered by `kind` and `prefix`, at most `limit` (default 200, up to 5000), with the total |
| `check_assets` | The findings of [`wpix assets check`](#assets) |
| `run_tests` | The result of [`wpix test`](#test) in a script game: how many tests passed, failed and were skipped, and each failure with its problems and output; `run` filters by name. With `shots` also the [pictures](engine/script-tests.md#take-pictures) the tests take: the first 8 in the answer, and the files of all |
| `list_documents` | [Worlds](engine/worlds.md) and prefabs with name and object count (a world: the objects of all its rooms, and `rooms`) |
| `read_document` | A world or prefab: its text, the SHA-256 of the text, its objects (index, id, type, prefab) and the problems of the offline checks below. A world gives `layers`, `defaultRoom` and `rooms`, each with its objects (index, id, layer, prefab, components); its problems are those `write_asset_document` checks. `get_object` and the edit tools below take a `room` |
| `get_object` | One object by `id` or `index`; with `merged`, a prefab instance merged over its prefab, and the fields it overrides (`Transform.Pos.X`) |

The offline checks are what the game would reject: the document parses (only `name` and `objects`, known keys in each object), ids are unique, a prefab holds one object, no object has a `class` or `group`, prefab instances expand (missing prefabs, variant cycles), every component key is in the GOD, every value matches its schema, every entity reference (`format: entity`) names an object of the document, and every asset key (`format: asset`) names a file in the asset root of the kind the field takes. Each problem names the object.

### Editing

The edit tools change the file on disk, the way an editor edits its text document: each call reads the current text, changes only the bytes of the edited value (indentation, key order and line ends elsewhere stay, so the git diff is the one or two lines you expect), and writes the file in one step (a temporary file in the same folder, then a rename). They never mutate a running game's state directly: with [a game running](#the-game) on the document, the new text is also sent to it as a `document` message (below); an editor with the file open picks the change up as it picks up any edit of the file. There is no undo in the server: git and the editor's own undo cover that.

An edit is refused, and the file left alone, when its result has a problem the document did not have before. A document that already had problems can therefore still be fixed one problem at a time; the answer lists the problems that remain. Every edit tool answers with `path`, `changed`, the new `sha`, a `diff` (the changed lines) and the remaining `problems`. A tool that takes `expect` (the `sha` of `read_document`) is refused when the file changed since that read, so read-modify-write is safe.

An object is selected by `id`, or by `index` for one without an id. A field is a path such as `["Pos","X"]`; an integer step indexes an array.

In a [world](engine/worlds.md) (`*.world.json`) every object edit tool also needs `room`, the id of the room the object is in; the `path` may name it instead (`forest/forest.world.json#start`). The edit then changes only that room's bytes, and the whole world is checked as `write_asset_document` checks it. Positions are local to the room, and a drawn component's `Layer` is the sublayer offset in the object's band.

| Tool | Does |
| --- | --- |
| `set_component`, `set_field` | Replace a component the object has, or one field of it. On a prefab instance the value is an override; a field inside an array writes the whole array, since overrides replace arrays |
| `add_component` | Add a component the object lacks, with the given value or its initial value. Refuses one it has |
| `remove_component` | Remove a component. Required components are refused. On an instance a component of the prefab is removed by writing `null`; one only the instance added is deleted |
| `set_override`, `revert_override` | Write an override on a prefab instance; remove one (and the objects above it that held only it) so the prefab's value shows again |
| `place_object` | Append an object: a `Transform` at `x`, `y` with the components of a `preset` when given (its features on, then its start values, as the editor creates it), or an instance of a `prefab` that overrides only the position. The id is `<preset or prefab name, else object>-<n>` unless given. `layer`, when given, is written into the drawn components. In a world the record's `layer` is `band`, else the world's `editor.defaultLayer` |
| `set_object_layer` | Move an object of a world room to another of the world's `objects` layers (`path`, `room`, `id` or `index` of an object that has an id, `layer`): writes the record's `layer` only |
| `add_world_layer`, `duplicate_world_layer`, `delete_world_layer`, `rename_world_layer`, `move_world_layer`, `set_world_layer` | Edit a world's layers (`path`, `id`; see below) |
| `rename_room`, `delete_room`, `duplicate_room`, `set_room_name`, `set_default_room`, `set_borders`, `set_world_script` | Manage a world's rooms (`path`, `room`; see below) |
| `set_room_effect` | Set a world room's own effect of a layer (`path`, `room`, `layer`, `effect`; see below) |
| `set_room_image`, `clear_room_layer` | Set a world room's picture of an image layer, or clear its tiles or picture of a layer (`path`, `room`, `layer`; see below) |
| `add_tileset`, `remove_tileset`, `rename_tileset`, `set_world_editor` | Edit a world's tilesets and its `editor` block (see below) |
| `set_world_property` | Set, rename or remove a [custom property](engine/worlds.md#custom-properties) of a world, a room or a layer (see below) |
| `remove_object` | Delete an object. Refused, with the referrers named, while another object refers to its id |
| `set_asset_field` | Set an asset field; the key must exist and be a file of the kind the field takes |
| `create_document` | Create a `*.world.json` with one objects layer `main` and one room `start`, or a `*.prefab.json` with one object: a `Transform`, plus the components of `preset` when given. Never overwrites |
| `write_asset_document` | Replace the whole text of a `*.prefab.json`, `*.world.json`, `*.anim.json` or `*.fx.json` after the engine's own decoder accepts it (a [world](engine/worlds.md) is validated like the engine loads it, and each room's objects against the GOD; an animation definition also needs its sheet to resolve; every `sprite` and `shader` key of a particle effect must name an image or shader in the asset root). Takes `expect` |

The world layer tools change the world as a whole (no `room`) through [`worldmap/worldedit`](engine/worlds.md#editing-the-text), and like every edit tool take `expect` and refuse a result with a new problem:

| Tool | Arguments |
| --- | --- |
| `add_world_layer` | `id`, `kind` (`tiles`, `image` or `objects`), optional `index` (0 is the back, default the front), `name`, `ySort`, `effect`, and `fields`: the other layer members as the document writes them (`tilesets`, required for a tile layer, `collisionCategory`, `dataOnly`, `image`, `repeatX`, `repeatY` and the draw options) |
| `delete_world_layer` | `id`. Deletes the layer's content in every room (cells, a picture, or its objects with the objects attached to them through `Parent`) and the layer's `editor` entries. The answer's `removed` lists, per room, the object ids that went whether the room had `content` of the layer, and whether it had its own `effect` values |
| `rename_world_layer` | `id`, `newId`. Rewrites every reference to the layer |
| `move_world_layer` | `id`, `index` |
| `duplicate_world_layer` | `id`, `newId`, optional `content`. Puts a copy without a display name directly in front of the layer; `content` also copies the rooms' cells or picture and own effects. Objects are never copied |
| `set_world_layer` | `id`, and any of `name`, `ySort`, `effect` and `fields` (`null` removes a member); what is left out keeps its value, and an empty name, false `ySort` or `null` effect removes the field. `id` and `kind` are refused in `fields`: a kind never changes. A tileset that a room's cells use cannot leave a tile layer's `tilesets`, and an `effect` that rooms have their own values for cannot be removed |

The room, room content, tileset and editor tools work the same way:

| Tool | Arguments |
| --- | --- |
| `rename_room` | `room`, `newId`. Rewrites `defaultRoom` and the `Target` of every `RoomExit` of the world that goes to the room (`World` empty); exits from other worlds are not changed |
| `delete_room` | `room`. Deletes the room with its content; the last room is refused, and `defaultRoom` moves to the first room left when it named it. The answer's `danglingExits` lists the exits of other rooms (`room`, `object`, `part`) that still go to it; they stay as they are |
| `duplicate_room` | `room`, `newId`, `x`, `y`. Appends a copy at that top-left corner; its content and objects keep their ids |
| `set_room_name` | `room`, `name`; empty removes it |
| `set_default_room` | `room` |
| `set_borders` | `borders` (`open`, `slide` or `closed`; empty removes it), and optional `room`; without it the world's default ([open borders](engine/rooms.md#open-borders)) |
| `set_world_script` | `script`, the folder of the [world script](engine/worlds.md#the-world-script), such as `caves/lib/setup`; empty removes it |
| `set_room_image` | `room`, `layer` (an image layer), `image` (a png asset key; empty removes the room's picture, so the layer's own shows) |
| `set_room_effect` | `room`, `layer`, `effect`: any of `shader`, `params`, `blend`, `clear`, `sampleBelow` and `glow`, or `off` alone ([a room's own effects](engine/worlds.md#a-rooms-own-effects)). Replaces the room's whole entry for the layer; `null` removes it |
| `clear_room_layer` | `room`, `layer`. Removes the room's cells or picture of a tile or image layer |
| `add_tileset` | `id`, `source` (a `.tsj` or `.tsx` asset key) |
| `remove_tileset` | `id`. Refused while a tile layer lists it; the error names each layer |
| `rename_tileset` | `id`, `newId`. Rewrites the `tilesets` of every tile layer and the `set` of every cell that name it |
| `set_world_editor` | Any of `worldGrid` (a grid, `null` removes it), `defaultLayer` (empty removes it) and `layerGrids` (grids by layer id, `null` removes one). A grid is `{cellSize: {x, y}, origin?: {x, y}}` with positive sides |
| `set_world_property` | `name`, `value` (a string, number or bool; `null` removes the property) and `room` or `layer` for one of theirs instead of the world's. `newName` renames it |

### The game

The game tools run the project's editor build as a child process and drive it over the [editor protocol](../design/editor-protocol.md#protocol), the one Weakpixel Studio speaks. The build is the package of `editor.game` (or `--game`), else the nearest directory with a `package main` at or above the opened document, as in [the project file](project-file.md). `game_start` runs `go build -tags <tags> -o build/wpix-mcp/<name>` in that package, never next to the source, and starts the binary there. **`build/` must be in `.gitignore`** (the generated starter's is; `game_start` warns when it is not). A [script game](engine/script-games.md) has nothing to build: `game_start` runs the native level editor of the engine release that `.weakpixel.json` pins, which the first start downloads. A release without it is refused. Only one game runs at a time; it is stopped when the server ends. The tools run the project's own code only: nothing an agent writes is compiled or executed except through the files it edits.

By default the game opens a window, so the developer sees what the agent does. `headless: true` (or `WPIX_HEADLESS=1` in the game's environment) runs the same build without a visible window and without sound, for CI. `step`, `play` and the edit tools work on every machine. `screenshot` needs a display: on a Linux machine without one, start the server with `xvfb-run -a` in front (`xvfb-run -a wpix mcp`); without it, `screenshot` is refused.

Both sides share the document: an edit tool writes the file and sends the text to the game, which answers whether it applied it. If the game refuses (an unknown component, a value that does not decode), the file is put back as it was and the error, which names the object and component, is the tool's error. The other way, a drag in the game window ends up in the file with the same minimal edits, and a change of the open file by anything else (the developer's editor) is sent to the game within half a second. Other asset files (textures, shaders, sounds, sheets, effects, prefabs) are polled every 500 ms and reported to the game as changed, which reloads them. Code changes need `game_rebuild`: it builds first, and only when that works replaces the running game, with the same document open and the same camera; a compile error is returned (at most 200 lines) and the old game keeps running. In a script game it is the way to load a changed `game.gs` or `game.json`, and an error in them keeps the old game too; changed script libraries reload by themselves.

| Tool | Does |
| --- | --- |
| `game_start`, `game_stop`, `game_rebuild` | Build and start the game on a world, one room of it (`<world>#<room>`) or a prefab (`path`, `headless`); end it (asked to quit, killed after 3 s); replace it by a rebuilt one |
| `game_status` | Running or not, pid, open document, play mode and pause, the game's tick count and scene stack (names, bottom first), the last error the game reported for a document, and how the previous game ended |
| `read_logs` | The game's stdout and stderr, errors it reported over the protocol (stream `bridge`) and the server's own notes (stream `server`). Each line has a sequence number; pass the returned `next` as `since` to read only newer lines. The last 5000 lines are kept, also after the game ended |
| `list_live_objects`, `select_objects` | The objects the game has from the open document and the selection; select by id, `reveal` pans to them (edit mode). Each object has its `id` and, when set, `prefab`, `part`, `layer` (its world layer), `parent` (the object its `Parent` points at) and `components` (its keys, instances expanded, sorted). The `id` (text in the id, case ignored), `layer` and `component` arguments narrow the list, and `total` then counts all objects |
| `play`, `stop`, `step` | Run the open room (worlds only), return to the document's state, run `count` (1 to 600) ticks of the paused game. `step` needs edit mode or a paused play: a running play runs by itself |
| `pause` | Pause (`paused` true, the default) or resume play: the game keeps drawing, its systems stop, `step` advances it, and nothing is reset (`stop` does that). Play mode only |
| `inspect_entities` | Live component values, encoded as the document holds them: every object of the open room, or the `ids` given, only the `components` keys given, with `all` also the entities systems spawned (no id), at most `limit` (default 100; `truncated` says it cut). Works in edit and play mode |
| `send_input` | Hold `keys` (engine key names: `Space`, `A`, `ArrowLeft`), a `mouse` (`x`, `y` in logical pixels, `buttons`, `wheel_x`, `wheel_y`) and a virtual gamepad `pad` (`buttons` as bindings name them: `south`, `start`, `up`; `axes`, `triggers`) for `ticks` ticks (default 1, up to 600) on top of the real devices, then release them. Returns once those ticks ran; in a paused play the input waits for the ticks `step` runs. Play mode only |
| `frame_view`, `get_camera`, `set_camera` | The editor camera |
| `open_document` | Switch to another world, room or prefab of the same stage (a world cannot become a prefab: stop and start again) |
| `reload_assets` | Force a reload of the named asset keys |
| `editor_settings` | Drag snap mode (`pixel`, `grid`, `free`), grid step, whether the grid shows, and collider outlines |
| `screenshot` | A PNG of the running game (`target` `game` or `window`, `scale`, `keep_alpha`) as image content, with its size and tick; `max_size` scales it down to that many pixels on its longer side, which is enough to check a layout and quicker to read; `last` returns the capture the developer took with the hotkey instead. Needs a display; nothing is written to disk |

Environment of the game process (set by the server; see [the engine guide](engine/dev-tools.md#host-variables)): `WPIX_BRIDGE`, `WPIX_BRIDGE_TOKEN`, `WPIX_STAGE`, `WPIX_PATH`, `WPIX_HEADLESS`. The server listens on `127.0.0.1` only, and the game must present the token. The game runs with the editor package as its working directory, as `go run` from there would.

Safety: no tool runs code an agent supplies: no shell, no scripts, no `go run` of other packages (`game_start` builds the configured editor package only). The edit tools write only the documents and asset files named above, inside the asset root; they delete no file. Every path argument is an asset key (relative to the asset root) or an absolute path inside it; `..`, paths outside the root and symbolic links that lead out of it are refused. A tool's failure (bad arguments, an unknown key, a missing file, a refused edit) comes back as a tool error whose text says what to change. Exit codes: 0 when stdin closes, 1 an unreadable `.weakpixel.json`, 2 usage error.

### Tools

The tool tools open a file in the engine's `wpix-editor`: a particle effect in the fx editor, an animation definition in the animation editor, any other asset in its previewer. They speak the [tool protocol](../design/tool-protocol.md), the one Weakpixel Studio speaks, so they know no tool by name: a tool describes its controls and capabilities, and the agent reads, sets and runs them. A game may run at the same time; only one tool is open at a time, and `tool_open` closes the previous one.

`tool_open` builds `github.com/weakpixel/engine/tools/wpix-editor` from the project's Go module with `go build -o build/wpix-mcp/wpix-editor` (the engine version the module pins, and the Go build cache makes a repeat cheap), then runs it on the file with the project root as its working directory. The module needs the tool (`go get -tool github.com/weakpixel/engine/tools/wpix-editor`, which `wpix new --go` adds). A script game has no module: `tool_open` runs the `wpix-editor` of its engine release, which the first call downloads. The file must exist: create an effect or an animation definition with `write_asset_document` first. A game's own `wpix-editor` (`editor.tools`) is not used, because it exists only as a WebAssembly build.

The tool has a window by default, so the developer sees what the agent does. `headless: true` shows no window: state, `tool_set` and `tool_invoke` work on every machine, and `tool_screenshot` where it has a display, as [for the game](#the-game). The tool ends when the server closes its connection.

The file is shared as for the game. The server writes every edit the tool makes (a `tool_set`, a drag in the window) to the file as a whole new text, and sends the file's text to the tool when anything else changed it: the developer's editor, `write_asset_document`, an edit tool. A change by `write_asset_document` reaches the tool at once; others within half a second. There is no undo in the server. A tool's request to save a new file (its Save as) is carried out inside the asset root and never overwrites a file; a refused request, and a request to open another file, are reported in the `notes` of `tool_state`, and the open tool stays on its file.

| Tool | Does |
| --- | --- |
| `tool_open` | Build and open `path` (`headless`). Answers like `tool_state`, plus `build_ms` |
| `tool_close` | End the tool (asked to quit, killed after 3 s). Files are not changed |
| `tool_state` | Whether a tool is open and how the last one ended; for an open one its pid, `tool` (`fx`, `anim`, `view`), `capabilities`, `title`, `status`, `problems` and `groups` of controls (id, label, kind, value, limits and flags; a collection has `items`), and `notes`: the errors and requests the tool made since the last call. `group` narrows it to one group. The picture data of items and asset options is left out unless `previews` is true |
| `tool_set` | Set a control (`id`, `value`) and return the value the tool accepted. A value out of bounds, or for a read-only or disabled control, is an error |
| `tool_invoke` | Run an action control by its id, or an item command as `<collection id>.<command>` with `arguments` (`{"item": id}`, and `{"item": id, "to": index}` for `move`). It returns when the command ran; read the changed state with `tool_state`. A failed command is an error that keeps the tool's `code`, such as `unknown-command` |
| `tool_screenshot` | A PNG of the tool's content, never the grid, overlays or panels, as image content with its size and tick (`target` `game` or `window`, `scale`, `max_size`, `keep_alpha`). Needs a display. Nothing is written to disk |

The fx editor's well-known controls, such as `playback.play`, `playback.scrub`, `playback.step`, `fx.restart` and `emitter.add`, are listed with their capabilities in [the tool protocol](../design/tool-protocol.md#capabilities). Playing in real time does not give a repeatable picture: pause with `playback.play`, then set `playback.scrub` or invoke `playback.step`, then take the screenshot. A tool's content is as large as its window, so on a high-resolution display a capture at `scale` 2 can exceed the 4096 pixel limit; use scale 1.

The tool's output is in `read_logs` as the streams `tool-stdout` and `tool-stderr`, and the errors it reported over the protocol as `tool`. Its environment is `WPIX_BRIDGE`, `WPIX_BRIDGE_TOKEN` and `WPIX_HEADLESS`, as described [for the engine](engine/dev-tools.md#host-variables); the server listens on `127.0.0.1` only. Like the game tools, these run no code an agent supplies: the binary is the engine's `wpix-editor`, and what the agent writes reaches it only as the content of a file.

## Editors

| Editor | For |
| --- | --- |
| [Weakpixel Studio](https://github.com/weakpixel/studio) | Levels, prefabs, animations, effects and scripts, in a live view of your game. How to use it: [edit visually](start/editing.md) |
| [`wpix-editor`](engine/editor.md#wpix-editor) | One animation or effect file, or a preview of another asset, in a window |

What a Go game needs for an editor is in [making a game editable](engine/editor.md#making-a-game-editable), and how the editor core and its protocol work in [doc/design/editor.md](../design/editor.md).

## make targets

Run from the repository root.

| Target | Does |
| --- | --- |
| `make all` | `go generate`, `go fmt`, `go build`, `go test`, `go vet` and the display tests (`make test-ebiten`); no WASM |
| `make test-ebiten` | The pixel-reading tests behind the `ebitentest` build tag; they need a display (`xvfb-run` on a headless machine) |
| `make wasm-build` | Explicit js/wasm cross-build of the module, and of the editor test game with `-tags editor` |
| `make wasm-test` | Runs the tests that need no browser under js/wasm (`go_js_wasm_exec`, needs Node; skipped without it). Not part of `all` |
| `make engine-bench name=<label>` | Engine package benchmarks into `bench/engine-<label>.txt` |
| `make god-doc` | The merged GOD `build/god/project.god.json` and `build/god-doc/index.html` and `god.md` for the engine's GOD files in the `godspecs/` folder |
| `make bench name=<label>` | Benchmarks of `god` and its subpackages (`./runtime/god/...`) into `bench/<label>.txt` |
| `make benchcmp new=<label>` | `benchstat bench/baseline.txt bench/<label>.txt`; fails with a hint while there is no baseline |
| `make race`, `make vet` | Race tests and vet |
| `make modtidy` | `go mod tidy` |
| `make build-tools` | Builds `wpix` into `build/` |
