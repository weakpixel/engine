![Banner](images/weakpixel-screen.png "Weakpixel Banner")

# Weakpixel Engine

`github.com/weakpixel/engine` is a small 2D game engine for Go on [Ebiten](https://ebitengine.org). You make a game with scripts alone, without installing Go, or write it in Go. Games are built from plain-struct components on an archetype-based Entity Component System; worlds and prefabs are JSON files of typed "Game Objects" that a code generator derives from annotated Go structs. Around that sit asset loading with hot reload, sprite, text and shader rendering, animation, tilemaps, collision and physics, audio and dialogue voices, input mapping, rooms, browser builds, command-line tools and a level editor. Everything targets Go 1.27.

The engine builds on three standalone modules with no dependencies of their own:

| Module | What it is |
| --- | --- |
| [github.com/weakpixel/ecs](https://github.com/weakpixel/ecs) | `World`, entities, components, views, queries, resources; `ecs/system` for schedules, commands and events |
| [github.com/weakpixel/asset](https://github.com/weakpixel/asset) | Handles, stores, scopes, background loading, hot reload; `httpfs` for browser builds |
| [github.com/weakpixel/voice](https://github.com/weakpixel/voice) | Dialogue text to musical gibberish on a small synthesizer |

## What is in this module

| Part | Import path | What it is |
| --- | --- | --- |
| Engine Runtime | `github.com/weakpixel/engine/game`, `gfx`, `render`, `input`, `runtime/anim`, `runtime/tilemap`, `runtime/collision`, `runtime/physics`, `runtime/sound`, `runtime/speech`, `runtime/room`, ... | The 2D runtime: [engine guide](doc/guide/engine/README.md), start with [`game.Engine`](doc/guide/engine/engine.md) |
| GOD runtime | `github.com/weakpixel/engine/runtime/god` | Registered Game Object schemas, JSON loading and saving |
| Generator | `go run github.com/weakpixel/engine/tools/wpix gen` | `// +game:*` markers to typed views and GOD files (`<god.specs>/<group>.god.json`) |
| Scripting | `github.com/weakpixel/engine/goscript`, `runtime/script`, `game/scriptgame` | The goscript language, its engine bindings, and games made of scripts only ([scripting](doc/guide/engine/scripting.md)) |
| Tools | `github.com/weakpixel/engine/tools/wpix` | `new`, `run`, `export`, `gen`, `doc`, `assets`, `anim`, `serve`, `mcp` and more ([tools](doc/guide/tools.md)) |
| Editor | `github.com/weakpixel/engine/editor/...`, `tools/wpix-editor` | The level editor core for [Weakpixel Studio](https://github.com/weakpixel/studio) and the tool shell ([editor](doc/guide/engine/editor.md)) |
| Math | `github.com/weakpixel/engine/xmath` | `float32` vectors, rectangles and matrices |

`runtime/god` imports only the ECS module and the standard library, so a program that uses just the ECS and Game Objects compiles no Ebiten code.

## Quick start

Download `wpix` from the [latest release](https://github.com/weakpixel/engine/support/releases/latest) ([install](doc/guide/start/install.md)), then make a script game:

```bash
wpix new mygame
cd mygame && wpix run
```

Or make a game in Go (1.27 or later):

```bash
go run github.com/weakpixel/engine/tools/wpix@latest new --go mygame
cd mygame && go run .
```

New here? [Your first game](doc/guide/start/first-game.md) builds a small complete game step by step.

To add the engine to an existing Go module:

```bash
go get github.com/weakpixel/engine
```

## Documentation

All documentation lives in [doc/](doc/README.md):

- **[Start](doc/README.md#start-here)**: overview, install, the first game, concepts.
- **[Find a feature](doc/guide/start/features.md)** by what you want to do.
- **[Reference](doc/README.md#reference)**: every feature, file format and tool. The ECS has its own [guide](https://github.com/weakpixel/ecs/blob/main/doc/README.md), and so has the [asset system](https://github.com/weakpixel/asset/blob/main/doc/guide.md).
- **[Design](doc/design/README.md)**, for people who work on the engine: how it is built, why, and what is not built yet.

## Development

```bash
make all                      # go generate, fmt, build, test, vet and the display tests
make wasm-build               # js/wasm cross-build
make wasm-test                # js/wasm tests under Node
make bench name=<label>       # god benchmarks, write bench/<label>.txt
make benchcmp new=<label>     # benchstat bench/baseline.txt vs bench/<label>.txt
make engine-bench name=<label> # engine package benchmarks, write bench/engine-<label>.txt
```

Generated files (every `zz__gen.go` and the GOD files under `godspecs/`) are never edited by hand: change the generator and run `go generate ./...`. Contributor rules are in [CLAUDE.md](CLAUDE.md) and the [design docs](doc/design/README.md).

## License

MIT, see [LICENSE](LICENSE). Third-party notices: [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
