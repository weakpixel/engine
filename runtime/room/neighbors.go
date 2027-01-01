package room

import (
	"errors"
	"fmt"
	"slices"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render/extract"
	"github.com/weakpixel/engine/runtime/tilemap"
	"github.com/weakpixel/engine/runtime/worldmap"
)

// This file is the set of rooms the director has loaded: the current one
// and, with open borders, the ones around the view. scroll.go moves the
// travelers and the camera through them.

const (
	// loadGap and unloadGap are the distances from the view, in views, up
	// to which a connected room loads and beyond which it unloads. The
	// space between them keeps a room from loading again and again while a
	// traveler walks back and forth.
	loadGap   = 1
	unloadGap = 2
)

// scroll is the state of open borders.
type scroll struct {
	// loaded are the director's rooms, the current one included, in load
	// order.
	loaded []loadedRoom
	// roomOf is the room of every object of the loaded rooms.
	roomOf map[ecs.Entity]*game.Room
	// layout is the layout of the current world, nil until it is needed.
	layout *layout
	// failed are the ids of neighbors that did not load. They are not tried
	// again until they are out of range.
	failed map[string]bool
	// late holds the game while a traveler is in a room that has not
	// spawned; nil while none is.
	late func()
	// slide ends the hold of a view that slides into the current room; nil
	// while none does.
	slide func()
	reach reachEase
	setup scrollSetup
}

// loadedRoom is a room of the director.
type loadedRoom struct {
	room *game.Room
	id   string
	// live is set once the room has spawned and OnLoad ran.
	live bool
	// watched are the objects the room has to remember, set with live.
	watched []watched
	// forget is set when the state of the room is not to be saved
	// ([Rooms.Forget]).
	forget bool
}

// Loaded returns the rooms the director has loaded and that have spawned,
// in load order: the current one, and with open borders the ones around the
// view. The slice is a copy.
func (r *Rooms) Loaded() []*game.Room {
	var out []*game.Room
	for _, l := range r.scroll.loaded {
		if l.live && !l.room.Unloaded() {
			out = append(out, l.room)
		}
	}
	return out
}

// At returns the loaded room whose rectangle contains the world position
// pos, the current one first, or nil. It allocates nothing.
func (r *Rooms) At(pos gfx.Vec2) *game.Room {
	if r.current != nil && r.current.Bounds().Contains(pos) {
		return r.current
	}
	for _, l := range r.scroll.loaded {
		if l.live && l.room.Bounds().Contains(pos) {
			return l.room
		}
	}
	return nil
}

// Of returns the room the entity en belongs to: the current one for a
// traveler and what is attached to it, the room en was placed in for an
// object of a loaded room, and for anything else, such as a shot spawned by
// code, the loaded room at its position. It returns nil for a dead entity
// and one outside every loaded room. It allocates nothing.
func (r *Rooms) Of(en ecs.Entity) *game.Room {
	if !r.w.IsAlive(en) {
		return nil
	}
	if r.Travels(en) {
		return r.current
	}
	if l := r.scroll.roomOf[en]; l != nil {
		return l
	}
	if t := ecs.GetCompOrNil[gfx.Transform](r.w, en); t != nil {
		return r.At(t.Pos)
	}
	return nil
}

// Owns reports whether the director loaded the room l and has not unloaded
// it: only the director may unload it.
func (r *Rooms) Owns(l *game.Room) bool {
	return l != nil && (l == r.current || slices.ContainsFunc(r.scroll.loaded, func(o loadedRoom) bool { return o.room == l }))
}

// neighbor returns the loaded or loading room id of world that is not the
// current one, or nil.
func (r *Rooms) neighbor(world, id string) *game.Room {
	if world != r.world {
		return nil
	}
	for _, l := range r.scroll.loaded {
		if l.id == id && l.room != r.current && !l.room.Unloaded() {
			return l.room
		}
	}
	return nil
}

