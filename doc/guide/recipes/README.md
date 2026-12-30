# Recipes

Short pages for common tasks. Each one solves a single task with the smallest code that works, says how it works, and links to the reference pages.
Every recipe's code is compiled and run by `go test ./...` from the `_test.go` file of the same name, and `TestRecipeSnippets` checks that the page shows that code.

New to the engine? Make [your first game](../start/first-game.md) first, or read [getting started with a Go game](../engine/getting-started.md).

The code is Go.
In a [script game](../engine/script-games.md) the worlds, prefabs and components of a recipe work the same, and its system becomes a [script system](../engine/scripting.md#running-a-script-system) or a [behavior](../engine/scripting.md#behaviors).
The page [What do you want to do?](../start/features.md) lists features that have no recipe.

| Recipe | Uses |
| --- | --- |
| [A pause menu](pause-menu.md) | A `game.Scene` that freezes the game below it |
| [A menu room and a pause overlay](menu-and-overlay.md) | A menu as a room, a pause screen as a prefab over the running room |
| [Spawn bullets](spawn-bullets.md) | Spawning and deleting from systems with `Commands`, a cooldown |
| [A door to another room](door-to-room.md) | `room` exits and spawn points placed in a world |
| [A hero for each world](hero-per-world.md) | A script for each world, which spawns the hero, and health that crosses in a library |
| [Walk from room to room](walk-between-rooms.md) | Rooms with open borders, which scroll without a transition |
| [Slow down on mud](tile-properties.md) | A tile's custom property at a position, `Room.TileAt` |
| [A platformer character](platformer-character.md) | `physics.MoveAndSlide`, gravity, a buffered jump |
| [A hit reaction](hit-reaction.md) | `collision.Enter` events, a tint tween, camera shake |
| [A moving platform](moving-platform.md) | A kinematic body that follows a tween and carries riders |

The recipes use plain components. In a game, declare them with `+game:component` so worlds, prefabs and the editor can set them ([Game Objects](../god/api-game-object.md)).
