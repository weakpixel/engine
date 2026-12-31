# What belongs to a world

A world owns everything that lives in it, and a script can say what that is ([guide](../guide/engine/worlds.md#the-world-script)).
The room director (`runtime/room/world.go`) changes worlds, `game` records what belongs to one, and package `script` runs the scripts.

## Why a world change is not a room change

A room change moves the hero inside one place: the layers, their effects and the map stay.
A world change replaces all of them.
The engine once carried the hero across and moved its draw layers to those of the same name, which failed when the next world had no such layer, and nothing said which spawned objects should go.
Now no object crosses, and only data does.

## Decisions

- **Every world starts empty, also one without a script.**
  Two rules, one for worlds with a script and one for those without, would make a world behave by where the player came from.
- **What crosses is a variable or a resource of a library.**
  Libraries already outlive rooms, a script needs no new call for it, and the author sees in one place what the game remembers.
- **The script is a library, named by its folder.**
  It can import, hold constants and use the checks and hot reload that libraries have.
  Worlds that share a setup name the same library, or import it.
- **Two functions, `Enter` and `Leave`.**
  `Enter` gets the world left and the spawn point, so a title world can tell a first start from a return.
  Both are optional, because a world may only want to save, or only to spawn.
- **`Leave` runs before the new room spawns.**
  The room installs the new world's layers when it spawns, and a script that still reads the old ones must see them.
  So the spawn waits in `SpawnOptions.BeforeSpawn`, which also holds it back until the next script is ready.
- **`Enter` runs before the hero is looked for and before `OnEnter`.**
  A hero that `Enter` spawns is placed like one that walked in, and code that sets up the camera for a room finds it.
- **A missing hero comes from the world's own default room.**
  That keeps worlds without a script working, with the hero placed in one room.
  The room the game starts in is not searched, because its hero belongs to another world.
- **Scenes above the director's close.**
  A pause menu freezes the scene below it, so the change would wait for the menu for ever, and its objects lie on layers that go away.
- **The first world closes nothing and deletes nothing**, so a title scene pushed at the start stays over it.
- **An edit never runs the script.**
  Objects that a script makes have no place in the document, so the level editor shows what the file says and Play shows the rest.

## Screen layers

A status display or a menu lies on a layer of the world with `"screen": true` ([guide](../guide/engine/screen-layers.md)).

- **In the world, not in `game.json`.**
  The list of the game reached into every world, although nothing of a world outlives it any more, and it needed a second set of calls for the same things.
  As world layers they share the table, the bands, the effects of a room, the script calls and the editor's layer list.
- **A flag on an objects layer, not a kind.**
  Everything an objects layer can do holds, and the flag only fixes its content to the screen.
- **The layer gives the objects `ScreenSpace`.**
  A prefab stays the same in a room and on the screen, and no spawn can forget the tag.
- **A room's objects on it show only in the current room.**
  Rooms next to it load ahead across open borders, and a hint must not show before the hero is there.
  The tag `gfx.ScreenHidden` takes the others out of the extract's queries, so a drawn object costs no check.
- **Its effect runs only while something is on it**, because a blur belongs to the menu that is open.
- **A scene is told its layer when it is pushed** (`Engine.PushOnLayer`), not when it is made: the number depends on the world the game is in.
- **A prefab names no layer.** The place that spawns it knows the world and its layers.
- **Render layers from 10000 up belong to the game**, for one that has no world.

## What the engine records

`Engine.BeginWorld` starts the record of a world for the scene the rooms belong to, and returns the one before, which `DeleteWorldObjects` deletes.
Everything that a scene owns through `Scene.Own` is recorded: spawns of scripts and behaviors, and `ctx.Spawn`.
Objects of a room are not, because the room deletes them; a traveler taken out of its room is.
Entities that Go code creates in the ECS itself are the game's, since the engine never sees them.

The record drops dead entities whenever it has doubled, so a game that spawns bullets for hours keeps a list as long as what is alive.

## Not built yet

- Studio's field for the script, and a preview of the hero at the spawn points while editing.
- Saving the objects of a world and bringing them back: a script keeps what it needs in `Leave`.
