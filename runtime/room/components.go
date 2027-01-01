package room

import "github.com/weakpixel/engine/gfx"

// ExitTrigger says what fires an [Exit].
//
// +game:enum
type ExitTrigger uint8

// Exit triggers.
const (
	// OnEnter fires when a Traveler walks into the area: it is inside this
	// tick and was outside the tick before, so a traveler that arrives on a
	// spawn inside an exit does not leave at once.
	OnEnter ExitTrigger = iota
	// OnAction fires when a Traveler inside the area presses the input
	// action named Exit.Action (a door that needs a button).
	OnAction
)

// Exit is an area that sends the travelers to another room. The area is the
// rectangle from the entity's Transform.Pos (its top-left corner) with Size,
// as a gfx.DebugShape rect draws it; rotation and scale are ignored. The
// director gives every exit such a debug shape, so the debug overlay and the
// editor show the area.
//
// +game:component:name=RoomExit
type Exit struct {
	// Target is the id of the room to go to ("loft"). Empty means the current
	// room (a teleport), or World's default room when World names another
	// world.
	Target string
	// World is the key of another world to go to
	// ("caves/caves.world.json"); empty is the current one. Target is then a room
	// of that world.
	World string
	// Spawn names the arrival point in the target room: a SpawnPoint with
	// that Name.
	Spawn string
	// Size is the width and height of the area, in world units.
	Size gfx.Vec2
	// Trigger says what fires the exit: 0 walking in (OnEnter), 1 an input
	// action (OnAction).
	Trigger ExitTrigger
	// Action is the input action an OnAction exit waits for ("interact"),
	// pressed by the traveler's PlayerSlot player (player 0 without one).
	Action string
	// Transition is the name of a registered transition; empty uses the
	// default ("fade" unless Config.Default says otherwise).
	Transition string
}

// Spawn names an arrival point at the entity's Transform.Pos.
//
// +game:component:name=SpawnPoint
type Spawn struct {
	// Name is what Exit.Spawn and Rooms.GoTo look for.
	Name string
}

// Traveler marks an entity that triggers exits, is moved to the spawn
// point and survives the room swap (the director takes it out of the old
// room before unloading it). The hero is a traveler.
//
// +game:component:name=RoomTraveler
type Traveler struct{}

// Remember makes the room remember the object while the room is unloaded: an
// object that was deleted stays away when the hero comes back, and a script
// keeps the values of its parameters (its exported top-level vars), which its
// Spawn then sees. Without it an object is as in the world file each time its
// room loads.
//
// The object needs an id, and in a prefab Remember belongs on the root. What
// travels with the hero is not remembered. [Rooms.Forget] and a restart of
// the world bring everything back. See doc/guide/engine/rooms.md.
//
// +game:component
type Remember struct {
	// Components names more components to keep as they are, by key, such as
	// "Transform" for a crate that was pushed away. An entity field of one
	// must refer to an object of the same room.
	Components []string
}
