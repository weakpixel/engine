package feature

import "github.com/weakpixel/engine/runtime/room"

// RoomExit sends travelers that enter the area to another room.
// +game:feature:label="Room exit",category=Rooms
type RoomExit struct {
	// +game:component
	Exit *room.Exit
}

// SpawnPoint is a named arrival point of a room.
// +game:feature:label="Spawn point",category=Rooms
type SpawnPoint struct {
	// +game:component
	Spawn *room.Spawn
}

// Traveler triggers room exits and moves between rooms: the hero.
// +game:feature:label="Travels between rooms",category=Rooms
type Traveler struct {
	// +game:component
	Traveler *room.Traveler
}

// Remembered keeps the object's state while its room is unloaded: a collected
// coin stays gone, an opened chest stays open.
// +game:feature:label="Remembered by the room",category=Rooms
type Remembered struct {
	// +game:component
	Remember *room.Remember
}
