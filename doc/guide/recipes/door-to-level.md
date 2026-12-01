# A door to another level

The hero walks into a door in one level and arrives at a spawn point in another, behind a fade.

Uses: [rooms](../engine/rooms.md) (`room`), the [asset library](../engine/asset-library.md) layout.

The levels hold the door and the spawn points as Game Objects, so you place them in the level editor. In `start/start.level.json`:

```json
{
  "objects": [
    { "id": "start", "group": "room", "class": "SpawnPoint", "components": {
        "gfx:Transform": { "Pos": { "X": 60, "Y": 10 }, "PrevPos": { "X": 60, "Y": 10 }, "Rot": 0, "Scale": { "X": 1, "Y": 1 } },
        "room:Spawn": { "Name": "start" } } },
    { "id": "cave-door", "group": "room", "class": "ExitArea", "components": {
        "gfx:Transform": { "Pos": { "X": 100, "Y": 0 }, "PrevPos": { "X": 100, "Y": 0 }, "Rot": 0, "Scale": { "X": 1, "Y": 1 } },
        "room:Exit": { "Target": "cave/cave", "Spawn": "from-start", "Size": { "X": 16, "Y": 32 },
                       "Trigger": 0, "Action": "", "Transition": "fade" } } }
  ]
}
```

In `cave/cave.level.json`:

```json
{
  "objects": [
    { "id": "from-start", "group": "room", "class": "SpawnPoint", "components": {
        "gfx:Transform": { "Pos": { "X": 40, "Y": 200 }, "PrevPos": { "X": 40, "Y": 200 }, "Rot": 0, "Scale": { "X": 1, "Y": 1 } },
        "room:Spawn": { "Name": "from-start" } } }
  ]
}
```

In Go, install the director once, before the first `Update`:

```go
// SetUpRooms installs the room director, creates the hero and enters the
// first room at its spawn point "start". The hero is a traveler: it triggers
// exits, moves to the spawn point and survives the swap.
func SetUpRooms(e *game.Engine) (*room.Rooms, ecs.Entity) {
	rooms := room.Install(e, room.Config{})
	hero := ecs.NewEntity2(e.World(), gfx.Transform{}, room.Traveler{})
	rooms.Start("start/start", "start")
	return rooms, hero
}
```

How it works:

- The exit is the rectangle from its `Pos` (the top-left corner) with `Size`. `Trigger` 0 fires when a traveler walks in; 1 waits for the input action named in `Action` (a door that needs a button).
- The director covers the screen with the transition (`"fade"`), unloads the old room, loads the new one, moves every traveler to the spawn point, and uncovers. `rooms.Busy()` is true meanwhile, and game systems are held.
- A room is a library level named by its base key (`cave/cave`), so its Tiled map loads with it when there is one.
- `rooms.GoTo("cave/cave", "from-start")` does the same from code, for a teleporter or a menu.

Tested in [door-to-level_test.go](door-to-level_test.go).
