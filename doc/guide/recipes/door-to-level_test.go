package recipes_test

import (
	"testing"
	"testing/fstest"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/asset/library"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/room"
)

// The level start/start: a spawn point "start" and a door, an exit area that
// sends travelers to the spawn point "from-start" of the level cave/cave.
const startLevel = `{
  "objects": [
    { "id": "start", "group": "room", "class": "SpawnPoint", "components": {
        "gfx:Transform": { "Pos": { "X": 60, "Y": 10 }, "PrevPos": { "X": 60, "Y": 10 }, "Rot": 0, "Scale": { "X": 1, "Y": 1 } },
        "room:Spawn": { "Name": "start" } } },
    { "id": "cave-door", "group": "room", "class": "ExitArea", "components": {
        "gfx:Transform": { "Pos": { "X": 100, "Y": 0 }, "PrevPos": { "X": 100, "Y": 0 }, "Rot": 0, "Scale": { "X": 1, "Y": 1 } },
        "room:Exit": { "Target": "cave/cave", "Spawn": "from-start", "Size": { "X": 16, "Y": 32 },
                       "Trigger": 0, "Action": "", "Transition": "fade" } } }
  ]
}`

// The arrival point in cave/cave.
const caveLevel = `{
  "objects": [
    { "id": "from-start", "group": "room", "class": "SpawnPoint", "components": {
        "gfx:Transform": { "Pos": { "X": 40, "Y": 200 }, "PrevPos": { "X": 40, "Y": 200 }, "Rot": 0, "Scale": { "X": 1, "Y": 1 } },
        "room:Spawn": { "Name": "from-start" } } }
  ]
}`

// SetUpRooms installs the room director, creates the hero and enters the
// first room at its spawn point "start". The hero is a traveler: it triggers
// exits, moves to the spawn point and survives the swap.
func SetUpRooms(e *game.Engine) (*room.Rooms, ecs.Entity) {
	rooms := room.Install(e, room.Config{})
	hero := ecs.NewEntity2(e.World(), gfx.Transform{}, room.Traveler{})
	rooms.Start("start/start", "start")
	return rooms, hero
}

func TestDoorToLevel(t *testing.T) {
	lib, err := library.Open(fstest.MapFS{
		"start/start.level.json": {Data: []byte(startLevel)},
		"cave/cave.level.json":   {Data: []byte(caveLevel)},
	})
	if err != nil {
		t.Fatal(err)
	}
	e, _ := newEngine(t, game.Config{Library: lib}, nil, "")
	rooms, hero := SetUpRooms(e)
	walking := false
	e.AddSystem(game.StageSimulate, func(*system.Context) {
		if walking {
			ecs.GetComp[gfx.Transform](e.World(), hero).Pos.X += 4
		}
	})

	tickUntil(t, e, "the first room", func() bool { return rooms.Room() == "start/start" && !rooms.Busy() })
	if pos := ecs.GetComp[gfx.Transform](e.World(), hero).Pos; pos != (gfx.Vec2{X: 60, Y: 10}) {
		t.Fatalf("hero at %v in the first room, want the spawn point (60, 10)", pos)
	}
	walking = true
	tickUntil(t, e, "the door", func() bool { return rooms.Busy() })
	walking = false
	tickUntil(t, e, "the transition", func() bool { return !rooms.Busy() })
	if rooms.Room() != "cave/cave" {
		t.Fatalf("room %q after the door, want cave/cave", rooms.Room())
	}
	if pos := ecs.GetComp[gfx.Transform](e.World(), hero).Pos; pos != (gfx.Vec2{X: 40, Y: 200}) {
		t.Errorf("hero at %v, want the spawn point (40, 200)", pos)
	}
}
