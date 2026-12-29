# Game settings: `game.json`

`game.json` holds the settings of a [script game](script-games.md): the title, the window, the screen, the input, the room the game opens with, the layers above every world, the names of the collision layers, the room transitions, the effects over the picture and where the objects' scripts run.
It sits next to `game.gs`, is optional, and ships with the game.
`game.gs` keeps the rest of the description: systems, scenes, layer groups and passes.

```json
{
  "title": "Mygame",
  "window": { "width": 960, "height": 540 },
  "screen": { "width": 320, "height": 180, "integerScale": false, "zoom": 1, "background": "#14121a" },
  "tps": 60,
  "startupScreen": true,
  "input": { "bindings": "global/input/player.bindings.json", "mappings": ["gameplay"], "players": 1 },
  "start": { "world": "start/start.world.json", "room": "start", "spawn": "" },
  "screenLayers": [{ "id": "status" }, { "id": "menus" }],
  "collisionLayers": [{ "name": "player", "layer": 1 }, { "name": "wall", "layer": 4 }],
  "transitions": [{ "name": "dissolve", "shader": "global/fx/dissolve.kage", "out": 0.05, "in": 0.7 }],
  "defaultTransition": "dissolve",
  "post": [{ "name": "bloom", "bloom": { "threshold": 0.8, "strength": 0.6 } }],
  "scripts": { "objects": "simulate" }
}
```

Every key is optional, and a key left out keeps the default.
Paths are asset keys.

