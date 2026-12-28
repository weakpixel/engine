# Your first game

In this tutorial you build a small complete game: walk around, collect three gems, avoid a guard, and leave through a door that opens when you have them all.
It is a [script game](../engine/script-games.md), so you need the `wpix` command and a text editor, no Go and no artwork ([install](install.md)).

You will use a behavior, a prefab, collision events, a script library, a system, a HUD and two rooms.
The finished files are in the folder [`first-game`](first-game/game.gs), and a test plays them, so you can compare when something does not work.

- [1. Create and run the project](#1-create-and-run-the-project)
- [2. Look around](#2-look-around)
- [3. Give the hero its own script](#3-give-the-hero-its-own-script)
- [4. Add gems](#4-add-gems)
- [5. Show the count](#5-show-the-count)
- [6. Add a guard](#6-add-a-guard)
- [7. Add a door and an ending](#7-add-a-door-and-an-ending)
- [8. Share the game](#8-share-the-game)
- [Where to go next](#where-to-go-next)

## 1. Create and run the project

```sh
wpix new gemrun
cd gemrun
wpix run
```

The first `wpix run` downloads the engine's runtime once.
Then a window opens with a round green character.
WASD or the arrow keys walk, and Shift runs.

Leave the game running while you work.
A saved script or picture changes in the running game, and a saved `game.gs` or `game.json` restarts the game in the same window.
**Objects already in the room stay as they are**, so after you change a world, a prefab or an action, save `game.gs` again to restart and see it.
Errors are printed in the terminal with the file and line, and the last working version keeps running.

## 2. Look around

| File | What it is |
| --- | --- |
| `game.json` | Settings: title, window, screen size, input, the first room |
| `game.gs` | The description of the game: which systems run, in which order |
| `assets/start/start.world.json` | The first world, with one room and the player in it |
| `assets/global/lib/walker/walker.gs` | A script that moves the player |
| `assets/global/input/player.bindings.json` | The actions `move` and `run`, and the keys and buttons that trigger them |
| `assets/global/sprites/player.png` | A 16x16 placeholder picture |

Four ideas explain almost everything in these files:

- An **object** (also called an entity) is a thing in the game: the player, a gem, a door. On its own it is only an id.
- A **component** is a piece of data on an object. `Transform` is where it is, `Sprite` is which picture it shows.
- A **script** changes components. The engine draws the result.
- An **asset key** is the path of a file below `assets/`, such as `global/sprites/player.png`. Files name each other by key.

A folder below `assets/` is a *package*: `global/` is loaded for the whole game, and `start/` while one of its rooms is.

## 3. Give the hero its own script

The project's `walker.gs` moves *every* object that has a `Transform`.
That is fine with one object and wrong as soon as you add a second one, so replace it with a script that belongs to the player.

A script for one object is a **behavior**.
Create `assets/start/hero.gs`:

```go
package behavior

var Walk = 60.0 // +script:param min=0 max=300 step=5
var Run = 120.0 // +script:param min=0 max=300 step=5

// Update moves the hero by the move action and keeps it inside the room.
func Update(self, dt) {
	in := input.Player(0)
	speed := Walk
	if in.Down("run") {
		speed = Run
	}
	pos := self.Transform.Pos + in.Vec2("move")*speed*dt
	if r := room.Current(); r != nil {
		b := r.Bounds()
		pos.X = math.Clamp(pos.X, b.Min.X+8, b.Max.X-8)
		pos.Y = math.Clamp(pos.Y, b.Min.Y+8, b.Max.Y-8)
	}
	self.Transform.Pos = pos
}
```

The engine calls `Update` 60 times a second.
`self` is the object the script is on, and `dt` is the length of the tick in seconds, so a speed is in units per second.
A top-level variable with a capital letter is a **parameter**: every object has its own value, and the level editor shows it as a field.

Now attach it.
Replace the player in the room's list `objects` with this one, and add a spawn point after it.
The last object of a list has no comma after its `}`, here and in the next steps.

`assets/start/start.world.json`:

```json
{
  "id": "player",
  "layer": "main",
  "components": {
    "Transform": { "Pos": { "X": 40, "Y": 96 } },
    "Sprite": {
      "ID": "global/sprites/player.png",
      "Layer": 1,
      "Origin": { "X": 0.5, "Y": 0.5 }
    },
    "Collider": {
      "Offset": { "X": -8, "Y": -8 },
      "Size": { "X": 16, "Y": 16 },
      "Layer": 2
    },
    "Script": { "File": "start/hero.gs" },
    "RoomTraveler": {},
    "CameraTarget": {}
  }
},
{
  "id": "start-point",
  "components": {
    "Transform": { "Pos": { "X": 40, "Y": 96 } },
    "SpawnPoint": { "Name": "start" }
  }
},
```

| Component | Why the hero has it |
| --- | --- |
| `Collider` | Its 16x16 box, used from the next step on |
| `Script` | Runs `hero.gs` for this object |
| `RoomTraveler` | It goes along when the game changes rooms |
| `CameraTarget` | The camera follows it |

Then delete the folder `assets/global/lib/walker` and change `main` so that it no longer runs the walker, but finds touching objects instead.

`game.gs`:

```go
func main() {
	engine.Collision()
```

Close `main` with a `}` on the next line for now; step 5 adds one more call.

Save `game.gs` last, and walk again.
The hero stops at the edges of the room now.

If a file has a mistake, run `wpix assets check`: it lists missing files and broken references.

## 4. Add gems

First give the collision layers names, so you can remember what the numbers mean.
Every key of `game.json` but the last ends with a comma, so add one after `start`.

`game.json`:

```json
"collisionLayers": [
  { "name": "hero", "layer": 1 },
  { "name": "thing", "layer": 2 }
],
```

A `Collider` has two bit masks: `Layer` says what it *is*, and `Mask` says what it *reacts to*.
Layer number 1 is the bit `1 << 1`, which is 2, and layer number 2 is the bit 4.
The hero above has `"Layer": 2`.
A gem is on layer `thing` and reacts to the hero.

You want several gems, so make a **prefab**, an object that rooms place as often as they like.
Create `assets/start/gem.prefab.json`:

```json
{
  "name": "Gem",
  "objects": [
    {
      "id": "gem",
      "components": {
        "Transform": { "Scale": { "X": 0.5, "Y": 0.5 } },
        "Sprite": {
          "ID": "global/sprites/player.png",
          "Tint": "#40e0a0ff",
          "Origin": { "X": 0.5, "Y": 0.5 }
        },
        "Collider": {
          "Offset": { "X": -8, "Y": -8 },
          "Size": { "X": 16, "Y": 16 },
          "Layer": 4,
          "Mask": 2
        },
        "Script": { "File": "start/gem.gs" }
      }
    }
  ]
}
```

It reuses the player's picture, half as big and tinted.

Something has to count the gems, and more than one script will need the number.
Code and variables that scripts share live in a **script library**, a folder below `lib/`.
Create `assets/global/lib/score/score.gs`:

```go
package score

// Goal is the number of gems that open the door.
const Goal = 3

// Gems is how many gems the player has.
var Gems = 0

// Add counts n more gems.
func Add(n int) {
	Gems += n
}

// Done reports whether the player has all gems.
func Done() bool {
	return Gems >= Goal
}

// Reset starts the count again.
func Reset() {
	Gems = 0
}
```

The gem's behavior imports it by its path.
Create `assets/start/gem.gs`:

```go
package behavior

import "global/lib/score"

// Enter runs in the tick in which the hero touches the gem.
func Enter(self, other) {
	score.Add(1)
	world.Despawn(self)
}
```

`Enter` is called by the engine because the gem's `Mask` contains the hero's layer.
`other` is the object it touched.

Now place three gems in the room, in the list `objects`.

`assets/start/start.world.json`:

```json
{
  "id": "gem-1",
  "layer": "main",
  "runtime/prefab": "start/gem.prefab.json",
  "components": { "Transform": { "Pos": { "X": 100, "Y": 40 } } }
},
{
  "id": "gem-2",
  "layer": "main",
  "runtime/prefab": "start/gem.prefab.json",
  "components": { "Transform": { "Pos": { "X": 160, "Y": 150 } } }
},
{
  "id": "gem-3",
  "layer": "main",
  "runtime/prefab": "start/gem.prefab.json",
  "components": { "Transform": { "Pos": { "X": 220, "Y": 40 } } }
},
```

A placed prefab lists only what differs, here the position.
Restart the game and walk over a gem: it disappears.

## 5. Show the count

Text on the screen must not move with the camera and must be above every room.
Give the game a [screen layer](../engine/screen-layers.md) for it.

`game.json`:

```json
"screenLayers": [{ "id": "hud" }]
```

Create `assets/global/hud.prefab.json`:

```json
{
  "name": "HUD",
  "layer": "hud",
  "objects": [
    {
      "id": "gems",
      "components": {
        "Transform": { "Pos": { "X": 8, "Y": 8 } },
        "Label": { "Text": "Gems" },
        "ScreenSpace": {}
      }
    }
  ]
}
```

`ScreenSpace` makes `Pos` a position on the screen, with (0, 0) in the top-left corner.

The HUD belongs to the game and not to one room, so a **system** makes it.
A system is a struct type in a library; `Init` runs once and `Update` every tick.
Create `assets/global/lib/hud/hud.gs`:

```go
package hud

import "global/lib/score"

// Hud shows the number of gems in a corner of the screen.
type Hud struct {
	label Entity
}

// Init spawns the text once, when the game starts.
func (h *Hud) Init() {
	h.label = prefab.Spawn("global/hud.prefab.json")
}

// Update writes the current count into the text.
func (h *Hud) Update(dt) {
	if world.Alive(h.label) {
		h.label.Label.Text = "Gems " + string(score.Gems) + " of " + string(score.Goal)
	}
}
```

Behaviors run by themselves, but a system runs only when `main` adds it.

`game.gs`:

```go
func main() {
	engine.Collision()
	engine.System(engine.Simulate, "hud", "global/lib/hud", "Hud")
}
```

`engine.Simulate` is the [stage](../engine/engine.md#tick-order) for game logic.

## 6. Add a guard

The guard walks up and down, and sends the hero back to the start.
Create `assets/start/guard.gs`:

```go
package behavior

var Speed = 50.0   // +script:param min=-200 max=200 step=5
var Top = 30.0     // +script:param label="Turns at the top"
var Bottom = 160.0 // +script:param label="Turns at the bottom"

// Update walks up and down between Top and Bottom.
func Update(self, dt) {
	self.Transform.Pos.Y += Speed * dt
	y := self.Transform.Pos.Y
	if (y < Top && Speed < 0) || (y > Bottom && Speed > 0) {
		Speed = -Speed
	}
}

// Enter sends the hero back to the start.
func Enter(self, other) {
	camera.AddTrauma(0.5)
	room.GoTo("", "start")
}
```

`Speed = -Speed` changes only this guard, because parameters belong to the object.
`room.GoTo("", "start")` means: the current room, at the spawn point named `start`.
The engine fades out and in by itself.

`assets/start/start.world.json`:

```json
{
  "id": "guard",
  "layer": "main",
  "components": {
    "Transform": { "Pos": { "X": 190, "Y": 40 } },
    "Sprite": {
      "ID": "global/sprites/player.png",
      "Tint": "#ff5050ff",
      "Origin": { "X": 0.5, "Y": 0.5 }
    },
    "Collider": {
      "Offset": { "X": -8, "Y": -8 },
      "Size": { "X": 16, "Y": 16 },
      "Layer": 4,
      "Mask": 2
    },
    "Script": {
      "File": "start/guard.gs",
      "Params": { "Speed": 70 }
    }
  }
},
```

`Params` overrides the script's default for this guard.
Copy the object with another `id`, position and speed, and you have a second guard.

## 7. Add a door and an ending

The door is one more behavior.
Create `assets/start/door.gs`:

```go
package behavior

import "global/lib/score"

// Enter lets the hero through when all gems are collected.
func Enter(self, other) {
	if score.Done() {
		room.GoTo("end", "start")
	}
}
```

Place it as the last object of the room.

`assets/start/start.world.json`:

```json
{
  "id": "door",
  "layer": "main",
  "components": {
    "Transform": { "Pos": { "X": 300, "Y": 96 }, "Scale": { "X": 1, "Y": 2 } },
    "Sprite": {
      "ID": "global/sprites/player.png",
      "Tint": "#8080ffff",
      "Origin": { "X": 0.5, "Y": 0.5 }
    },
    "Collider": {
      "Offset": { "X": -8, "Y": -8 },
      "Size": { "X": 16, "Y": 16 },
      "Layer": 4,
      "Mask": 2
    },
    "Script": { "File": "start/door.gs" }
  }
}
```

A door that is always open needs no script: a [`RoomExit`](../engine/rooms.md#exits-spawns-and-travelers) component does it.

Now add the room `end` after `start`, in the list `rooms` of the same world.

`assets/start/start.world.json`:

```json
{
  "id": "end",
  "position": { "x": 0, "y": 400 },
  "size": { "x": 320, "y": 192 },
  "objects": [
    {
      "id": "end-point",
      "components": {
        "Transform": { "Pos": { "X": 160, "Y": 120 } },
        "SpawnPoint": { "Name": "start" }
      }
    },
    {
      "id": "message",
      "layer": "main",
      "components": {
        "Transform": { "Pos": { "X": 60, "Y": 60 } },
        "Label": { "Text": "You made it! Press Enter to play again." },
        "Script": { "File": "start/again.gs" }
      }
    }
  ]
}
```

`position` is where the room lies in the world, and the positions of its objects count from the room's own corner.
The hero is not in this room: it travels there.

Enter does nothing yet, because the game has no action for it.
Add one in the section `actions`, and bind it in the section `bindings`; mind the comma after the entry before it.

`assets/global/input/player.bindings.json`:

```json
"restart": { "kind": "button", "doc": "Start a new game." }
```

`assets/global/input/player.bindings.json`:

```json
"restart": [{ "control": "key:Enter" }, { "control": "pad:start" }]
```

Create `assets/start/again.gs`:

```go
package behavior

import "global/lib/score"

// Update waits for the restart action and starts a new game.
func Update(self, dt) {
	if input.Player(0).JustPressed("restart") {
		score.Reset()
		room.GoTo("start", "start")
	}
}
```

The gems are back after the restart: a room is loaded from its file each time the game enters it.
The count lives in a library, so it survives the change of rooms, and `score.Reset` has to clear it.

Play it through.
You have a game with a goal, a danger and an ending.

## 8. Share the game

```sh
wpix run --web                        # play it in the browser
wpix export --target windows_amd64    # a folder for Windows in build/export/windows_amd64/
wpix export --target web              # a web site in build/export/web/
```

[Ship a game](shipping.md) has the details for each platform.

## Where to go next

- [Concepts](concepts.md) explains the ideas behind the steps: objects, rooms, assets, the tick.
- [Edit visually](editing.md): place objects in Weakpixel Studio instead of typing JSON.
- [The goscript language](../engine/goscript.md) and [scripting the engine](../engine/scripting.md).
- [What do you want to do?](features.md) finds the page for a feature: animation, sound, physics, tiles, menus.

Ideas to try, from easy to harder:

1. Play a sound when a gem is collected: `sound.Play("global/sfx/gem.wav")` in `gem.gs`, with a file of your own ([audio](../engine/audio.md)).
2. Make the gems pulse with a [tween](../engine/scripting.md#tweens).
3. Replace the placeholder with an animated character ([animation](../engine/animation.md)).
4. Paint walls on a tile layer and let the hero collide with them ([worlds](../engine/worlds.md#layers), [`physics.MoveAndSlide`](../engine/physics.md#the-mover-component)).
