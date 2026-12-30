# A hero for each world

The land has a hero who walks, the caves one who dives, and both share their health.

Uses: [the world script](../engine/worlds.md#the-world-script), [script libraries](../engine/scripting.md#script-libraries). This recipe is a [script game](../engine/script-games.md).

A world starts empty, so what both worlds know lives in a library, `global/lib/progress/progress.gs`:

```go
package progress

// Health is what the hero has left, in every world.
var Health = 3
```

The land's script `land/lib/setup/setup.gs` spawns its hero:

```go
package setup

func Enter(from, spawn) {
	prefab.Spawn("land/walker.prefab.json")
}

func Leave(to) {
	print("off to", to)
}
```

The caves' script `caves/lib/setup/setup.gs` spawns another, and the way down costs health:

```go
package setup

import "global/lib/progress"

func Enter(from, spawn) {
	progress.Health--
	prefab.Spawn("caves/diver.prefab.json")
}
```

Each world names its script. This is `land/land.world.json`, with a door to the caves:

```json
{
  "format": "weakpixel.world",
  "version": 0,
  "defaultRoom": "shore",
  "script": "land/lib/setup",
  "tileSize": { "x": 16, "y": 16 },
  "layers": [{ "id": "actors", "kind": "objects" }],
  "tilesets": [],
  "rooms": [
    { "id": "shore", "position": { "x": 0, "y": 0 }, "size": { "x": 320, "y": 192 },
      "objects": [
        { "id": "start", "components": {
            "Transform": { "Pos": { "X": 40, "Y": 100 } },
            "SpawnPoint": { "Name": "start" } } },
        { "id": "door", "components": {
            "Transform": { "Pos": { "X": 200, "Y": 90 } },
            "RoomExit": { "World": "caves/caves.world.json", "Target": "", "Spawn": "entry",
                          "Size": { "X": 16, "Y": 32 }, "Trigger": 0, "Action": "", "Transition": "fade" } } }
      ] }
  ]
}
```

A hero is a prefab with a `RoomTraveler`, such as `land/walker.prefab.json`:

```json
{
  "objects": [
    { "id": "walker", "components": {
        "Transform": {}, "RoomTraveler": {},
        "Label": { "Text": "walker" } } }
  ]
}
```

How it works:

- `Enter` runs behind the covered screen, and the director puts the hero it spawned on the spawn point of the exit.
- The walker is deleted with the land. Coming back runs the land's `Enter` again.
- Between rooms of one world no script runs, and the hero goes along.
- `progress` is in `global/`, which stays loaded. A variable in `caves/lib/setup` would start anew with each visit.
- Every world runs on its own with `--world` ([running a chosen room](../engine/script-games.md#running-a-chosen-room)) and in the level editor's Play, because it needs no hero from elsewhere.

Tested in [hero-per-world_test.go](hero-per-world_test.go).