| Key | Sets | Same as in `game.gs` | Default |
| --- | --- | --- | --- |
| `title` | The window title | `engine.Title`, `ebiten.SetWindowTitle` | `Weakpixel game` |
| `window.width`, `window.height` | The window size, always both | `engine.Window`, `ebiten.SetWindowSize` | 1280x720 |
| `screen.width`, `screen.height` | The logical screen, always both | `engine.Resolution` | 320x180 |
| `screen.integerScale` | Scaling by whole numbers only | `engine.IntegerScale` | `false` |
| `screen.zoom` | The camera zoom, greater than 0 | `engine.Zoom` | 1 |
| `screen.background` | The clear color, `#rrggbb` or `#rrggbbaa` | `engine.Background` | black |
| `tps` | Ticks per second | `engine.TPS` | 60 |
| `startupScreen` | Whether the startup screen shows | `engine.Startup` | `true` |
| `input.bindings` | The [bindings file](input.md) | `engine.Bindings` | none |
| `input.mappings` | The mappings every player starts with | `engine.Mapping`, once per name | none |
| `input.players` | The number of player slots, 1 to 8 | `engine.Players` | 1 |
| `start.world` | The [world](worlds.md) the game opens with, a `*.world.json` | `engine.StartWorld` | required, here or there |
| `start.room`, `start.spawn` | The room, and the spawn point the hero arrives on | `engine.StartWorld` | the world's default room, none |
| `screenLayers` | The [screen layers](screen-layers.md), back to front: a list of `{id, effect}` | none; Go games set `game.Config.ScreenLayers` | none |
| `collisionLayers` | The [names of collision layers](#collision-layers) | none; Go games call `collision.NameLayers` | none |
| `transitions` | The [transitions](#transitions) that room exits choose from | `engine.Transition`, without times | none |
| `defaultTransition` | The transition of exits that name none | `Default` of `engine.RoomConfig` | `fade` |
| `post` | The [effects over the finished picture](#post-effects), in order | `engine.Bloom`, `engine.PostPass`, `engine.FinalPass`, without names | none |
| `scripts.objects` | The [stage of the objects' scripts](#scripts), or `none` | `engine.Behaviors` | `simulate` |

## Collision layers

Each entry of `collisionLayers` names one of the 32 [collision layers](collision.md):

| Field | Meaning |
| --- | --- |
| `name` | What the `collisionLayer` of a world's [tile layer](worlds.md#layers) and `collision.Layer(name)` in scripts use |
| `layer` | The number of the layer, 0 to 31. In a collider's `Layer` and `Mask` it is the bit `1 << layer` |

A name and a number are listed once.
A world whose tile layer has a `collisionLayer` that is not listed does not load, and `wpix assets check` reports it.

## Transitions

Each entry of `transitions` is a room transition drawn by a [shader](rooms.md#a-shader):

| Field | Meaning |
| --- | --- |
| `name` | What an exit (`RoomExit.Transition`) and `room.GoToWith` choose it by. `fade` and `cut` are built in and cannot be defined here |
| `shader` | The asset key of the `.kage` file |
| `out`, `in` | Seconds to cover the old room and to uncover the new one; 0 is at once. Left out, the transition takes the `Out` and `In` of `engine.RoomConfig` |

Exits choose by name, so two exits of one room can use different transitions, and two entries can share a shader with other times.
`defaultTransition` may name an entry, a built-in one, or one that `engine.Transition` defines.

## Post effects

Each entry of `post` is an effect over the finished picture, the [screen layers](screen-layers.md) included:

```json
"post": [
  { "name": "bloom", "bloom": { "threshold": 0.8, "strength": 0.6, "radius": 1 } },
  { "name": "grade", "shader": "global/fx/grade.kage", "params": [0.2, 0, 0, 0] },
  { "name": "crt", "shader": "global/fx/crt.kage", "params": [0.35, 0, 0, 0], "final": true }
]
```

| Field | Meaning |
| --- | --- |
| `name` | What [scripts](post-processing.md#effects-by-name) switch and change it by: `screen.SetPost("crt", false)` |
| `shader`, `params` | A `.kage` file that draws the picture anew ([post-processing](post-processing.md#post-processing)), and the four numbers it reads |
| `bloom` | Instead of a shader: the bright parts of the whole picture glow. Its fields are those of [a layer's glow](worlds.md#a-layer-that-glows) |
| `off` | `true` starts it switched off, for an effect that a menu or a script turns on |
| `final` | `true` runs the shader at the resolution of the window, for scanlines ([final pass](post-processing.md#final-pass-window-resolution)). Only the last entry can have it |

The effects run in the order of the list, and before the passes of `game.gs`.
For an effect that belongs to one world or one room, or that must leave the HUD alone, use [the effect of a layer](worlds.md#a-rooms-own-effects) with `sampleBelow` on the front layer of the world.

## Scripts

`scripts` says how scripts run.

A script game runs the [`Script` components](scripting.md#behaviors) of its objects without a call.
`scripts.objects` names the stage of the root's runner: `input`, `simulate` (the default), `camera` or `post`, the stages of [the tick](engine.md#tick-order).
`none` runs no object scripts.
Any other value is an error that lists these five.

The runner is added after every system that `game.gs` adds, so in its stage the objects' scripts run after those systems, and after the collision events of the tick are sent.
`engine.Behaviors(stage)` in `game.gs` puts the runner at the place of its call instead, among the systems of its stage.
It is the other home of the setting: `game.json` with `scripts.objects` and a `game.gs` that calls `engine.Behaviors` is the usual error, and a second call is an error too.
Scenes do not get a runner by default: a scene whose objects have scripts calls `scene.Behaviors(stage)`.

## One home per setting

Each setting is made in one of the two files, and you choose which.
A setting in both is an error that names both places, so neither file silently wins:

```
game.gs:4:2: engine.Title: game.json:2:3 sets "title" too; keep one of them
```

The width and height are one setting, `start` is one setting with its room and spawn point, and `input.mappings` counts against every `engine.Mapping` call.
Transitions may live in both files, but each name in one of them:

```
game.gs:5:2: engine.Transition: game.json:9:22 defines the transition "dissolve" too; keep one of them
```

Both files may add post effects, but only one of them the final pass:

```
game.gs:7:2: engine.FinalPass: game.json:12:5 defines the final pass "crt" too; keep one of them
```

Keep a setting in `game.gs` when it depends on something, such as `engine.DirectRun()`.

## Errors and reloading

Unknown and repeated keys, wrong types and bad values are all reported at once, each as `game.json:line:col: problem`.
A `defaultTransition` that neither file defines is an error too.
Asset keys are checked when the engine loads them; [`wpix assets check`](../tools.md#assets) finds a missing shader of a transition or a post effect before that.

A saved `game.json` restarts the game in the same window, as a saved `game.gs` does ([script games](script-games.md#make-run-and-ship-a-game)).
A version with errors prints them, and the old game keeps running.
A changed title or window size applies at the restart; an unchanged one leaves a window the player resized alone.
The level editor in Weakpixel Studio does not restart for a change of `post` alone: the open room shows the new effects at once.

`wpix schema` writes `game.schema.json`, which lets an editor complete and check the file ([tools](../tools.md#schema)).

## From Go

Package [`gameconfig`](../../../support/gameconfig/gameconfig.go) reads and edits the file without the engine.
`Parse` returns a `Config` whose unset fields are nil, and `Config.Pos` tells where a key stands.
`Set` and `Unset` change one key in the text and leave the rest as it is.
`scriptgame.ReadSource` reads both files of a game for `scriptgame.Load`.
