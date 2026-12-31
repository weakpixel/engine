package editor

import (
	"slices"

	"github.com/weakpixel/engine/gfx"
)

// ContextMenu reports a right click in edit mode: a shell may open a menu
// there. X and Y are in window pixels, as [Session.WindowToWorld] takes them.
//
// The click selected what is under it before: an object, or in a world's
// overview a room, unless it was selected already, and on empty space it
// cleared the selection. So the commands of the menu are about the selection.
// While a tile tool is on, the right button takes tiles and reports nothing.
type ContextMenu struct {
	X, Y float32
}

func (ContextMenu) event() {}

// rightClick selects what is at the logical position cur (world position
// world) and reports the [ContextMenu].
func (s *Session) rightClick(cur, world gfx.Vec2) {
	s.mouse.lastClick = clickSpot{} // the next click there is a first one
	s.lastRoomClick = roomClick{}
	if s.world != nil && s.world.room == "" {
		s.selectRoomAt(world)
	} else {
		s.selectObjectAt(world)
	}
	at := s.e.LogicalToWindow(cur)
	s.emit(ContextMenu{X: at.X, Y: at.Y})
}

// selectObjectAt selects the first object at the world position p, unless a
// selected one is there, and nothing on empty space.
func (s *Session) selectObjectAt(p gfx.Vec2) {
	ids := s.pickAll(p)
	switch {
	case len(ids) == 0:
		s.setSelection()
	case !slices.ContainsFunc(ids, func(id string) bool { return slices.Contains(s.selection, id) }):
		s.setSelection(ids[0])
	}
}

// selectRoomAt selects the room at the world position p of the overview,
// unless it is selected, and none on empty space.
func (s *Session) selectRoomAt(p gfx.Vec2) {
	v := s.world
	if v.roomTool != RoomToolSelect {
		return
	}
	i, ok := v.roomAt(p)
	switch {
	case !ok:
		s.selectRooms()
	case !v.roomSelected(v.rooms[i].ID):
		s.selectRooms(v.rooms[i].ID)
	}
}
