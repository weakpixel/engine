package room

import (
	"errors"
	"fmt"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/xmath"
)

// This file finds the hero of a world that is entered in a room without one.
// The hero of a simple world is placed in its default room and walks into the
// others, so whoever enters another room first gets it from there.

// Place is a room of a world: the world's key and the room's id, "" for the
// world's default room.
type Place struct{ World, Room string }

// StartDirect enters the room to like [Rooms.Start], for a run that shows a
// chosen room instead of the game's own first one. Unlike Start it covers the
// screen while the room loads, and a room without a hero anywhere is not
// reported as a mistake. It returns false while a transition runs.
func (r *Rooms) StartDirect(to Place, spawn string) bool {
	return r.startDirect(to, spawn, "fade")
}

// startDirect is StartDirect behind the transition named transition.
func (r *Rooms) startDirect(to Place, spawn, transition string) bool {
	if !r.GoTo(to.Room, spawn, InWorld(to.World), With(transition), Seconds(0, 0)) {
		return false
	}
	r.anyRoom = true
	return true
}

// findHero starts loading the default room of a world that was entered in
// another room and has no traveler. The room is only searched: no hook runs
// for it, and coming to it later does not make a second hero, as after any
// walk between rooms.
func (r *Rooms) findHero() {
	run := r.run
	if !run.enters || run.next == nil || r.hasTraveler() {
		return
	}
	id := r.current.WorldFile().DefaultRoom
	if id == r.room {
		return
	}
	l, err := r.loadRoom(r.world, id, toSearch)
	if err != nil {
		r.report(fmt.Errorf("room: looking for the hero in %q of %q: %w", id, r.world, err))
		return
	}
	l.Hurry()
	run.search = l
}

// searching reports whether the search of findHero still runs. It ends it
// once the room has spawned: the travelers, with what is attached to them,
// stay, and the room unloads in the same tick, so no frame shows it.
func (r *Rooms) searching() bool {
	run := r.run
	l := run.search
	if l == nil {
		return false
	}
	if !l.Done() {
		return true
	}
	run.search = nil
	if !l.Spawned() {
		r.report(fmt.Errorf("room: looking for the hero in %q: %w", l.Path(), errors.Join(l.Err(), errors.New("the room did not spawn"))))
	} else if r.hasTraveler() {
		run.newcomer = true
		r.takeTravelers(l)
		// The assets of the travelers would unload with the room.
		r.holdTravelerAssets(r.travelingEntities())
	}
	r.e.UnloadRoom(l)
	return false
}

// hasTraveler reports whether the World has a traveler.
func (r *Rooms) hasTraveler() bool {
	for range r.travelers.Each() {
		return true
	}
	return false
}

// arrival is where travelers that came with the world go without a named
// spawn: the first spawn point of the current room, else its middle.
func (r *Rooms) arrival() gfx.Vec2 {
	for _, o := range r.current.Objects() {
		if !r.w.IsAlive(o.Entity) || !ecs.HasComp[Spawn](r.w, o.Entity) {
			continue
		}
		if t := ecs.GetCompOrNil[gfx.Transform](r.w, o.Entity); t != nil {
			return t.Pos
		}
	}
	b := r.current.Bounds()
	return xmath.V((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2)
}
