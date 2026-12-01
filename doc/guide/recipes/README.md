# Recipes

Short pages for common tasks. Each one solves a single task with the smallest code that works, says how it works, and links to the reference pages.
Every recipe's code is compiled and run by `go test ./...` from the `_test.go` file of the same name, and `TestRecipeSnippets` checks that the page shows that code.

New to the engine? Start with [getting started](../engine/getting-started.md), a tour of the project `wpix new` creates.

| Recipe | Uses |
| --- | --- |
| [A pause menu](pause-menu.md) | A `game.Scene` that freezes the game below it |
| [Spawn bullets](spawn-bullets.md) | Spawning and deleting from systems with `Commands`, a cooldown |
| [A door to another level](door-to-level.md) | `room` exits and spawn points placed in levels |
| [A platformer character](platformer-character.md) | `physics.MoveAndSlide`, gravity, a buffered jump |
| [A hit reaction](hit-reaction.md) | `collision.Enter` events, a tint tween, camera shake |
| [A moving platform](moving-platform.md) | A kinematic body that follows a tween and carries riders |

The recipes use plain components. In a game, declare them with `+game:component` so levels, prefabs and the editor can set them ([Game Objects](../god/api-game-object.md)).
