package recipes_test

import (
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/room"
)

// The world of the recipe: the room "start" has a spawn point "start" and a
// door, an exit area that sends travelers to the spawn point "from-start" of
// the room "cave". Objects sit at positions relative to their room.
const forestWorld = `{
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
}`

// SetUpRooms installs the room director, creates the hero and enters the
// first room at its spawn point "start". The hero is a traveler: it triggers
// exits, moves to the spawn point and survives the swap.
func SetUpRooms(e *game.Engine) (*room.Rooms, ecs.Entity) {
	rooms := room.Install(e, room.Config{})
	hero := ecs.NewEntity2(e.World(), gfx.Transform{}, room.Traveler{})
	rooms.Start("forest/forest.world.json", "start", "start")
	return rooms, hero
}

func TestDoorToRoom(t *testing.T) {
	lib, err := library.Open(fstest.MapFS{
		"forest/forest.world.json": {Data: []byte(forestWorld)},
	})
	if err != nil {
		t.Fatal(err)
	}
	e, _ := newEngine(t, game.Config{Library: lib}, nil, "")
	rooms, hero := SetUpRooms(e)
	walking := false
	e.AddSystem(game.StageSimulate, "walk hero", func(*game.Context) {
		if walking {
			ecs.GetComp[gfx.Transform](e.World(), hero).Pos.X += 4
		}
	})

	tickUntil(t, e, "the first room", func() bool { return rooms.Room() == "start" && !rooms.Busy() })
	if pos := ecs.GetComp[gfx.Transform](e.World(), hero).Pos; pos != (gfx.Vec2{X: 60, Y: 10}) {
		t.Fatalf("hero at %v in the first room, want the spawn point (60, 10)", pos)
	}
	walking = true
	tickUntil(t, e, "the door", func() bool { return rooms.Busy() })
	walking = false
	tickUntil(t, e, "the transition", func() bool { return !rooms.Busy() })
	if rooms.Room() != "cave" {
		t.Fatalf("room %q after the door, want cave", rooms.Room())
	}
	if pos := ecs.GetComp[gfx.Transform](e.World(), hero).Pos; pos != (gfx.Vec2{X: 360, Y: 150}) {
		t.Errorf("hero at %v, want the spawn point (360, 150)", pos)
	}
}
