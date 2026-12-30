package game

import (
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
)

// roomEffects is the engine's record of the active room, whose own layer
// effects show (worldfile.Room.Effects).
type roomEffects struct {
	// owner is the active room: the last one that spawned without
	// tilemap.SpawnOptions.KeepEffects or that ApplyRoomEffects picked; nil
	// for none.
	owner *Room
	// version is the version of owner's world the values were read from.
	version uint32
	// screenChanged says that owner or the spawned rooms changed since
	// syncScreenObjects ran.
	screenChanged bool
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
	e.useRoomEffects(rm, 0)
}

// EaseRoomEffects is [Engine.ApplyRoomEffects] with a change that takes the
// given seconds of real time, also while the game is held or paused: the
// params and the clear color of every layer effect move from what they show
// now to rm's. What cannot be in between changes at once: another shader or
// blend mode, and an effect with a shader that one of the rooms does not
// have. Zero or less changes everything at once. The room director calls it
// at open borders. It allocates nothing.
//
// It panics with `game: EaseRoomEffects: not a spawned room` as
// [Engine.ApplyRoomEffects] does.
func (e *Engine) EaseRoomEffects(rm *Room, seconds float32) {
	if !rm.isSpawnedInWorld() {
		panic("game: EaseRoomEffects: not a spawned room")
	}
	e.useRoomEffects(rm, seconds)
}

// useRoomEffects makes rm the active room, within the given seconds.
func (e *Engine) useRoomEffects(rm *Room, seconds float32) {
	rm.effects = true
	e.effects.owner = rm
	e.effects.screenChanged = true
	e.showRoomEffects(true, seconds)
}

// showRoomEffects gives the installed world the active room's effects, or
// none when there is no such room or it is of another world, whose layers may
// have the same ids. entered says that the active room is another one than
// before, or starts again; seconds is how long the change to it takes.
func (e *Engine) showRoomEffects(entered bool, seconds float32) {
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
	if entered && seconds > 0 {
		e.installed.in.EaseRoom(room.Effects, seconds)
		return
	}
	e.installed.in.SetRoom(room.Effects, entered)
}

// advanceRoomEffects moves the effects on that [Engine.EaseRoomEffects]
// started, by one tick.
func (e *Engine) advanceRoomEffects() {
	if e.installed != nil {
		e.installed.in.Advance(float32(e.clock.Unscaled.Seconds()))
	}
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
		e.showRoomEffects(false, 0)
	}
}

// leaveRoomEffects is called when the room rm unloads.
func (e *Engine) leaveRoomEffects(rm *Room) {
	if e.effects.owner != rm {
		return
	}
	e.effects.owner = nil
	e.effects.screenChanged = true
	for i := len(e.rooms) - 1; i >= 0; i-- {
		// Not just any room, as for the camera: one loaded beside the
		// active one, such as a neighbor in the level editor, never shows
		// its values unasked.
		if o := e.rooms[i]; o != rm && o.effects && o.isSpawnedInWorld() {
			e.effects.owner = o
			break
		}
	}
	e.showRoomEffects(true, 0)
}

// syncScreenObjects shows the objects that the active room placed on its
// world's screen layers and hides those of the other rooms: rooms that are
// loaded side by side share the screen, not their hints and signs. It changes
// components, so it runs between systems, right before the frame is
// collected. Without another active room or a new one it does nothing.
func (e *Engine) syncScreenObjects() {
	if !e.effects.screenChanged {
		return
	}
	e.effects.screenChanged = false
	for _, rm := range e.rooms {
		if !rm.isSpawnedInWorld() {
			continue
		}
		hide := e.effects.owner != nil && rm != e.effects.owner
		for _, en := range rm.world.screen {
			if e.world.IsAlive(en) {
				setScreenHidden(e.world, en, hide)
			}
		}
	}
}

func setScreenHidden(w *ecs.World, en ecs.Entity, hide bool) {
	switch has := ecs.HasComp[gfx.ScreenHidden](w, en); {
	case hide && !has:
		ecs.SetComp(w, en, gfx.ScreenHidden{})
	case !hide && has:
		ecs.RemoveComp[gfx.ScreenHidden](w, en)
	}
}
