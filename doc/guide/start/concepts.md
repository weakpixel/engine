# Concepts

This page explains the ideas that every other page uses.
Read it once after [your first game](first-game.md); the [glossary](#glossary) at the end is for looking things up.

- [Objects and components](#objects-and-components)
- [Systems and behaviors](#systems-and-behaviors)
- [The tick](#the-tick)
- [Worlds, rooms and layers](#worlds-rooms-and-layers)
- [Prefabs](#prefabs)
- [Assets, keys and packages](#assets-keys-and-packages)
- [Space and the camera](#space-and-the-camera)
- [Draw order](#draw-order)
- [Scenes](#scenes)
- [Input as actions](#input-as-actions)
- [How the parts work together](#how-the-parts-work-together)
- [Glossary](#glossary)

## Objects and components

Everything in a running game is an **entity**: a hero, a door, a spawn point, a line of text.
An entity is only an id.
What it is and does comes from its **components**, small pieces of data:

| An entity with | is |
| --- | --- |
| `Transform` | something at a position |
| `Transform`, `Sprite` | a picture at a position |
| `Transform`, `Sprite`, `Collider`, `Script` | a gem that reacts when the hero touches it |

There are no classes of objects.
To give a gem a sound, add a component; to make a wall invisible, remove its `Sprite`.
The files call an entity an **object**, or Game Object, when it is written in a world or a prefab.

The running game keeps all entities in one container, the ECS **World** (entity component system).
Do not mix it up with a *world file*, which describes levels.

The engine's components are listed in [components](../engine/components.md), and you can add your own in a [script library](../engine/scripting.md#script-libraries) or in [Go](../god/api-game-object.md).

## Systems and behaviors

Components hold data, code changes it.
There are two forms:

- A **behavior** is a script for one object, named by its `Script` component.
  Use it for what one thing does: a gem, a door, a guard.
- A **system** is code that runs once per tick for the whole game and goes through all entities with certain components.
  Use it for rules over many things, or for something no object owns, such as the score display.

The engine's own features are systems too: one moves bodies, one advances animations, one plays sounds.
You start most features by adding the right component, and their systems do the rest.

## The tick

The game advances in steps of a fixed length, 60 per second by default.
Each step is a **tick**, and in each one the engine runs the same **stages**:

| Stage | What runs |
| --- | --- |
| `Input` | Your code that reads input first, such as menus |
| `Simulate` | Game logic: behaviors, movement, collision |
| `Camera` | Tweens, the follow camera |
| `Post` | Your code that needs the finished positions; room changes |

After them the engine places attached objects, advances animations and particles, and prepares the picture and the sound.
Drawing happens separately, as often as the screen allows, and blends between ticks, so movement looks smooth.

Three rules follow from this:

- Multiply speeds by `dt`, the length of the tick in seconds.
- Spawning, deleting, and adding or removing components takes effect at the end of the stage, so a loop never sees half a change.
- The order of `engine.System` calls is the order within a stage.

The exact order is in [tick order](../engine/engine.md#tick-order).

## Worlds, rooms and layers

A **world file** (`*.world.json`) holds the levels of one area.
It has:

- **Rooms**: rectangles with a position in the world. The game loads one room, or the neighbours too when their [borders are open](../engine/rooms.md#open-borders).
- **Layers**, shared by all its rooms, from back to front. A layer has one kind: `tiles`, `image` or `objects`.
- **Objects** in each room, on the object layers.

The **room director** moves the hero: a `RoomExit` or `room.GoTo` names a room and a `SpawnPoint` in it.
When a room is left, its objects are deleted, and they start fresh from the file next time. An object with `Remember` is the exception: a collected coin stays gone ([rooms that remember](../engine/rooms.md#rooms-that-remember)).
What must last longer lives elsewhere: an entity with `RoomTraveler` goes along to the next room, and the variables of a script library stay.
Another world starts empty, without the hero of the last one: its [script](../engine/worlds.md#the-world-script) or its default room brings one.

More: [worlds](../engine/worlds.md), [rooms](../engine/rooms.md).

## Prefabs

A **prefab** (`*.prefab.json`) is an object, or a group of attached ones, in a file of its own.
Rooms place it and scripts spawn it (`prefab.Spawn`).
A placed prefab stores only its differences, called overrides, so a change of the prefab file reaches every copy.
A prefab can be based on another one.

More: [prefabs](../engine/game-objects.md#prefabs).

## Assets, keys and packages

An **asset** is a file the game loads: a picture, a sound, a script, a world.
Its **key** is its path below `assets/`, always with `/`: `forest/bat.png`.
Part of a file is named after a `#`: `player.anim.json#Run`.

The first folder decides when it is loaded:

| Folder | Loaded |
| --- | --- |
| `global/` | At the start, for the whole game |
| `boot/` | At the very start, for example a splash picture |
| any other | A **package**, loaded while a room or something else uses it |

Loading runs in the background.
A picture that is missing or not loaded yet is drawn as a magenta checkerboard, so a wrong key is easy to see.
Files you save during development are loaded again in the running game; objects already in the room keep their values.

Go code holds a loaded asset by a **handle**, a small value that stays the same when the file changes.

More: [the asset library](../engine/asset-library.md), [kinds of assets](../engine/asset-kinds.md).

## Space and the camera

- X grows to the right and Y grows **down**. One unit is one pixel of your art at zoom 1.
- `Transform.Pos` is where an object is. A sprite is drawn with its `Origin` there, a fraction of its size: (0.5, 0.5) is its center and (0.5, 1) its feet. Left out, it is the picture's own pivot, usually the center.
- In a world file, positions count from the corner of the object's room. In the running game they are positions in the whole world.
- The **logical screen**, 320x180 by default, is what the camera shows. It is scaled up to the window.
- The camera follows the object with a `CameraTarget`. An object with `ScreenSpace` ignores the camera; its position is a position on the screen.
- A child object with a `Parent` component moves with its parent ([hierarchy](../engine/hierarchy.md)).

## Draw order

The layers of the world draw in the order of its file, back to front.
A [screen layer](../engine/screen-layers.md) is a layer that is fixed to the screen, such as one for a HUD; it usually stands last.

Inside a layer, a component's `Layer` field (0 to 99) orders its objects, and a layer with `ySort` draws what is further down in front.

## Scenes

A **scene** is a set of systems that can cover the game: a pause menu, an inventory.
Scenes lie on a stack.
A pushed scene stops the game below it, unless its options say otherwise, and what it spawned is deleted when it is popped.

A scene is not a level.
Levels are rooms.

More: [scenes](../engine/engine.md#scenes).

## Input as actions

Code asks for **actions** such as `jump`, never for keys.
A bindings file says which keys, buttons and touch areas trigger an action, in groups called **mappings** that the game switches on and off, for example one for playing and one for menus.
Players can rebind them.

More: [input](../engine/input.md).

## How the parts work together

This is one second in the life of a gem:

1. The room loads. The director spawns its objects, and the gem's picture and script load with them.
2. The player holds D. The bindings turn it into the action `move`.
3. In `Simulate`, the hero's behavior reads `move` and changes `Transform.Pos`.
4. The collision system sees that the hero's box overlaps the gem's, and that the gem reacts to the hero's category.
5. The gem's behavior gets `Enter`, counts itself in a script library, plays a sound and deletes itself.
6. In `Camera`, the camera moves after the hero.
7. The engine collects what is visible and draws it.

Each step is a separate feature that knows only components, so you can replace any of them.

## Glossary

| Term | Meaning |
| --- | --- |
| Action | A named input such as `jump`, triggered by the controls a bindings file gives it |
| Asset | A file the game loads. Its key is its path below `assets/` |
| Behavior | A script for one object, `package behavior` |
| Component | A named piece of data on an entity |
| Entity | A thing in the running game; an id with components |
| Feature (of an object) | In the editor, a switch such as Collision that adds the right [components](../god/features.md) |
| GOD | Game Object Definition: the [JSON form](../god/game-object-definition.md) of components in worlds and prefabs, and the generated files that describe them |
| Group | A prefix that some components of a game have, as in `mylib.Health` |
| Handle | A value in Go code or a component that stands for a loaded asset |
| Key | The path of an asset, or the name of a component in a file |
| Layer | In a world, a named level of the draw order. In collision, one of 32 groups of colliders. `Layer` of a sprite is its order within a world layer |
| Library (script) | A folder of scripts below `lib/` that others import |
| Mapping | A group of input bindings that is switched on and off together |
| Category | What a collider is, such as `player` or `wall`; `ReactsTo` lists the categories it reacts to |
| Object | An entity as written in a world or prefab file |
| Package | A top-level folder of `assets/` that is loaded as one; also the first line of a script |
| Prefab | An object in a file of its own, to place or spawn |
| Resource | In Go, one value per game, such as the running tweens |
| Room | One area of a world |
| Runner | The Go form of a system with an `Init` and a `Run` method |
| Scene | A set of systems on a stack, such as a pause menu |
| Screen layer | A layer of a world that is fixed to the screen |
| Stage | A slot of the tick: `Input`, `Simulate`, `Camera`, `Post` |
| System | Code that runs once per tick for the whole game |
| Tick | One step of the game, 1/60 of a second by default |
| World | In Go and in scripts, the container of all entities. A world *file* holds rooms |
