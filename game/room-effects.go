package game

// roomEffects is the engine's record of the active room, whose own layer
// effects show (worldfile.Room.Effects).
type roomEffects struct {
	// owner is the active room: the last one that spawned without
	// tilemap.SpawnOptions.KeepEffects or that ApplyRoomEffects picked; nil
	// for none.
	owner *Room
	// version is the version of owner's world the values were read from.
	version uint32
}

// ApplyRoomEffects makes rm the room whose own layer effects show, as if it
// had just spawned: what its "effects" in the world file set goes over the
// world's effects, field by field, and what the game changed in it before
// ([Engine.SetRoomLayerParam]) is gone. Several rooms can be loaded at
// once, and the last one to spawn without tilemap.SpawnOptions.KeepEffects
// is the one that shows; call this to pick another. When the room unloads,
// the last loaded room that showed its effects before, or spawned without
// KeepEffects, takes over, or else the world's effects show. It allocates
// nothing.
//
// It panics with `game: ApplyRoomEffects: not a spawned room` for a room that
// has not spawned, a document and an unloaded room.
func (e *Engine) ApplyRoomEffects(rm *Room) {
	if !rm.isSpawnedInWorld() {
		panic("game: ApplyRoomEffects: not a spawned room")
	}
	e.useRoomEffects(rm)
}

// useRoomEffects makes rm the active room.
func (e *Engine) useRoomEffects(rm *Room) {
	rm.effects = true
	e.effects.owner = rm
	e.showRoomEffects(true)
}

// showRoomEffects gives the installed world the active room's effects, or
// none when there is no such room or it is of another world, whose layers may
// have the same ids. entered says that the active room is another one than
// before, or starts again.
func (e *Engine) showRoomEffects(entered bool) {
	if e.installed == nil {
		return
	}
	owner := e.effects.owner
	if owner == nil {
		e.installed.in.SetRoom(nil, entered)
		return
	}
	room, _ := e.currentRoom(owner.world)
	e.effects.version = owner.world.latest.version
	if owner.world.ref != e.installed.world {
		e.installed.in.SetRoom(nil, entered)
		return
	}
	e.installed.in.SetRoom(room.Effects, entered)
}

// syncRoomEffects shows the active room's values again when its world was
// reloaded. Without a reload it is a version compare.
func (e *Engine) syncRoomEffects() {
	owner := e.effects.owner
	if owner == nil || e.Stores().Worlds().Version(owner.world.ref.world) == e.effects.version {
		return
	}
	// As for the camera: only once the new version is decoded.
	if e.currentRoom(owner.world); owner.world.latest.version != e.effects.version {
		e.showRoomEffects(false)
	}
}

// leaveRoomEffects is called when the room rm unloads.
func (e *Engine) leaveRoomEffects(rm *Room) {
	if e.effects.owner != rm {
		return
	}
	e.effects.owner = nil
	for i := len(e.rooms) - 1; i >= 0; i-- {
		// Not just any room, as for the camera: one loaded beside the
		// active one, such as a neighbor in the level editor, never shows
		// its values unasked.
		if o := e.rooms[i]; o != rm && o.effects && o.isSpawnedInWorld() {
			e.effects.owner = o
			break
		}
	}
	e.showRoomEffects(true)
}
