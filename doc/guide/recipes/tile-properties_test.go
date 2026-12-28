package recipes_test

import (
	"bytes"
	"image"
	"image/png"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/runtime/tilemap"
)

// The tileset: tile 0 is grass, tile 1 is mud.
const groundTileset = `{ "type": "tileset", "name": "ground", "image": "ground.png", "imagewidth": 32, "imageheight": 16,
  "tilewidth": 16, "tileheight": 16, "tilecount": 2, "columns": 2, "margin": 0, "spacing": 0,
  "tiles": [ { "id": 1, "properties": [ { "name": "speed", "type": "float", "value": 0.5 } ] } ] }`

// A room of two cells, grass and mud.
const swampWorld = `{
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
}`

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

func TestTileProperties(t *testing.T) {
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 32, 16))); err != nil {
		t.Fatal(err)
	}
	lib, err := library.Open(fstest.MapFS{
		"swamp/swamp.world.json": {Data: []byte(swampWorld)},
		"swamp/ground.tsj":       {Data: []byte(groundTileset)},
		"swamp/ground.png":       {Data: img.Bytes()},
	})
	if err != nil {
		t.Fatal(err)
	}
	e, _ := newEngine(t, game.Config{Library: lib}, nil, "")
	r, err := e.LoadRoom("swamp/swamp.world.json", "start", tilemap.SpawnOptions{})
	if err != nil {
		t.Fatal(err)
	}
	tickUntil(t, e, "the room", r.Spawned)

	for _, tt := range []struct {
		name string
		feet gfx.Vec2
		want float64
	}{
		{"grass", gfx.Vec2{X: 8, Y: 8}, 1},
		{"mud", gfx.Vec2{X: 24, Y: 8}, 0.5},
		{"outside the room", gfx.Vec2{X: 40, Y: 8}, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := GroundSpeed(r, tt.feet); got != tt.want {
				t.Errorf("GroundSpeed(%v) = %v, want %v", tt.feet, got, tt.want)
			}
		})
	}
}
