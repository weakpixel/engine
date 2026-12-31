package editor

import (
	"errors"
	"fmt"
	"slices"

	"github.com/weakpixel/engine/gfx"
)

// RoomCopy asks for a copy of the room Room of the open world, with the id ID
// and its top-left corner at Position ([worldedit.DuplicateRooms]).
//
// [worldedit.DuplicateRooms]: https://pkg.go.dev/github.com/weakpixel/engine/support/worldedit#DuplicateRooms
type RoomCopy struct {
	Room, ID string
	Position gfx.Vec2
}

// PasteRooms returns copies of the rooms ids of the open world for a shell to
// add to its text as one change. The middle of the group goes to the mouse, or
// to the middle of the view while the mouse is outside, on the grid of the
// overview, and to the closest place where no copy is over another room. The
// rooms keep their distance to each other, and each gets the next free id:
// "cave" and "cave-2" become "cave-<n>".
//
// The session draws the copies' outlines until the next text is applied, and
// selects the copies when that text has them (several only after
// [Session.SetRoomMultiSelect]). Without ids it returns nil. It is an error
// during Play, outside a world's overview, and for a room the world does not
// have.
func (s *Session) PasteRooms(ids ...string) ([]RoomCopy, error) {
	return s.PasteRoomsAt(s.pointerWorld(), ids...)
}

// PasteRoomsAt is [Session.PasteRooms] at the world position p instead of the
// mouse, for a menu that was opened there.
func (s *Session) PasteRoomsAt(p gfx.Vec2, ids ...string) ([]RoomCopy, error) {
	return s.copyRooms(ids, func(bounds gfx.Rect) gfx.Vec2 {
		return p.Sub(bounds.Min.Add(bounds.Max).Mul(0.5))
	})
}

// DuplicateRooms is [Session.PasteRooms] with the copies right of the
// originals, or at the free place closest to that.
func (s *Session) DuplicateRooms(ids ...string) ([]RoomCopy, error) {
	return s.copyRooms(ids, func(bounds gfx.Rect) gfx.Vec2 {
		return gfx.Vec2{X: bounds.Max.X - bounds.Min.X}
	})
}

// copyRooms makes the copies of the rooms ids. offset returns how far they
// should be from the originals, which fill bounds.
func (s *Session) copyRooms(ids []string, offset func(bounds gfx.Rect) gfx.Vec2) ([]RoomCopy, error) {
	if err := s.clipboardReady(); err != nil {
		return nil, err
	}
	if s.world == nil || s.world.room != "" {
		return nil, errors.New("rooms are copied in the world overview")
	}
	group, err := s.world.roomCopies(ids)
	if err != nil || len(group) == 0 {
		return nil, err
	}
	bounds := group[0].Rect()
	for _, r := range group {
		bounds = bounds.Union(r.Rect())
	}
	start := group[0].Position
	want := s.roomSnap(start.Add(offset(bounds)), bothAxes)
	if tile, ok := s.world.tileGrid(); ok {
		want = tile.Snap(want, bothAxes)
	}
	d := s.world.freePlace(group, want).Sub(start)

	copies := make([]RoomCopy, len(group))
	s.world.copied = s.world.copied[:0]
	for i, r := range group {
		r.Position = r.Position.Add(d)
		copies[i] = RoomCopy{Room: ids[i], ID: r.ID, Position: r.Position}
		s.world.created = append(s.world.created, r)
		s.world.copied = append(s.world.copied, r.ID)
	}
	return copies, nil
}

// roomCopies returns the rooms ids with new ids, where the originals are. In a
// world with a tile layer a room off the tile grid is moved onto it, because
// the text takes no new room elsewhere.
func (w *worldView) roomCopies(ids []string) ([]Room, error) {
	tile, onTiles := w.tileGrid()
	group := make([]Room, 0, len(ids))
	for i, id := range ids {
		at := w.roomIndex(id)
		if at < 0 {
			return nil, fmt.Errorf("the world has no room %q", id)
		}
		if slices.Contains(ids[:i], id) {
			return nil, fmt.Errorf("room %q is copied twice", id)
		}
		r := w.rooms[at]
		r.ID = nextID(id, func(id string) bool {
			has := func(r Room) bool { return r.ID == id }
			return slices.ContainsFunc(w.rooms, has) || slices.ContainsFunc(w.created, has) || slices.ContainsFunc(group, has)
		})
		if onTiles {
			r.Position = tile.Snap(r.Position, bothAxes)
		}
		group = append(group, r)
	}
	return group, nil
}

// selectCopies selects the copies that the text just applied has, all or none.
func (s *Session) selectCopies() {
	w := s.world
	copied := w.copied
	w.copied = nil
	missing := func(id string) bool { return w.roomIndex(id) < 0 }
	if len(copied) == 0 || len(copied) > 1 && !s.roomMulti || slices.ContainsFunc(copied, missing) {
		return
	}
	w.selectedRooms = copied
}
