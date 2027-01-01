# Weakpixel engine documentation

The **guide** is for people who make games with the Weakpixel engine.
The **design** pages are for people who work on the engine itself.

## Start here

Read these in order; the first three take you from nothing to a finished small game.

| Step | Page |
| --- | --- |
| 1 | [What is the Weakpixel engine?](guide/start/overview.md) What it offers, what it does not, and script game or Go game |
| 2 | [Install](guide/start/install.md) |
| 3 | [Your first game](guide/start/first-game.md) Collect gems, avoid a guard, open a door: a script game, without Go |
| 4 | [Concepts](guide/start/concepts.md) Objects, systems, the tick, rooms, assets, and a glossary |

For a game in Go, read [getting started with a Go game](guide/engine/getting-started.md) after step 2.

## Make your game

| Page | When |
| --- | --- |
| [What do you want to do?](guide/start/features.md) | You look for a feature, want to combine features, or want to extend the engine |
| [Recipes](guide/recipes/README.md) | You want tested code for a common task: a pause menu, bullets, doors, a platformer character |
| [Edit visually](guide/start/editing.md) | You want to build levels in an editor |
| [Troubleshooting](guide/start/troubleshooting.md) | Something does not work, or an error message is unclear |
| [Ship a game](guide/start/shipping.md) | You want to give the game to others |

## Reference

| Topic | Pages |
| --- | --- |
| The engine | [Map of the engine pages](guide/engine/README.md): games, levels, movement, graphics, sound, input, assets |
| Scripts | [The goscript language](guide/engine/goscript.md), [scripting the engine](guide/engine/scripting.md), [API reference](guide/engine/goscript-api.md), [`game.gs`](guide/engine/script-games.md), [`game.json`](guide/engine/game-config.md), [tests](guide/engine/script-tests.md), [a script from outside](guide/engine/script-from-outside.md) |
| Components in Go | [Game Objects](guide/god/api-game-object.md): the `+game:*` markers and the generated views |
| The JSON of worlds and prefabs | [Game Object Definition (GOD)](guide/god/game-object-definition.md): component keys, the GOD files, loading and saving entities |
| Building blocks for the editor | [Features and presets](guide/god/features.md) |
| Commands | [Tools](guide/tools.md): `wpix` and its subcommands, `wpix-editor`, the `make` targets |
| Project settings | [`.weakpixel.json`](guide/project-file.md) |

Two parts of the engine are modules with their own guides:

- **[Weakpixel ECS](https://github.com/weakpixel/ecs/blob/main/doc/README.md)**: `World`, entities, components, queries, schedules, commands and events. A Go game uses it directly: read the [generic API](https://github.com/weakpixel/ecs/blob/main/doc/api-generic.md), then [systems](https://github.com/weakpixel/ecs/blob/main/doc/api-systems.md) and [usage and performance](https://github.com/weakpixel/ecs/blob/main/doc/performance-guide.md).
- **[The asset system](https://github.com/weakpixel/asset/blob/main/doc/guide.md)**: handles, scopes, background loading, hot reload.

## Design

[Design overview](design/README.md): architecture and dependency rules, the Game Object generator, the asset system, the renderer and input, each with its status.

## Conventions for these docs

- Every topic has one home; other pages link to it instead of repeating it.
- `guide/start/` teaches, `guide/recipes/` solves one task per page, and the other guide folders are the reference.
- The guide describes the public API and behavior, and never something that is not built. Where the code and a guide page disagree, one of them is a bug: fix the code or the page in the same change.
- Panic messages in the guide's panic tables are API; tests assert them.
- Design pages explain *why* and record what is planned but not built. They are not a second copy of the API: link to the guide for signatures.
- Doc comments in the code cover single identifiers; these pages cover how the pieces fit together.
