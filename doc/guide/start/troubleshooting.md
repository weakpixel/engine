# Troubleshooting

Errors go to the terminal you started the game from.
Read the first one: later ones often follow from it.
`wpix assets check` finds missing files and broken references without running the game.

- [The game does not start](#the-game-does-not-start)
- [Something is missing on the screen](#something-is-missing-on-the-screen)
- [A script does nothing](#a-script-does-nothing)
- [A change does not show](#a-change-does-not-show)
- [Movement and touching](#movement-and-touching)
- [Error messages](#error-messages)
- [Look inside a running game](#look-inside-a-running-game)

## The game does not start

| You see | Do this |
| --- | --- |
| `wpix run: <folder> has no game.gs and no go.mod: not a game project` | Change into the project's folder first, or name it: `wpix run mygame` |
| `.weakpixel.json has no "engine" key` | The project was made by a `wpix` built from source. Add the version, such as `"engine": "v0.2.0"` |
| A download fails | The first run of an engine version needs the network. Behind a mirror, set [`WPIX_RELEASE_URL`](../tools.md#environment-variables) |
| macOS or Windows blocks `wpix` | [Installing wpix](../tools.md#installing-wpix-without-go) |
| `audio: audio error: ...` on Linux, and the game ends | The computer has no sound device. This happens on servers and in containers |
| `the room did not spawn` | The room has an error, named in the line before it |
| `go.mod requires go >= 1.27` | A Go game needs Go 1.27 or later |

## Something is missing on the screen

- **A magenta checkerboard** in place of a picture: the asset key is wrong, or the file failed to load. The terminal says which.
- **Nothing at all:**
  - Is the object where the camera looks? Positions in a world file count from the corner of the room.
  - Does it have a `Transform`?
  - Is its `Scale` very small, or its `Tint` or `Color` transparent?
  - Is another layer in front? Layers are listed from back to front.
- **An object scrolls away that should not**, such as a score: put it on a [screen layer](../engine/screen-layers.md).
- **The whole room is missing:** one object with an unknown component stops the room. See the terminal.

## A script does nothing

- Does the object have a `Script` component, and does its `File` name the script by its key, such as `start/gem.gs`?
- Is the first line `package behavior`?
- A **system** runs only when `game.gs` adds it with [`engine.System`](../engine/script-games.md#gamegs), and in a Go game with `AddRunner`.
- In a **Go game**, behaviors run only after `script.Install` and with the runner `script.Behaviors()` ([behaviors](../engine/scripting.md#behaviors)).
- In a pushed **scene**, behaviors run only when the scene calls `Behaviors`.
- Print something: `print("here", self.Transform.Pos)`.

## A change does not show

| You changed | What happens |
| --- | --- |
| A script, a picture, a sound | It reloads in the running game |
| A script's `Spawn` function | It does not run again for objects that exist |
| A world or a prefab | Objects already in the room stay as they are. Enter the room again, or restart |
| `game.gs`, `game.json` | The game restarts by itself |
| The `actions` of a bindings file | Restart the game. Bindings alone reload |
| Go code | Build again |
| Components of a script library | Restart the game |

Nothing reloads in an exported game.
A Go game started with `make run` has its assets built in; use `make dev`.

## Movement and touching

- **`Enter` is never called.** Check in this order: `game.gs` calls `engine.Collision()` or `engine.Physics()`; both objects have a `Transform` and a `Collider` with a `Size`; and the `ReactsTo` of the object whose script has `Enter` contains the `Category` of the other, written the same ([who reacts](../engine/collision.md#category-and-reactsto-who-reacts)). `wpix assets check` finds a name that nothing has.
- **The hero walks through walls.** Collision only reports. To be stopped, move with `physics.MoveAndSlide`, or use a physics body.
- **Everything moves with the hero.** A system that queries only `Transform` finds every object; add a component that only the hero has.
- **The speed depends on the computer.** Multiply it by `dt`.
- **The hero does not come along to the next room.** It needs a `RoomTraveler`.
- **There is no hero in another world.** Every world starts empty. Spawn the hero in the [script of the world](../engine/worlds.md#the-world-script), or place one in its default room.
- **All objects share one value.** In a behavior, a variable in lowercase is shared. Start its name with a capital letter to make it a [parameter](../engine/scripting.md#parameters).

## Error messages

| Message | Meaning |
| --- | --- |
| `component <name> is not registered` | A world or prefab names a component that does not exist. Check the spelling, and that the [library](../engine/scripting.md#script-libraries) or Go package that declares it is part of the game |
| `rooms: unknown room "<id>"` | The world has no room with that id |
| `open <key>: no such file or directory` | An asset key names no file. Keys start below `assets/` and use `/` |
| `reference "<key>": no such file` | The same, found by `wpix assets check` |
| `unknown action "<name>"` | The bindings file does not declare the action |
| `Entity has no field <name>` | A script reads a component that does not exist |
| `undefined: Transform (did you mean comp.Transform?)` | Outside an object, component types start with `comp.` |
| `stale reference to <type>` | A script kept a component from an earlier tick. Keep the entity and read the component again |
| `entity ... is spawned at the end of the stage` | A script reads a component of something it has just spawned. Set it instead, or read it in the next tick |
| `a script starts with a package clause` | The file's first line must be `package ...` |

Messages of Go panics start with the package, such as `game: ` or `render: `, and are listed at the end of that package's page.

## Look inside a running game

- **Shapes:** Go code can show colliders and exits with `Engine.SetDebug(true)`, and scripts draw with [`debug`](../engine/scripting.md#engine-namespaces) while it is on.
- **Speed:** the [timing page](../engine/dev-tools.md#timing) and the [frame log](../engine/dev-tools.md#frame-log) show which stage or system is slow.
- **In the editor**, play a room and select an object: the Inspector shows its live values.

Still stuck?
Compare with the [finished tutorial](first-game/game.gs), or open an [issue](https://github.com/weakpixel/engine/issues) with the message and the file it names.
