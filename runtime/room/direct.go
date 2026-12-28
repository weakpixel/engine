package room

import (
	"errors"
	"fmt"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/worldmap"
	"github.com/weakpixel/engine/xmath"
)

// This file starts a game in a room its author picked by hand. The hero is
// usually placed in one room and walks into the others, so the picked one may
// have none: then the director fetches it from the room it is placed in.

// Place is a room of a world: the world's key and the room's id, "" for the
// world's default room.
type Place struct{ World, Room string }

// StartDirect enters the room to like [Rooms.Start], for a run that shows a
// chosen room instead of the game's own first one.
//
// When no traveler exists once the room has spawned, the director takes the
// travelers, with what is attached to them, out of the default room of
// to.World, or else out of home, the room the game itself starts in (the
// zero Place for none). Those rooms load and unload while the screen is
// covered; no hook runs for them and no event is sent. Coming back to them
// later does not make a second hero, as after any walk between rooms.
//
// Travelers fetched this way arrive on spawn, else on the first spawn point
// of the room, else in its middle. A room without a hero anywhere runs without
// one, and that is not reported as a mistake. It returns false while a
// transition runs. Meant for development: the chosen room loads twice when
// the hero is fetched.
func (r *Rooms) StartDirect(to Place, spawn string, home Place) bool {
	return r.startDirect(to, spawn, home, "fade")
}

// startDirect is StartDirect behind the transition named transition.
func (r *Rooms) startDirect(to Place, spawn string, home Place, transition string) bool {
	if !r.GoTo(to.Room, spawn, InWorld(to.World), With(transition), Seconds(0, 0)) {
		return false
	}
	r.anyRoom = true
	r.run.hero = &heroFetch{home: home}
	return true
}

// heroFetch is the search for the travelers of a direct start.
type heroFetch struct {
	home Place
	// from are the rooms still to look in.
	from []Place
	// room is the room being looked in, nil before the first and after the
	// last one.
	room *game.Room
	// done is set once the search is over, or was not needed.
	done bool
	// fetched is set when travelers came from another room; layers is that
	// room's layer table.
	fetched bool
	layers  worldmap.LayerTable
}

// heroReady reports whether the target room, which has spawned, can become
// the current one. For a direct start without a traveler it unloads the room
// again and starts the search instead: a world installs its layers when one of
// its rooms spawns, so the target has to be the last one that does.
func (r *Rooms) heroReady() bool {
	run := r.run
	h := run.hero
	if h == nil || h.done || run.next == nil {
		return true
	}
	if r.hasTraveler() {
		h.done = true
		return true
	}
	target := Place{run.world, run.next.ID()}
	for _, p := range []Place{{run.world, run.next.WorldFile().DefaultRoom}, h.home} {
		if p.World != "" && p != target {
			h.from = append(h.from, p)
		}
	}
	if len(h.from) == 0 {
		h.done = true
		return true
	}
	r.e.UnloadRoom(run.next)
	run.next = nil
	r.fetchNext()
	return false
}

// fetchNext looks for the travelers in the next room, or loads the target
// again after the last one.
func (r *Rooms) fetchNext() {
	run, h := r.run, r.run.hero
	h.room = nil
	for len(h.from) > 0 && !h.fetched {
		p := h.from[0]
		h.from = h.from[1:]
		l, err := r.loadRoom(p.World, p.Room, toSearch)
		if err == nil {
			l.Hurry()
			h.room = l
			return
		}
		r.report(fmt.Errorf("room: looking for the hero in %q of %q: %w", p.Room, p.World, err))
	}
	h.done = true
	l, err := r.loadRoom(run.world, run.target, asTarget)
	if err != nil {
		run.failed = fmt.Errorf("room: GoTo %q: %w", run.name(), err)
		return
	}
	run.next = l
}

// fetching advances the search and reports whether it still runs.
func (r *Rooms) fetching() bool {
	h := r.run.hero
	if h == nil || h.room == nil {
		return false
	}
	l := h.room
	if !l.Done() {
		return true
	}
	if !l.Spawned() {
		r.report(fmt.Errorf("room: looking for the hero in %q: %w", l.Path(), errors.Join(l.Err(), errors.New("the room did not spawn"))))
	} else if r.hasTraveler() {
		h.fetched, h.layers = true, l.LayerTable()
		r.takeTravelers(l)
		// The assets of the travelers would unload with the room.
		r.holdTravelerAssets(r.travelingEntities())
	}
	r.e.UnloadRoom(l)
	r.fetchNext()
	return true
}

// hasTraveler reports whether the World has a traveler.
func (r *Rooms) hasTraveler() bool {
	for range r.travelers.Each() {
		return true
	}
	return false
}

// arrival is where fetched travelers go without a named spawn: the first
// spawn point of the current room, else its middle.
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