// adopt makes the spawned room l one of the director's and calls OnLoad,
// unless it is live already.
func (r *Rooms) adopt(l *game.Room) {
	s := &r.scroll
	i := slices.IndexFunc(s.loaded, func(o loadedRoom) bool { return o.room == l })
	if i < 0 {
		i = len(s.loaded)
		s.loaded = append(s.loaded, loadedRoom{room: l, id: l.ID()})
	}
	if s.loaded[i].live {
		return
	}
	s.loaded[i].live, s.loaded[i].watched = true, r.watch(l)
	if s.roomOf == nil {
		s.roomOf = map[ecs.Entity]*game.Room{}
	}
	for _, o := range l.Objects() {
		s.roomOf[o.Entity] = l
		if r.Travels(o.Entity) {
			// It goes on into other rooms, so its own does not crop it.
			worldmap.CropToRoom(r.w, o.Entity, gfx.Rect{})
		}
	}
	r.syncBackdrops()
	if r.cfg.OnLoad != nil {
		r.cfg.OnLoad(l)
	}
}

// discard unloads l and forgets it, without OnUnload: for a room that never
// was live.
func (r *Rooms) discard(l *game.Room) {
	r.e.UnloadRoom(l)
	r.scroll.loaded = slices.DeleteFunc(r.scroll.loaded, func(o loadedRoom) bool { return o.room == l })
}

// unload unloads the live room l. The travelers and what hangs on them stay
// alive, with their assets.
func (r *Rooms) unload(l *game.Room) {
	r.holdTravelerAssets(r.travelingEntities())
	r.takeTravelers(l)
	if r.cfg.OnUnload != nil {
		r.cfg.OnUnload(l)
	}
	r.save(l)
	for _, o := range l.Objects() {
		delete(r.scroll.roomOf, o.Entity)
	}
	r.discard(l)
}

// unloadApartFrom unloads every room that does not connect to the room next,
// which is about to be the current one.
func (r *Rooms) unloadApartFrom(next *game.Room) {
	lay := r.layoutOf(next)
	to := lay.index(next.ID())
	for _, l := range slices.Clone(r.scroll.loaded) {
		switch {
		case l.room == next, l.room.Unloaded():
		case !r.cfg.NoExits && l.room.World() == next.World() && l.id != next.ID() && lay.connected(to, lay.index(l.id)):
		case l.live:
			r.unload(l.room)
		default:
			r.discard(l.room)
		}
	}
	r.forgetUnloaded()
}

// forgetUnloaded drops the rooms something else unloaded (the pop of
// Config.Scene).
func (r *Rooms) forgetUnloaded() {
	s := &r.scroll
	if !slices.ContainsFunc(s.loaded, func(l loadedRoom) bool { return l.room.Unloaded() }) {
		return
	}
	s.loaded = slices.DeleteFunc(s.loaded, func(l loadedRoom) bool { return l.room.Unloaded() })
	for en, l := range s.roomOf {
		if l.Unloaded() {
			delete(s.roomOf, en)
		}
	}
}

// layoutOf returns the layout of the world of the spawned room l. It is made
// again only when the world changed.
func (r *Rooms) layoutOf(l *game.Room) *layout {
	s := &r.scroll
	f := l.WorldFile()
	if s.layout == nil || s.layout.file != f {
		s.layout = newLayout(f)
		for _, o := range s.layout.overlaps {
			key := l.World() + ": rooms " + o[0] + " and " + o[1]
			r.reportOnce(key, fmt.Errorf("room: %q: rooms %q and %q have open borders and overlap", l.World(), o[0], o[1]))
		}
	}
	return s.layout
}

// pollLoads makes the neighbors live that have spawned and drops those that
// failed.
func (r *Rooms) pollLoads() {
	r.forgetUnloaded()
	for i := 0; i < len(r.scroll.loaded); i++ {
		l := r.scroll.loaded[i]
		switch {
		case l.live:
		case l.room.Spawned():
			r.adopt(l.room)
			if err := l.room.Err(); err != nil {
				r.report(fmt.Errorf("room: %q: %w", l.room.Path(), err))
			}
		case l.room.Done() && l.room.Err() != nil:
			r.failNeighbor(l.id, l.room.Err())
			r.discard(l.room)
			i--
		}
	}
}

