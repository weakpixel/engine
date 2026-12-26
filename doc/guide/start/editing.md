# Edit visually

Worlds and prefabs are JSON files, and you can write them by hand.
For real levels you want an editor.

## Weakpixel Studio

[Weakpixel Studio](https://github.com/weakpixel/studio) is the desktop editor of the engine, for script games and Go games.
Your own game runs in the middle of its window, so you edit a level as the player will see it.

> At the time of writing Studio has no public download.
> Until it has one, write the files by hand as in [your first game](first-game.md), with `wpix assets check` and the [JSON schemas](../tools.md#schema) to catch mistakes, or use the [tools below](#editors-for-single-files).

| You want to | In Studio |
| --- | --- |
| Open a project | **File > Open Folder…**, on the folder of your game |
| Move and change objects | Select a world in Files, pick a room, and drag objects. The Inspector edits their components |
| Add behavior without knowing components | Switch on **Features** in the Inspector, such as Animation or Collision |
| Set a script's values | Its parameters are fields under the `Script` component |
| Paint tiles | Pick a tile layer and use the **Paint** tool |
| Try it | **Play** runs the room in place; **Run Game** starts the game in its own window |

What you change is written into the same files, so you can switch between Studio and a text editor at any time.

## What the editor writes

It helps to know the shape of the files when you read a diff or fix something by hand:

| File | Page |
| --- | --- |
| `*.world.json` | [Worlds and rooms](../engine/worlds.md) |
| `*.prefab.json` | [Prefabs](../engine/game-objects.md#prefabs) |
| Components in both | [Components](../engine/components.md) and the page of each feature |
| `game.json` | [Game settings](../engine/game-config.md) |
| `*.anim.json` | [Animation definitions](../engine/animation.md#animation-definition-animjson) |
| `*.fx.json` | [Particle effects](../engine/particles.md#the-effect-file) |

## Editors for single files

`wpix-editor` opens one file in a window: an editor for animations (`*.anim.json`) and particle effects (`*.fx.json`), and a preview for pictures, sounds, fonts, shaders, tilesets and dialogues.
It is a Go program, so it needs Go:

```sh
go run github.com/weakpixel/engine/tools/wpix-editor@latest assets/global/fx/spark.fx.json
```

In a Go game, `go tool wpix-editor <file>` runs the version of your project.
See [wpix-editor](../engine/editor.md#wpix-editor).

## With an AI agent

[`wpix mcp`](../tools.md#mcp) lets an AI agent read and edit the worlds, prefabs and scripts of a Go game, run it and look at screenshots.

## Your own components in the editor

A component you declare shows up in the editor with its fields, descriptions and defaults:

- in goscript, a struct marked `+game:component` in a [script library](../engine/scripting.md#script-libraries);
- in Go, a struct with the [same marker](../god/api-game-object.md).

You can also add your own [features and presets](../god/features.md).
How the editor works inside, and what a Go game needs for it, is in [level editor](../engine/editor.md).
