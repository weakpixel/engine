# What is the Weakpixel engine?

The Weakpixel engine makes 2D games: sprites and tiles, rooms you walk between, characters with scripts, sound, and effects.
Games run in a window on Windows, macOS and Linux, and in a browser, from the same files.

It is written in Go on top of [Ebiten](https://ebitengine.org), and it is free software under the MIT license.
Its version is still 0: the file formats and the API can change between releases, and your project pins the release it uses.

## Two ways to make a game

| | Script game | Go game |
| --- | --- | --- |
| You write | [goscript](../engine/goscript.md), a small language with Go syntax | Go, and goscript where you like |
| You need | The `wpix` command | Go 1.27 |
| You run it with | `wpix run` | `make run` (`go run .`) |
| A change of code | Reloads in the running game | Needs a new build; scripts and assets reload |
| Speed of game code | Fine for most games; about 25 times slower than Go in a loop over thousands of objects ([costs](../engine/scripting.md#costs)) | Full speed |
| Can use | Everything listed in [scripting](../engine/scripting.md) and [script games](../engine/script-games.md) | The whole engine and any Go library |
| Created by | `wpix new mygame` | `wpix new --go mygame` |

**Start with a script game** unless you already know that you want Go.
Both use the same worlds, prefabs, assets, scripts and editor, and `wpix eject` turns a script game into a Go module that runs the same files, so you can change your mind later.

## What it offers

| Area | You get |
| --- | --- |
| Worlds | Rooms with tile, image and object layers in one file, doors, scrolling between rooms, transitions, custom properties |
| Objects | Components, prefabs with variants and parts, objects attached to a parent |
| Graphics | Sprites, atlases, text, nine-slice panels, animation from Aseprite, particles, tweens, shaders, light and bloom, a follow camera |
| Movement | Collision with layers and events, physics bodies, one-way and moving platforms, a character mover |
| Sound | Effects, music with crossfades, volume buses, sound at a position, spoken gibberish and dialogue boxes |
| Input | Actions with keyboard, gamepad and touch bindings, several players, rebinding |
| Tools | A level editor, an animation and a particle editor, asset checks, hot reload, export for six platforms and the web, a server for AI agents |

[What do you want to do?](features.md) links each of these to its page.

## What it does not offer

So that you find out now and not in the middle of a project:

- No 3D.
- No network or multiplayer support beyond several players on one machine.
- No ready-made widgets (buttons, text fields, scroll lists). You build menus from sprites, labels and actions.
- No save-game system. A Go game can write its own files; a script game has no way to store data between two runs yet.
- No export for phones or consoles.
- No sloped ground in physics.

## The parts of a project

```
game.json, game.gs        what the game is: settings, systems, scenes
assets/
  global/                 loaded for the whole game: scripts, pictures, input
  forest/                 a package: loaded while one of its rooms is
    forest.world.json     a world: layers and rooms with their objects
    bat.prefab.json       an object to place or spawn many times
    bat.gs                the script of one kind of object
```

A Go game has a `main.go` and Go packages in place of `game.gs` and `game.json`; its `assets/` folder looks the same.

## Next

1. [Install](install.md) the tools.
2. Build [your first game](first-game.md).
3. Read the [concepts](concepts.md) when you want to know why it works.
