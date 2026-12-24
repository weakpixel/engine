# Slow down on mud

The hero walks at half speed on mud tiles.

Uses: [tilesets](../engine/tilemaps.md), [worlds](../engine/worlds.md).

The mud tile says how fast one can walk on it, in a custom property of the tileset `swamp/ground.tsj` (edit it in Tiled):

```json
{ "type": "tileset", "name": "ground", "image": "ground.png", "imagewidth": 32, "imageheight": 16,
  "tilewidth": 16, "tileheight": 16, "tilecount": 2, "columns": 2, "margin": 0, "spacing": 0,
  "tiles": [ { "id": 1, "properties": [ { "name": "speed", "type": "float", "value": 0.5 } ] } ] }
```

The world paints with that tileset on the layer `ground`:

```json
{
  "format": "weakpixel.world",
  "version": 0,
  "name": "Swamp",
  "defaultRoom": "start",
  "tileSize": { "x": 16, "y": 16 },
  "layers": [{ "id": "ground", "kind": "tiles", "tilesets": ["ground"] }],
  "tilesets": [{ "id": "ground", "source": "swamp/ground.tsj" }],
  "rooms": [
    { "id": "start", "position": { "x": 0, "y": 0 }, "size": { "x": 32, "y": 16 },
      "layers": { "ground": { "width": 2, "height": 1, "tiles": [0, 1] } },
      "objects": [] }
  ]
}
```

The game reads the property of the tile under the hero:

```go
// GroundSpeed returns the speed factor of the ground tile at the world
// position feet: the tile's property "speed", 1 without one.
func GroundSpeed(r *game.Room, feet gfx.Vec2) float64 {
	tile, ok := r.TileAt("ground", feet)
	if !ok {
		return 1
	}
	speed, ok := tile.Props.Float("speed")
	if !ok {
		return 1
	}
	return speed
}
```

How it works:

- `Room.TileAt` takes a layer id and a position in the world. It reports false outside the room and on an empty cell.
- Pass the position of the feet, not the middle of the sprite. In a side view, look one pixel below the feet to hit the tile the hero stands on.
- With the room director, the room is `rooms.Current()`; without one it is what `LoadRoom` returned.
- A script does the same with `room.TileAt("ground", pos)` ([goscript API](../engine/goscript-api.md)).

Tested in [tile-properties_test.go](tile-properties_test.go).
