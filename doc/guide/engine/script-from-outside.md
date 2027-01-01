# Run a game with a script from outside

A script that is not part of the game can join one start of it.
It watches the game, presses the controls, takes pictures when a state is reached, and ends the game.
The files of the game are not changed, and a player never gets the script.

It works for a [script game](script-games.md), for an exported game, and for a Go game [with scripts](#in-a-go-game).
You need an engine release after v0.7.2.

## An example

This script is for the game of the tutorial, [Your first game](../start/first-game.md).
It walks through the door and takes a picture of the last room.

`end-shot.gs`, in any folder outside the assets:

```go
package main

import "global/lib/score"

// Init gives the hero all gems and sets off for the door.
func Init() {
	score.Add(score.Goal)
	auto.Hold("run", true)
	auto.Hold("move", vec2(1, 0))
}

// Update waits for the last room.
func Update(dt) {
	if room.Room() == "end" && !room.Busy() {
		auto.Shot("end")
		auto.Exit()
	}
}
```

```sh
wpix run --script end-shot.gs                                 # writes build/shots/end.png
wpix run --script end-shot.gs --shots pictures --shot-max 800
wpix run --script boss.gs --world caves/caves.world.json --room boss
```

Linux needs a display: put `xvfb-run -a` in front on a machine without one, as for [`--shot`](dev-tools.md#from-the-command-line).

## The script

One file with `package main` and these functions:

| Function | Runs |
| --- | --- |
| `Init()` | Once, when the first room is there |
| `Update(dt)` | In every tick after that, when the systems and behaviors of the game are done, also while the game is paused |
| `Close()` | Once at the end, when the pictures are written and before the game closes |

`Init` or `Update` must be there; the others can be left out.
The script has the whole [script API](scripting.md) and can import the [libraries](scripting.md#script-libraries) of the packages that are mounted when the first room is there.
It cannot declare components or resources, and it does not reload when you save it.

The namespace `auto` exists in this script only:

| Call | Does |
| --- | --- |
| `auto.Shot(name)` | Saves the frame of this tick as `<name>.png` in the folder of `--shots`. The game stands still until it is taken. A name that this run saved before is ignored, so a condition may stay true |
| `auto.Exit()` | Ends the game when this tick is over and every picture is written. The exit code is 0 |
| `auto.Fail(message)` | The same with exit code 1, and prints the message |
| `auto.Press(action)` | Presses a button of player 0 in the next tick and lets go |
| `auto.Hold(action, value)` | Holds an action until `Release`: `true` for a button, -1 to 1 for an axis, a `vec2` for a direction (up is `vec2(0, -1)`) |
| `auto.Release(action)` | Lets go |

`auto.Exit` does not leave the function: the rest of the tick still runs.

## The run

| Flag | Meaning |
| --- | --- |
| `--script <file.gs>` | The script |
| `--shots <folder>` | The folder of the pictures, `build/shots` by default. A file with the same name is overwritten |
| `--shot-max <pixels>` | Scales the pictures down to this length of their longer side |
| `--timeout <duration>` | The longest time the run may take, `60s` by default |
| `--show` | Shows the window and plays sound, to watch the script. There is no time limit then, unless you set one |

Without `--show` nobody sees or hears the run, as with [`--shot`](dev-tools.md#from-the-command-line).
The devices are not read, also with `--show`: only the script plays.

The exit code is 0 after `auto.Exit`.
It is 1 after `auto.Fail`, when the time is up, when the game ends by itself, and when this script, a script of the game or an asset has an error.
A script error ends the run at once and is printed with its position.

## A test or a script from outside?

| | [Test](script-tests.md) | Script from outside |
| --- | --- | --- |
| Belongs to | The game: in its assets, next to what it tests | Whoever runs the game: any file |
| Answers | Does it work? Passed or failed, for every test | What does it look like? Pictures of a state |
| Game | A new one for every test, without a display | One, drawn |
| Works on | A script game | Also an exported game, and one without tests |

## In a Go game

`wpix run --script` starts the Go game with the variable `WPIX_SCRIPT`, the path of the file, and [the variables of a picture run](dev-tools.md#hotkey-and-environment-variables).
`script.Install` and `scriptgame.Game.Setup` read it, so the game needs no change, as long as it ends with an exit code when `ebiten.RunGame` returns an error.
A game that calls neither ends with an error that says so.
`auto.Press` and its siblings need a game without a `Config.Input.Source` of its own.