// failNeighbor reports a room that did not load and keeps it from being
// tried again.
func (r *Rooms) failNeighbor(id string, err error) {
	if r.scroll.failed == nil {
		r.scroll.failed = map[string]bool{}
	}
	r.scroll.failed[id] = true
	r.report(fmt.Errorf("room: loading %q beside %q: %w", id, r.room, errors.Join(err, errors.New("the room did not spawn"))))
}

// loadNear starts loading the nearest missing room that connects to here and
// is within loadGap of the view, and first of all the room at wanted (-1 for
// none), which a traveler has reached. One room loads at a time, so
// that the ticks share the cost of several.
func (r *Rooms) loadNear(lay *layout, here, wanted int, view gfx.Rect) {
	best, bestGap := -1, float32(loadGap)
	for _, l := range r.scroll.loaded {
		if !l.live {
			return
		}
	}
	for i := range lay.places {
		p := &lay.places[i]
		if i == here || !lay.connected(here, i) || r.scroll.failed[p.id] || r.neighbor(r.world, p.id) != nil {
			continue
		}
		if i == wanted {
			best = i
			break
		}
		if g := gap(view, p.rect); g < bestGap || g == bestGap && best < 0 {
			best, bestGap = i, g
		}
	}
	if best < 0 {
		return
	}
	id := lay.places[best].id
	l, err := r.loadRoom(r.world, id, asNeighbor)
	if err != nil {
		r.failNeighbor(id, err)
		return
	}
	if best == wanted {
		l.Hurry()
	}
	r.scroll.loaded = append(r.scroll.loaded, loadedRoom{room: l, id: id})
}

// unloadFar unloads the rooms further than unloadGap from the view, unless
// one of their objects is near the view, and forgets the failures there.
func (r *Rooms) unloadFar(lay *layout, here int, view gfx.Rect) {
	far := func(id string) bool {
		i := lay.index(id)
		return i != here && (!lay.connected(here, i) || gap(view, lay.places[i].rect) > unloadGap)
	}
	for id := range r.scroll.failed {
		if far(id) {
			delete(r.scroll.failed, id)
		}
	}
	for i := 0; i < len(r.scroll.loaded); i++ {
		l := r.scroll.loaded[i]
		if l.live && l.room != r.current && far(l.id) && !r.objectNear(l.room, view) {
			r.unload(l.room)
			i--
		}
	}
}

// objectNear reports whether an object of l is within loadGap of the view:
// an enemy that follows the hero into the next room keeps its own room
// loaded. Travelers do not count, since they leave the room anyway, nor do
// objects fixed to the screen, whose position says nothing about the world.
func (r *Rooms) objectNear(l *game.Room, view gfx.Rect) bool {
	near := view.GrowV(view.Size().Mul(loadGap))
	for _, o := range l.Objects() {
		if !r.w.IsAlive(o.Entity) || ecs.HasComp[gfx.ScreenSpace](r.w, o.Entity) {
			continue
		}
		if t := ecs.GetCompOrNil[gfx.Transform](r.w, o.Entity); t != nil && near.Contains(t.Pos) && !r.Travels(o.Entity) {
			return true
		}
	}
	return false
}

// syncBackdrops shows only the current room's backdrops while several rooms
// are loaded, since each covers the whole screen, and lines them up with the
// world, so that the same sky goes on in the next room.
func (r *Rooms) syncBackdrops() {
	if !r.scrolls() {
		return
	}
	for _, l := range r.scroll.loaded {
		for _, en := range l.room.Map().Layers {
			if tl := ecs.GetCompOrNil[tilemap.TileLayer](r.w, en); tl != nil {
				tl.NoBackdrop, tl.WorldAnchor = l.room != r.current, true
			}
		}
	}
}

// view is what the camera shows, in world units.
func (r *Rooms) view() gfx.Rect {
	return r.e.Camera().WorldBounds(ecs.GetResource[extract.Screen](r.w).Size)
}
