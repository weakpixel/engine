package recipes_test

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/runtime/camera"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/room"
)

// The world of the recipe: "meadow" and "woods" share an edge and are open,
// "shrine" is closed.
const pathWorld = `{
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
}`

// SetUpOpenRooms installs the room director and enters the first room. The
// camera follows the hero, a traveler, into every room with open borders.
func SetUpOpenRooms(e *game.Engine, onEnter func(room.Entered)) (*room.Rooms, ecs.Entity) {
	rooms := room.Install(e, room.Config{OnEnter: onEnter})
	hero := ecs.NewEntity3(e.World(), gfx.Transform{}, room.Traveler{}, camera.Target{})
	rooms.Start("path/path.world.json", "", "start")
	return rooms, hero
}

func TestWalkBetweenRooms(t *testing.T) {
	lib, err := library.Open(fstest.MapFS{"path/path.world.json": {Data: []byte(pathWorld)}})
	if err != nil {
		t.Fatal(err)
	}
	e, _ := newEngine(t, game.Config{Library: lib, Width: 320, Height: 192}, nil, "")
	var entered []string
	rooms, hero := SetUpOpenRooms(e, func(ev room.Entered) { entered = append(entered, ev.To) })
	x := func() float32 { return ecs.GetComp[gfx.Transform](e.World(), hero).Pos.X }
	walking := false
	e.AddSystem(game.StageSimulate, "walk hero", func(*game.Context) {
		if walking {
			ecs.GetComp[gfx.Transform](e.World(), hero).Pos.X += 4
		}
	})
	tickUntil(t, e, "the first room", func() bool { return rooms.Room() == "meadow" && !rooms.Busy() })
	walking = true
	tickUntil(t, e, "the edge of the shrine", func() bool {
		if rooms.Busy() {
			t.Fatal("a transition ran")
		}
		return x() >= 640
	})
	if want := []string{"meadow", "woods"}; !slices.Equal(entered, want) {
		t.Errorf("entered %q, want %q", entered, want)
	}
}
