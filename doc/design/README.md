# Design

How the Weakpixel engine is built and why.
These pages are for people changing the engine; to *use* it, read the [guide](../README.md#start-here).
Design pages don't repeat API signatures: they link to the guide page that owns them.

Each page holds one topic, so read this table and then only the page you need.
Pages stay under 16 KB and hold one sentence per line (`TestDesignPageBudget` in `internal/deps`); a topic that outgrows its page gets a page of its own.

| Page | Read it when you change | Status |
| --- | --- | --- |
| [architecture.md](architecture.md) | Modules, root packages, dependency rules, cross-cutting conventions (panics, goroutines, allocations, generated code, tests) | Built |
| [packages.md](packages.md) | What one Engine Runtime package does and may import | Built |
| [game-objects.md](game-objects.md) | The `+game:*` generator pipeline, what it generates, GOD versioning, the `god` runtime | Built |
| [asset-system.md](asset-system.md) | How the engine uses the asset module: concrete handles, authored keys, hot reload sources, the asset library | Built; mods, localized variants, music loop points not yet |
| [file-kinds.md](file-kinds.md) | A supported file suffix, what an asset field takes, how a plain `.json` or `.xml` gets its kind | Built |
| [input.md](input.md) | Actions, compiled bindings, frames and edges, contexts, the profile diff, devices and players | Built; prompt drawing not yet |
| [engine-renderer.md](engine-renderer.md) | Components, extract systems and the ecs-free renderer: frame contract, sorting, batching, stats, canvases, nine-slice panels | Built; several cameras, variable timestep not yet |
| [render-effects.md](render-effects.md) | Sprite shaders, layer groups | Built |
| [post-processing.md](post-processing.md) | The post chain: passes, targets, bloom, the final pass; named effects and changing them while the game runs | Built |
| [simulation.md](simulation.md) | Particles, tweens, the attachment hierarchy | Built |
| [physics.md](physics.md) | Collision detection and physics | Built |
| [scenes.md](scenes.md) | The scene stack, room transitions, the startup screen | Built |
| [game-systems.md](game-systems.md) | The `game.Context` game systems get, `game.Wrap`, how a stage hands each system its scene | Built; engine-aware commands, per-system lifecycle hooks, run conditions not yet |
| [profiling.md](profiling.md) | Stage and system timing: the marks between stages, the timed stage runner, windows, the timing page | Built; per-system lines in engine stages, per-script lines, a read API, trace export not yet |
| [time.md](time.md) | The game clock: time scale, `PauseTime` scenes, the tool clock, `gfx.UnscaledTime` and unscaled tweens | Built; time groups, per-scene clocks, scaled audio pitch not yet |
| [editor.md](editor.md) | The level editor core (`editor.Session`): host and stages, attached objects in the viewport, applying documents, modes | Built |
| [editor-pacing.md](editor-pacing.md) | How an editor build picks its tick rate and skips unchanged frames | Built |
| [editor-protocol.md](editor-protocol.md) | A message between the level editor and its host (`editor/bridge`), and the capabilities its `ready` lists | Built, version 0 |
| [editor-world.md](editor-world.md) | How the level editor edits a world: the `world` stage, overview and room view, spawning from the host's text, room-scoped apply, creating and resizing rooms, grids, tile painting | Built |
| [editor-screen-layers.md](editor-screen-layers.md) | How the room view shows and edits a world's screen layers | Built |
| [editor-world-protocol.md](editor-world-protocol.md) | The editor protocol's world messages (`world.rooms`): paths with a room, room-local coordinates, `rooms`, `layers`, `roomMove`, `roomOpen`, `roomCreate`, `roomResize`, `roomTool`, grids, tile painting | Built |
| [editor-edits.md](editor-edits.md) | When an editor edit is a protocol message and when a direct text edit by the host, and why the text change is always engine code (`worldedit`, `hostedit`) | Built |
| [editor-scripts.md](editor-scripts.md) | How the level editor's bridge registers and runs scripts, and where the `scriptParams` schema comes from | Built |
| [editor-drops.md](editor-drops.md) | How a dropped file becomes an object, and the default layer of a new object | Built |
| [editor-clipboard.md](editor-clipboard.md) | Copy, paste and duplicate of objects: messages and decisions | Built |
| [tool-shell.md](tool-shell.md) | The `wpix-editor` shell: kind table, tool contract, panels, documents, the page adapter | Built |
| [tool-protocol.md](tool-protocol.md) | The tool protocol: semantic controls, collections, capabilities, set and invoke, initial values, evolution rules, the debug panel's layout | Built |
| [editor-tools.md](editor-tools.md) | The `fx` and `anim` tools | Built |
| [goscript.md](goscript.md) | The goscript language: compiler, VM, value layout, host bindings, allocation rules | Built; tooling not yet |
| [goscript-types.md](goscript-types.md) | The goscript type checker: static types, typed host members and hooks, type assertions; dict keys as fields and `maybe` | Built; type switches, typed imports not yet |
| [scripting.md](scripting.md) | Package `script`: goscript in the engine, component references, queries, script systems and assets, behaviors and data bags | Engine core, behaviors, entity and asset parameters and their editor fields, the engine API (input, sound, camera, prefab, math, tween, exported Go functions) built |
| [script-engine-api.md](script-engine-api.md) | The engine API in scripts beyond the first namespaces: scenes, rooms, particles, animation, speech, collision and physics, debug drawing | Built; scenes from scripts, a general event API not yet |
| [script-games.md](script-games.md) | Games made of goscript only: `scriptgame`, `game.gs`'s `main` and the `engine` setup namespace, the `wpix-runtime` command | Built, with the browser editor files and Studio support |
| [releases.md](releases.md) | The release PR, tags, the release assets and `build.sh`, publishing, PR title rules | Built; signing, automatic bumps in hosts not yet |
| [script-tests.md](script-tests.md) | Tests written in goscript: package `scripttest`, the value `t`, ticks inside a script call, why players never get tests | Built; Studio support not yet |
| [script-libraries.md](script-libraries.md) | Script libraries: goscript imports, libraries in asset packages, their components and resources, systems as struct types, loading, unmounting and hot reload | Built; methods on library components not yet |
| [tilemaps.md](tilemaps.md) | The tile model (`Cell`, `Shape`, tile and image layers), missing tilesets | Built |
| [worlds.md](worlds.md) | The world format (`*.world.json`), the only level format: bands, rooms, layer resolution, the world scope | Built, with editing in the level editor; writing a converted Tiled map not yet |
| [room-camera.md](room-camera.md) | The camera blocks of worlds and rooms, camera zones, a static camera's anchor, camera settings of scripts | Built |
| [world-script.md](world-script.md) | What belongs to a world, the change from one world to another, the script of a world | Built |
| [previewers.md](previewers.md) | The `view` tool: textures, atlases, shaders, Tiled maps and tilesets, audio, voices and dialogues | Built |

## Where else design lives

- **The ECS core** (registry, entities, archetype storage, structural changes, the revision counter, views, resources) is designed in its own repository: [weakpixel/ecs design](https://github.com/weakpixel/ecs/blob/main/doc/design.md).
- **Doc comments** in the code record the contract of each identifier and explain non-obvious performance tricks next to them.
- **Plans** hold the working plans of individual changes and are never committed: [CLAUDE.md](../../CLAUDE.md#where-plans-live) says where they are.
  A plan is the record only while its change is in progress; decisions that outlive it are copied into these pages.
- **Contributor rules** for working in the repository (workflow, hard rules, conventions) are in [CLAUDE.md](../../CLAUDE.md).

## Keeping this section honest

A design page describes what the code does, plus a clearly marked "Not built yet" list.
When a change makes a page wrong, fix the page in the same change.
Status lives in the table above, not in dated remarks on the pages.
Proposals that are not built at all stay out of the repository until they are planned.
