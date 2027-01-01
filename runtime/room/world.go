package room

import (
	"slices"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/game"
)

// This file changes the world the game is in. The order, all behind the
// covered screen:
//
//  1. leaveWorld, once the target room could spawn: OnLeave, OnLeaveWorld and
//     the old script's Leave, with the old world complete.
//  2. The target room spawns, which installs the layers of its world.
//  3. changeWorld: the old rooms and all that belongs to the old world go.
//  4. enterWorld: OnEnterWorld and the new script's Enter.
//  5. findHero, for a world without a traveler (direct.go).
//  6. OnEnter, and the travelers are placed.

// WorldEntered describes a world the game entered, for Config.OnEnterWorld.
// The director also sends it as an event (system.EventsOf[WorldEntered]).
type WorldEntered struct {
	// From and To are world keys; From is "" for the first world, and To
	// when the world was restarted.
	From, To string
	// Room is the id of the room entered, Spawn the name of the spawn point
	// the travelers arrive on, "" for none.
	Room, Spawn string
}

// WorldLeft describes a world the game leaves, for Config.OnLeaveWorld. The
// director also sends it as an event (system.EventsOf[WorldLeft]).
type WorldLeft struct {
	// From and To are world keys, the same when the world restarts.
	From, To string
}

// WorldScripts runs the scripts that worlds name ("script" in the world
// file). Package script sets one as a World resource; without it the scripts
// of worlds do nothing.
type WorldScripts struct {
	// Ready reports whether the library is loaded with the assets it names,
	// or never will be. The world is entered once it is true.
	Ready func(library string) bool
	// Enter and Leave call the functions of these names of the library, for a
	// world of the scene s.
	Enter func(s *game.Scene, library string, ev WorldEntered)
	Leave func(s *game.Scene, library string, ev WorldLeft)
}

// RestartWorld leaves the current world and enters it again, in the room id
// ("" is its default room) with the travelers arriving on spawn, like a GoTo
// into another world. It returns false, and does nothing, while a transition
// runs and before the first world.
func (r *Rooms) RestartWorld(id, spawn string, opts ...Option) bool {
	if r.world == "" {
		return false
	}
	restart := func(o *options) { o.world, o.inWorld, o.restart = r.world, true, true }
	return r.GoTo(id, spawn, append(opts[:len(opts):len(opts)], restart)...)
}

// scene is the scene the director belongs to.
func (r *Rooms) scene() *game.Scene {
	if r.cfg.Scene != nil {
		return r.cfg.Scene
	}
	return r.e.Root()
}

// closeScenes pops the scenes above the director's: the director stands still
// under a menu that freezes the game, so the change would wait for it.
func (r *Rooms) closeScenes() { r.e.PopTo(r.scene()) }

// leaveWorld runs before the target room of a world change spawns. It returns
// false until the script of the new world is loaded, then leaves the old one.
func (r *Rooms) leaveWorld(next *worldfile.File) bool {
	scripts := r.scripts()
	if next.Script != "" && !scripts.Ready(next.Script) {
		return false
	}
	run := r.run
	if r.world == "" || run.left {
		return true
	}
	run.left = true
	r.applyCommands() // what the old world still had queued is part of it
	r.leave(Left{From: r.room, To: run.next.ID(), Room: r.current})
	ev := WorldLeft{From: r.world, To: run.world}
	if r.cfg.OnLeaveWorld != nil {
		r.cfg.OnLeaveWorld(ev)
	}
	if r.script != "" {
		scripts.Leave(r.scene(), r.script, ev)
	}
	system.EventsOf[WorldLeft](r.w).Send(ev)
	r.applyCommands()
	return true
}

// changeWorld ends the old world, whose layers next has already replaced:
// its rooms, the travelers and what the scene spawned in it go. next is the
// first room of the new one.
func (r *Rooms) changeWorld(next *game.Room) {
	r.applyCommands()
	if r.run.world == r.world {
		// A restart: nothing of the world is kept, also not what its rooms
		// would save when they unload below.
		r.memory.forgetWorld(r.world)
		for i := range r.scroll.loaded {
			r.scroll.loaded[i].forget = true
		}
	}
	old := slices.Clone(r.scroll.loaded)
	for _, l := range old {
		if l.live && !l.room.Unloaded() {
			r.takeTravelers(l.room)
		}
	}
	// Recorded for the new world from here on, also what OnLoad spawns.
	gone := r.e.BeginWorld(r.scene())
	r.adopt(next)
	for _, l := range old {
		switch {
		case l.room.Unloaded():
		case l.live:
			r.unload(l.room)
		default:
			r.discard(l.room)
		}
	}
	r.forgetUnloaded()
	r.e.DeleteWorldObjects(gone)
	r.holdTravelerAssets(r.travelingEntities()) // lets go of the old ones'
	clear(r.scroll.failed)
	r.e.ResetCameraFollow()
	r.e.ResetWorldLayers() // a restarted world still has what the game changed
}

// enterWorld runs the hooks of the world that was entered and creates at once
// what they spawned.
func (r *Rooms) enterWorld() {
	run := r.run
	before := map[ecs.Entity]bool{}
	for en := range r.travelers.Each() {
		before[en] = true
	}
	r.script = r.current.WorldFile().Script
	ev := WorldEntered{From: run.fromWorld, To: r.world, Room: r.room, Spawn: run.spawn}
	if r.cfg.OnEnterWorld != nil {
		r.cfg.OnEnterWorld(ev)
	}
	if r.script != "" {
		r.scripts().Enter(r.scene(), r.script, ev)
	}
	system.EventsOf[WorldEntered](r.w).Send(ev)
	r.applyCommands()
	for en := range r.travelers.Each() {
		run.newcomer = run.newcomer || !before[en]
	}
}

// applyCommands applies the queued commands of the World now. The director
// calls it between systems, when no view iterates.
func (r *Rooms) applyCommands() { system.CommandsOf(r.w).Apply(r.w) }

// scripts returns what runs the scripts of worlds, which does nothing when no
// package set it.
func (r *Rooms) scripts() *WorldScripts {
	if s := ecs.GetResourceOrNil[WorldScripts](r.w); s != nil {
		return s
	}
	return &WorldScripts{
		Ready: func(string) bool { return true },
		Enter: func(*game.Scene, string, WorldEntered) {},
		Leave: func(*game.Scene, string, WorldLeft) {},
	}
}
