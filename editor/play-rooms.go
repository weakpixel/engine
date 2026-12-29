package editor

import (
	"slices"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/runtime/room"
)

// This file lets Play in a room view leave the room. A game with a room
// director (package room) plays as it does outside the editor: Play starts
// the director in the open room, from the session's text, so open borders
// scroll into the next room, exits fire and the hooks of rooms run. A room
// that does not place the hero gets it from the room that does. The
// session's own maps and objects show until the director's room has
// spawned, which takes a tick or two, and Stop puts them back.
//
// A game without a director, or with one that must not follow the hero
// (room.Config.NoExits), plays the session's own objects in the open room.

// playRooms is the part of Play the game's room director runs. The zero
// value is a Play without one.
type playRooms struct {
	director *room.Rooms
	// entered is set once the director's room replaced the session's.
	entered bool
	// lost are the ids of the open room's objects that are gone (the hero
	// picked them up, or their room unloaded): a new text leaves them alone
	// until Stop.
	lost map[string]bool
}

// startRooms makes the director enter the open room, if the game has one
// that can.
func (s *Session) startRooms() {
	s.rooms = playRooms{}
	if s.world == nil || s.world.room == "" || s.pending != nil {
		return
	}
	if len(s.world.placed) > 0 {
		// The game refuses to load this room. The session has already
		// warned about it, and can still play its own objects.
		return
	}
	d := s.director()
	if d != nil && d.PlayFrom(room.Place{World: s.world.key, Room: s.world.room}, s.home()) {
		s.rooms.director = d
	}
}

// home is Config.Home as a room for the director, the zero Place without one.
func (s *Session) home() room.Place {
	world, id, ok := WorldPath(s.cfg.Home)
	if !ok {
		return room.Place{}
	}
	return room.Place{World: world, Room: id}
}

// enterRooms runs at the start of a tick of Play: once the director's room
// is there, the session's own maps and objects make room for it. If it did
// not load, the director has reported why and Play goes on with them.
func (s *Session) enterRooms() {
	p := &s.rooms
	if p.director == nil || p.entered {
		return
	}
	current := p.director.Current()
	if current == nil {
		if !p.director.Busy() {
			s.rooms = playRooms{}
		}
		return
	}
	p.entered = true
	s.deleteObjects()
	for id, m := range s.world.maps {
		s.e.UnloadRoom(m.room)
		delete(s.world.maps, id)
	}
	// The ids of the open room name the director's objects now.
	for _, o := range current.Objects() {
		if so := s.objs[o.ID]; so != nil {
			so.entity = o.Entity
		}
	}
}

// deleteObjects deletes the entities of the document's objects.
func (s *Session) deleteObjects() {
	w := s.e.World()
	for _, o := range s.objs {
		if w.IsAlive(o.entity) {
			w.DeleteEntity(o.entity)
		}
	}
	s.document.SetObjects(nil)
}

// stopRooms ends the director's part of Play. Its rooms of the open world
// lose their objects and stand in for the session's maps, which take their
// place as they spawn (syncMaps), so the view never goes blank. It returns
// the entities of those rooms, which Stop must not delete.
func (s *Session) stopRooms() (keep map[ecs.Entity]bool) {
	p := s.rooms
	s.rooms = playRooms{}
	if p.director == nil {
		return nil
	}
	rooms := p.director.Release()
	if !p.entered {
		for _, r := range rooms {
			s.e.UnloadRoom(r)
		}
		return nil
	}
	keep = map[ecs.Entity]bool{}
	for _, r := range rooms {
		if r.World() != s.world.key {
			s.e.UnloadRoom(r)
			continue
		}
		for _, en := range r.Map().Layers {
			keep[en] = true
		}
		s.world.maps[r.ID()] = &roomMap{room: r, standIn: true, pos: r.Bounds().Min}
	}
	return keep
}

// playedObjects returns the objects of docs that a new text changes during
// Play: all but those that are gone. They come back with Stop.
func (s *Session) playedObjects(docs []docObject) []docObject {
	if !s.play {
		return docs
	}
	w := s.e.World()
	for id, o := range s.objs {
		if !w.IsAlive(o.entity) {
			if s.rooms.lost == nil {
				s.rooms.lost = map[string]bool{}
			}
			s.rooms.lost[id] = true
		}
	}
	return slices.DeleteFunc(docs, func(d docObject) bool { return s.rooms.lost[d.ID] })
}
