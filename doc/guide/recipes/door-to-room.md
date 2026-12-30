# A door to another room

The hero walks into a door in one room and arrives at a spawn point in another, behind a fade.

Uses: [rooms](../engine/rooms.md) (`room`), [worlds](../engine/worlds.md).

The rooms hold the door and the spawn points as Game Objects, so you place them in the world editor. This is `forest/forest.world.json`:

```json
{
  "format": "weakpixel.world",
  "version": 0,
  "name": "Forest",
  "defaultRoom": "start",
  "tileSize": { "x": 16, "y": 16 },
  "layers": [{ "id": "things", "kind": "objects" }],
  "tilesets": [],
  "rooms": [
    { "id": "start", "position": { "x": 0, "y": 0 }, "size": { "x": 320, "y": 192 },
      "objects": [
        { "id": "start", "layer": "things", "components": {
            "Transform": { "Pos": { "X": 60, "Y": 10 } },
            "SpawnPoint": { "Name": "start" } } },
        { "id": "cave-door", "layer": "things", "components": {
            "Transform": { "Pos": { "X": 100, "Y": 0 } },
            "RoomExit": { "Target": "cave", "Spawn": "from-start", "Size": { "X": 16, "Y": 32 },
                           "Trigger": 0, "Action": "", "Transition": "fade" } } }
      ] },
    { "id": "cave", "position": { "x": 320, "y": 0 }, "size": { "x": 320, "y": 192 },
      "objects": [
        { "id": "from-start", "layer": "things", "components": {
            "Transform": { "Pos": { "X": 40, "Y": 150 } },
            "SpawnPoint": { "Name": "from-start" } } }
      ] }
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
	rooms.Start("forest/forest.world.json", "start", "start")
	return rooms, hero
}
```

How it works:

- The exit is the rectangle from its `Pos` (the top-left corner) with `Size`. `Trigger` 0 fires when a traveler walks in; 1 waits for the input action named in `Action` (a door that needs a button).
- `Target` is a room of the same world. To lead into another world, name that world's file in the exit's `World` field. A world [starts empty](../engine/rooms.md#several-worlds), except for entities Go code created itself, like this hero.
- The director covers the screen with the transition (`"fade"`), unloads the old room, loads the new one, moves every traveler to the spawn point, and uncovers. `rooms.Busy()` is true meanwhile, and game systems are held.
- `rooms.GoTo("cave", "from-start")` does the same from code, for a teleporter or a menu.

Tested in [door-to-room_test.go](door-to-room_test.go).
