package editor

import (
	"slices"

	"github.com/weakpixel/engine/gfx"
)

// RoomSelection reports the rooms selected in the overview after a change:
// a click on a room or on empty space, a selection box, a text without a
// selected room, a room view or another file opened. The host offers commands
// on them, such as deleting them; nothing in the text changes.
type RoomSelection struct {
	// Room is the selected room, "" for none and for several.
	Room string
	// Rooms are all selected rooms in the order they were selected, nil for
	// none. More than one needs [Session.SetRoomMultiSelect].
	Rooms []string
}

func (RoomSelection) event() {}

// SetRoomMultiSelect lets the user select several rooms in the overview (on)
// or only one (the default): with Shift, Ctrl or Meta and a click, or with a
// box dragged from empty space. A host turns it on when it handles
// [RoomsMove] and [RoomSelection.Rooms]. Turned off, the room selected last
// stays selected.
func (s *Session) SetRoomMultiSelect(on bool) {
	s.roomMulti = on
	if v := s.world; !on && v != nil && len(v.selectedRooms) > 1 {
		s.cancelDrag()
		s.selectRooms(v.selectedRooms[len(v.selectedRooms)-1])
	}
}

// selectRooms makes ids the overview's selected rooms and reports a change.
func (s *Session) selectRooms(ids ...string) {
	s.world.selectedRooms = ids
	s.syncRoomSelection()
}

// syncRoomSelection reports the overview's selected rooms when they are not
// those reported last: none outside the overview.
func (s *Session) syncRoomSelection() {
	var rooms []string
	if s.world != nil && s.world.room == "" {
		rooms = s.world.selectedRooms
	}
	if slices.Equal(rooms, s.roomSelection) {
		return
	}
	s.roomSelection = slices.Clone(rooms)
	ev := RoomSelection{Rooms: slices.Clone(rooms)}
	if len(rooms) == 1 {
		ev.Room = rooms[0]
	}
	s.emit(ev)
}

// roomSelected reports whether the room id is selected in the overview.
func (w *worldView) roomSelected(id string) bool { return slices.Contains(w.selectedRooms, id) }

// singleRoom is the selected room while it is the only one, else "": only
// one room at a time is resized and shows its whole label.
func (w *worldView) singleRoom() string {
	if len(w.selectedRooms) != 1 {
		return ""
	}
	return w.selectedRooms[0]
}

// pressRoom handles a press at world position world in the overview, which
// has no objects. On a selected room it starts dragging all selected rooms; on
// another one it selects that room alone. With a modifier it adds the room to
// the selection or takes it out. It returns false for a press on no room,
// which clears the selection unless a modifier is held.
func (s *Session) pressRoom(cur, world gfx.Vec2) bool {
	v := s.world
	if v == nil || v.room != "" || v.roomTool != RoomToolSelect {
		return false
	}
	add := s.roomMulti && s.mod
	i, ok := v.roomAt(world)
	if !ok {
		if !add {
			s.selectRooms()
		}
		return false
	}
	r := v.rooms[i]
	if add {
		s.lastRoomClick = roomClick{} // two of these clicks open no room
		s.toggleRoom(r.ID)
		return true
	}
	ms := &s.mouse
	ms.room = r.ID
	if !v.roomSelected(r.ID) {
		s.selectRooms(r.ID)
		ms.mode, ms.boxFrom, ms.moved = dragRoomSelect, cur, false
		return true
	}
	ms.mode, ms.grab, ms.moved = dragRoom, world, false
	ms.roomStart = r.Position
	ms.roomItems = append(ms.roomItems[:0], roomItem{r.ID, r.Position})
	for _, o := range v.rooms {
		if o.ID != r.ID && v.roomSelected(o.ID) {
			ms.roomItems = append(ms.roomItems, roomItem{o.ID, o.Position})
		}
	}
	return true
}

// toggleRoom adds the room id to the selection, or removes it.
func (s *Session) toggleRoom(id string) {
	rooms := slices.Clone(s.world.selectedRooms)
	if i := slices.Index(rooms, id); i >= 0 {
		s.selectRooms(slices.Delete(rooms, i, i+1)...)
		return
	}
	s.selectRooms(append(rooms, id)...)
}

// boxRooms selects the rooms of the overview that the world rectangle box
// touches, added to the selection with add.
func (s *Session) boxRooms(box gfx.Rect, add bool) {
	v := s.world
	if !s.roomMulti || v == nil || v.room != "" || v.roomTool != RoomToolSelect {
		return
	}
	var rooms []string
	if add {
		rooms = slices.Clone(v.selectedRooms)
	}
	for _, r := range v.rooms {
		if overlaps(r.Rect(), box) && !slices.Contains(rooms, r.ID) {
			rooms = append(rooms, r.ID)
		}
	}
	s.selectRooms(rooms...)
}
