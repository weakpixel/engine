# Weakpixel engine documentation

The documentation has two parts. The **guide** is for people who build games with the Weakpixel engine: what the API does and how to use it. The **design** part is for people who work on the engine itself: how it is built, why, and what is not built yet. Every topic has one home; other pages link to it instead of repeating it.

## Guide

### ECS (module `github.com/weakpixel/ecs`)

The core ECS (`World`, entities, components, views, queries, resources, and the `system` package with `Schedule`, `Commands` and events) is its own module in the [weakpixel/ecs](https://github.com/weakpixel/ecs) repository. Its guide is there: start with [the ECS guide](https://github.com/weakpixel/ecs/blob/main/doc/README.md), then the [generic API](https://github.com/weakpixel/ecs/blob/main/doc/api-generic.md), the [low-level API](https://github.com/weakpixel/ecs/blob/main/doc/api-low-level.md), [systems](https://github.com/weakpixel/ecs/blob/main/doc/api-systems.md) and [usage and performance](https://github.com/weakpixel/ecs/blob/main/doc/performance-guide.md).

### Game Objects (`god`, `wpix gen`)

| Page | Covers |
| --- | --- |
| [Game Objects](guide/god/api-game-object.md) | `+game:*` markers and the generated `<Object>View` |
| [Game Object Definition (GOD)](guide/god/game-object-definition.md) | Component keys (`Name` or `group.Name`), the GOD files, loading and saving entities as JSON (`god`) |
| [Features and presets](guide/god/features.md) | Editor building blocks: features, presets, internal components |

### Engine Runtime (Ebiten)

| Page | Covers |
| --- | --- |
| [Overview](guide/engine/README.md) | Packages, ground rules, where to start |
| [Getting started](guide/engine/getting-started.md) | A tour of the project `wpix new` creates |
| [Recipes](guide/recipes/README.md) | Short, tested pages for common tasks: a pause menu, bullets, doors, a platformer character |
| [game.Engine](guide/engine/engine.md) | The high-level entry point that wires everything |
| [Development tools](guide/engine/dev-tools.md) | Startup screen, frame log, timing page, screenshots, the `Tool` hook |
| [Components](guide/engine/components.md) | `gfx`: `Transform`, `Sprite`, `Animator`, `Label`, zero values |
| [Asset kinds](guide/engine/asset-kinds.md) | Sprites, atlases, clips, fonts, ...: what they are for, how to load them, file formats |
| [Assets in the engine](guide/engine/assets.md) | The engine's asset server, game-facing handles, hot reload and HTTP; the asset system itself is [`github.com/weakpixel/asset`](https://github.com/weakpixel/asset/blob/main/doc/guide.md) |
| [Asset library](guide/engine/asset-library.md) | `asset/library`: the standard folder layout, group loading, packs, `wpix assets` |
| [Rendering](guide/engine/rendering.md) | `extract` + `render`: queue, camera, layers, interpolation, culling |
| [Shaders](guide/engine/shaders.md) | Kage shaders on sprites: writing one, examples (flash, outline, palette swap, dissolve), driving `Params` |
| [Layer groups and post-processing](guide/engine/post-processing.md) | Shaders over whole layers, light maps, full-screen passes, bloom |
| [Tilemaps](guide/engine/tilemaps.md) | `tilemap`: the tile model, spawning, chunks, the collision grid |
| [Worlds and rooms](guide/engine/worlds.md) | The native `*.world.json` format: draw layers as bands, rooms, `LoadRoom`, `LayerTable` |
| [Screen layers](guide/engine/screen-layers.md) | Named layers above every world, each with an optional effect; the `layer` of a prefab |
| [Tiled tilesets and map previews](guide/engine/tiled.md) | `tiled` and `tilemap.Tileset`: supported features, tile properties, previewing a Tiled map |
| [Animation](guide/engine/animation.md) | `anim`: Aseprite clips, `*.anim.json`, hit/hurt boxes, `wpix anim` |
| [Input](guide/engine/input.md) | `input`: actions, bindings files, mapping contexts, players, rebinding and profiles, touch, replay |
| [Audio](guide/engine/audio.md) | `sound`: effects, music crossfades, buses, positional sound, `SoundEmitter` |
| [Speech](guide/engine/speech.md) | `speech`: speaking entities and dialogue boxes with the voice library, events, pausing |
| [Collision](guide/engine/collision.md) | `collision`: colliders, layers and masks, `Enter`/`Exit` events, queries, tile grids |
| [Physics](guide/engine/physics.md) | `physics`: bodies, velocity, materials, one-way and moving platforms, `MoveAndSlide`, hooks |
| [Rooms](guide/engine/rooms.md) | `room`: exits, spawn points, moving between rooms, transitions |
| [Levels as Game Objects](guide/engine/game-objects.md) | Authoring worlds and prefabs as GOD, `resolver` |
| [Kinds reference](guide/engine/kinds.md) | Every enum-like "kind" in one place |
| [Scripting](guide/engine/scripting.md) | Engine scripting guide (`script`) and the [`.gs` API reference](guide/engine/goscript-api.md) |
| [Ebiten in scripts](guide/engine/ebiten.md) | The `ebiten` namespace: window, cursor, raw keys, mouse, gamepads, touches and timing for scripts and `game.gs` |

### Tools

[Tools](guide/tools.md): `wpix gen`, `wpix doc`, `wpix anim`, `wpix assets`, `wpix tileset`, `wpix schema` and the `make` targets. [Project settings](guide/project-file.md): `.weakpixel.json`.

## Design

[Design overview](design/README.md): architecture and dependency rules, the Game Object generator, the asset system, the renderer and input, each with its status.

## Conventions for these docs

- The guide describes the public API and behavior. Where the code and a guide page disagree, one of them is a bug: fix the code or the page in the same change.
- Panic messages in the guide's panic tables are API; tests assert them.
- Design pages explain *why* and record what is planned but not built. They are not a second copy of the API: link to the guide for signatures.
- Doc comments in the code cover single identifiers; these pages cover how the pieces fit together.
