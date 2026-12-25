# Game settings: `game.json`

`game.json` holds the settings of a [script game](script-games.md): the title, the window, the screen, the input, the room the game opens with and the layers above every world.
It sits next to `game.gs`, is optional, and ships with the game.
`game.gs` keeps the rest of the description: systems, scenes, transitions, effects.

```json
{
  "title": "Mygame",
  "window": { "width": 960, "height": 540 },
  "screen": { "width": 320, "height": 180, "integerScale": false, "zoom": 1, "background": "#14121a" },
  "tps": 60,
  "startupScreen": true,
  "input": { "bindings": "global/input/player.bindings.json", "mappings": ["gameplay"], "players": 1 },
  "start": { "world": "start/start.world.json", "room": "start", "spawn": "" },
  "screenLayers": [{ "id": "status" }, { "id": "menus" }]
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

## One home per setting

Each setting is made in one of the two files, and you choose which.
A setting in both is an error that names both places, so neither file silently wins:

```
game.gs:4:2: engine.Title: game.json:2:3 sets "title" too; keep one of them
```

The width and height are one setting, `start` is one setting with its room and spawn point, and `input.mappings` counts against every `engine.Mapping` call.

Keep a setting in `game.gs` when it depends on something, such as `engine.DirectRun()`.

## Errors and reloading

Unknown and repeated keys, wrong types and bad values are all reported at once, each as `game.json:line:col: problem`.
Asset keys are checked when the engine loads them.

A saved `game.json` restarts the game in the same window, as a saved `game.gs` does ([script games](script-games.md#make-run-and-ship-a-game)).
A version with errors prints them, and the old game keeps running.
A changed title or window size applies at the restart; an unchanged one leaves a window the player resized alone.

`wpix schema` writes `game.schema.json`, which lets an editor complete and check the file ([tools](../tools.md#schema)).

## From Go

Package [`gameconfig`](../../../gameconfig/gameconfig.go) reads and edits the file without the engine.
`Parse` returns a `Config` whose unset fields are nil, and `Config.Pos` tells where a key stands.
`Set` and `Unset` change one key in the text and leave the rest as it is.
`scriptgame.ReadSource` reads both files of a game for `scriptgame.Load`.
