# Walk from room to room

The hero walks across the edge of a room into the next one. The camera scrolls along, nothing fades, and the game still hears of the new room.

Uses: [open borders](../engine/rooms.md#open-borders) (`room`), [worlds](../engine/worlds.md).

Place the rooms side by side in the world editor and set `borders` to `"open"` for the world. This is `path/path.world.json`:

```json
{
  "format": "weakpixel.world",
  "version": 0,
  "name": "Path",
  "defaultRoom": "meadow",
  "borders": "open",
  "tileSize": { "x": 16, "y": 16 },
  "layers": [{ "id": "things", "kind": "objects" }],
  "tilesets": [],
  "rooms": [
    { "id": "meadow", "position": { "x": 0, "y": 0 }, "size": { "x": 320, "y": 192 },
      "objects": [
        { "id": "start", "layer": "things", "components": {
            "Transform": { "Pos": { "X": 60, "Y": 100 } },
            "SpawnPoint": { "Name": "start" } } }
      ] },
    { "id": "woods", "position": { "x": 320, "y": 0 }, "size": { "x": 320, "y": 192 },
      "objects": [] },
    { "id": "shrine", "position": { "x": 640, "y": 0 }, "size": { "x": 320, "y": 192 },
      "borders": "closed",
      "objects": [] }
  ]
}
```

In Go, install the director once, before the first `Update`:

```go
// SetUpOpenRooms installs the room director and enters the first room. The
// camera follows the hero, a traveler, into every room with open borders.
func SetUpOpenRooms(e *game.Engine, onEnter func(room.Entered)) (*room.Rooms, ecs.Entity) {
	rooms := room.Install(e, room.Config{OnEnter: onEnter})
	hero := ecs.NewEntity3(e.World(), gfx.Transform{}, room.Traveler{}, camera.Target{})
	rooms.Start("path/path.world.json", "", "start")
	return rooms, hero
}
```

How it works:

- `meadow` and `woods` are open and share an edge, so the hero walks from one into the other. `shrine` has closed borders: it does not load and does not show until an exit or `GoTo` leads there. Nothing stops the hero at a closed edge but your collision tiles.
- The director loads `woods` while it is still out of sight and unloads a room once it is far behind.
- `OnEnter` runs when the hero is in the new room, with `Entered.Scrolled` set. Change the music or show the room's name there.
- In a game of scripts, `engine.Rooms(engine.RoomConfig{OnEnter: ...})` does the same, and a behavior can have `RoomEnter(self, from)` ([scripting](../engine/scripting.md#behaviors)).

Tested in [walk-between-rooms_test.go](walk-between-rooms_test.go).
