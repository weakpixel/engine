package room

import "github.com/weakpixel/engine/game"

// PlayFrom enters the room at for a level editor that runs the game from the
// room it has open. Travelers the room places start where it has them.
// Else the world's script spawns the hero, or the director finds it in the
// default room of at.World ([Rooms.GoTo]), and it arrives on the first
// spawn point of the room or in its middle. A room without a hero anywhere is
// not reported as a mistake: an editor plays any room. Unlike StartDirect it
// does not cover the screen, because the editor's own view of the room shows
// until the room is current. [Rooms.Release] ends it.
//
// It returns false, and does nothing, for a director that is in use, that
// does not follow the hero (Config.NoExits), or whose rooms belong to a
// scene (Config.Scene), which may not be pushed.
func (r *Rooms) PlayFrom(at Place) bool {
	if r.current != nil || r.run != nil || r.cfg.NoExits || r.cfg.Scene != nil {
		return false
	}
	return r.startDirect(at, "", "cut")
}

// Release ends what the director does and hands its rooms over, for the level
// editor that called [Rooms.PlayFrom] and takes the World back: a transition
// stops where it is, no room is current anymore, and the loaded rooms, in
// load order, are the caller's to unload (game.Engine.UnloadRoom). No hook runs and no event is sent. Travelers stay alive, but no
// longer hold their assets, the rooms remember nothing ([Remember]), and what the world's script spawned is the
// caller's to delete.
//
// [Rooms.Start] enters the next room as if it were the first.
func (r *Rooms) Release() []*game.Room {
	if run := r.run; run != nil {
		run.tr.End(&run.frame)
		if run.release != nil {
			run.release()
		}
		if run.next != nil && !run.swapped {
			r.discard(run.next)
		}
		r.e.UnloadRoom(run.search)
		r.run, r.seq = nil, seq{}
	}
	r.releaseLate()
	if r.scroll.slide != nil {
		r.e.CameraRig().Snap() // ends the glide
		r.endSlide()
	}
	r.clearReach()
	r.e.ResetCameraFollow()
	rooms := r.Loaded()
	for _, l := range r.scroll.loaded {
		if !l.live {
			r.e.UnloadRoom(l.room)
		}
	}
	if r.held != nil {
		r.held.Release()
		r.held = nil
	}
	r.scroll, r.carried = scroll{}, nil
	r.memory.rooms = nil
	r.room, r.world, r.script, r.current = "", "", "", nil
	r.e.BeginWorld(nil)
	r.entered, r.scrolled, r.anyRoom = false, false, false
	return rooms
}
