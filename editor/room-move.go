package editor

import (
	"cmp"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/gfx"
)

// roomHoldReach is how far, in gizmo pixels, a room drag has to go past the
// border of another room before the dragged room breaks free of it and
// follows the cursor over that room.
const roomHoldReach = 24

// dragRoomTo puts the dragged rooms where the cursor at world position p
// takes them: the grabbed room rounded by [Session.roomSnap], and the others at
// the distance to it that they had when the drag began. In a world with a tile
// layer an axis the cursor did not move on goes to the tile grid too, so a move
// takes a grabbed room that is off it in the file onto it. Other rooms are in
// the way: the dragged rooms hold at their borders ([Session.holdRooms]) until
// the drag goes [roomHoldReach] past them.
func (s *Session) dragRoomTo(p gfx.Vec2) {
	ms := &s.mouse
	if s.world.roomIndex(ms.room) < 0 || s.world.maps[ms.room] == nil {
		return
	}
	d := p.Sub(ms.grab)
	pos := s.roomSnap(ms.roomStart.Add(d), gfx.Vec2{X: axisMoved(1, d.X), Y: axisMoved(1, d.Y)})
	if tile, ok := s.world.tileGrid(); ok && d != (gfx.Vec2{}) {
		pos = tile.Snap(pos, bothAxes)
	}
	if pos != ms.roomStart {
		pos = s.holdRooms(pos)
	}
	s.placeDragged(pos)
	ms.moved = ms.moved || pos != ms.roomStart
}

// draggedRooms are the dragged rooms with the positions they had when the
// drag began, the grabbed one first. A room that a new text took away is left
// out.
func (s *Session) draggedRooms() []Room {
	rooms := make([]Room, 0, len(s.mouse.roomItems))
	for _, it := range s.mouse.roomItems {
		if i := s.world.roomIndex(it.id); i >= 0 {
			r := s.world.rooms[i]
			r.Position = it.start
			rooms = append(rooms, r)
		}
	}
	return rooms
}

// placeDragged moves the dragged rooms so that the grabbed one is at pos.
func (s *Session) placeDragged(pos gfx.Vec2) {
	d := pos.Sub(s.mouse.roomStart)
	for _, it := range s.mouse.roomItems {
		if i := s.world.roomIndex(it.id); i >= 0 {
			s.placeRoom(i, it.start.Add(d))
		}
	}
}

// holdRooms returns where the grabbed room goes when the cursor wants it at
// want: the closest place where every dragged room is free while that is
// within [roomHoldReach], else want itself, over another room. It depends on
// want alone and not on the way there, so a room lets go of a border and takes
// hold of the opposite one at the same distance, and dragging back undoes a
// drag.
func (s *Session) holdRooms(want gfx.Vec2) gfx.Vec2 {
	free := s.world.freePlace(s.draggedRooms(), want)
	if s.windowDist(want, free) <= roomHoldReach*s.gizmoPx() {
		return free
	}
	return want
}

// landRooms ends a move: rooms released over other ones go to the closest
// free place together, so a moved room never rests on one that stayed. Rooms
// dragged back to where they began stay there, overlapping or not.
func (s *Session) landRooms() {
	i := s.world.roomIndex(s.mouse.roomItems[0].id)
	if i < 0 || s.world.rooms[i].Position == s.mouse.roomStart {
		return
	}
	s.placeDragged(s.world.freePlace(s.draggedRooms(), s.world.rooms[i].Position))
}

// emitRoomMove reports the positions of the dragged rooms, as a [RoomMove]
// for one room and as a [RoomsMove] for several, unless the drag ended where
// it began.
func (s *Session) emitRoomMove() {
	var moves []RoomMove
	for _, it := range s.mouse.roomItems {
		if i := s.world.roomIndex(it.id); i >= 0 && s.world.rooms[i].Position != it.start {
			p := s.world.rooms[i].Position
			moves = append(moves, RoomMove{Room: it.id, X: p.X, Y: p.Y})
		}
	}
	switch len(moves) {
	case 0:
	case 1:
		s.emit(moves[0])
	default:
		s.emit(RoomsMove{Moves: moves})
	}
}

// placeRoom moves the i-th room of the overview and its map to pos.
func (s *Session) placeRoom(i int, pos gfx.Vec2) {
	r := &s.world.rooms[i]
	r.Position = pos
	if m := s.world.maps[r.ID]; m != nil {
		s.moveMap(m, pos)
	}
}

// roomIndex returns the index of the room id in the world's rooms, -1 when
// there is none.
func (w *worldView) roomIndex(id string) int {
	return slices.IndexFunc(w.rooms, func(r Room) bool { return r.ID == id })
}

// freePlace returns the position closest to want where group[0] can be so
// that no room of group overlaps a room outside of it, while the others keep
// their distance to group[0]: want itself when it is free. Otherwise a room of
// the group touches a border of another room on at least one axis, and on the
// other axis one touches a border too or keeps want's value, so those are all
// the places tried. In a world with a tile layer every place is on the tile
// grid: beside a border that is off it, the group stops at the next whole tile.
func (w *worldView) freePlace(group []Room, want gfx.Vec2) gfx.Vec2 {
	if len(group) == 0 {
		return want
	}
	blocks := w.blockedPlaces(group)
	if !slices.ContainsFunc(blocks, func(b gfx.Rect) bool { return inside(want, b) }) {
		return want
	}
	xs := make([]float32, 1, 1+2*len(blocks))
	xs[0] = want.X
	for _, b := range blocks {
		xs = append(xs, b.Min.X, b.Max.X)
	}
	slices.Sort(xs)
	xs = slices.Compact(xs) // rooms on a grid share most borders
	sortByDistance(xs, want.X)
	// Closest values first, so the loop stops at the first value that is
	// already farther away than the best place, and what is farther away than
	// it is left out: a world of hundreds of rooms tries few of its places on a
	// tick of a drag.
	best, bestDist := want, float32(math.Inf(1))
	var column []gfx.Rect // reused for every x
	for _, x := range xs {
		if abs32(x-want.X) >= bestDist {
			break
		}
		column = column[:0]
		for _, b := range blocks {
			if x > b.Min.X+overlapTolerance && x < b.Max.X-overlapTolerance {
				column = append(column, b)
			}
		}
		p := gfx.Vec2{X: x, Y: closestGap(column, want.Y)}
		if dist := p.Sub(want).Len(); dist < bestDist {
			best, bestDist = p, dist
			near := gfx.Rect{Min: want, Max: want}.Grow(dist)
			blocks = slices.DeleteFunc(blocks, func(b gfx.Rect) bool { return !overlaps(b, near) })
		}
	}
	return best
}

// blockedPlaces returns, for each room of group and each room outside of it,
// the positions of group[0] that put the first over the second: those strictly
// inside the rectangle. In a world with a tile layer its sides are on whole
// tiles.
func (w *worldView) blockedPlaces(group []Room) []gfx.Rect {
	tile, _ := w.tileGrid()
	others := slices.DeleteFunc(slices.Concat(w.rooms, w.created), func(o Room) bool {
		return slices.ContainsFunc(group, func(r Room) bool { return r.ID == o.ID })
	})
	blocks := make([]gfx.Rect, 0, len(group)*len(others))
	for _, r := range group {
		off := r.Position.Sub(group[0].Position)
		for _, o := range others {
			b := o.Rect()
			blocks = append(blocks, gfx.Rect{
				Min: gfx.Vec2{X: onTiles(b.Min.X-r.Size.X-off.X, tile.CellSize.X, math.Floor), Y: onTiles(b.Min.Y-r.Size.Y-off.Y, tile.CellSize.Y, math.Floor)},
				Max: gfx.Vec2{X: onTiles(b.Max.X-off.X, tile.CellSize.X, math.Ceil), Y: onTiles(b.Max.Y-off.Y, tile.CellSize.Y, math.Ceil)},
			})
		}
	}
	return blocks
}

// inside reports whether p is inside r by more than [overlapTolerance].
func inside(p gfx.Vec2, r gfx.Rect) bool {
	r = r.Grow(-overlapTolerance)
	return p.X > r.Min.X && p.X < r.Max.X && p.Y > r.Min.Y && p.Y < r.Max.Y
}

// closestGap returns the y closest to want that is inside the height of none
// of column by more than [overlapTolerance], the upper one of two as close. It sorts column.
func closestGap(column []gfx.Rect, want float32) float32 {
	slices.SortFunc(column, func(a, b gfx.Rect) int { return cmp.Compare(a.Min.Y, b.Min.Y) })
	for i := 0; i < len(column); {
		// Heights that overlap leave no gap between them.
		top, bottom := column[i].Min.Y, column[i].Max.Y
		for i++; i < len(column) && column[i].Min.Y < bottom-overlapTolerance; i++ {
			bottom = max(bottom, column[i].Max.Y)
		}
		if want > top+overlapTolerance && want < bottom-overlapTolerance {
			if want-top <= bottom-want {
				return top
			}
			return bottom
		}
	}
	return want
}

// onTiles rounds v to whole tiles from the world's origin; without a tile (0)
// it returns v.
func onTiles(v, tile float32, round func(float64) float64) float32 {
	if tile <= 0 {
		return v
	}
	return float32(round(float64(v/tile))) * tile
}

// sortByDistance sorts vs by their distance from v, closest first.
func sortByDistance(vs []float32, v float32) {
	slices.SortFunc(vs, func(a, b float32) int { return cmp.Compare(abs32(a-v), abs32(b-v)) })
}

// windowDist is the distance between the world positions a and b in window
// pixels.
func (s *Session) windowDist(a, b gfx.Vec2) float32 {
	cam, size := s.e.Camera(), s.screenSize()
	window := func(p gfx.Vec2) gfx.Vec2 { return s.e.LogicalToWindow(cam.WorldToScreen(p, size)) }
	return window(a).Sub(window(b)).Len()
}

// drawRoomLanding outlines the places the dragged rooms go to when they are
// released, while one is over another room.
func (s *Session) drawRoomLanding(screen ebiten.FinalScreen) {
	if s.mouse.mode != dragRoom || !s.mouse.moved {
		return
	}
	i := s.world.roomIndex(s.mouse.room)
	if i < 0 {
		return
	}
	group, pos := s.draggedRooms(), s.world.rooms[i].Position
	free := s.world.freePlace(group, pos)
	if free == pos {
		return
	}
	d := free.Sub(s.mouse.roomStart)
	for _, r := range group {
		r.Position = r.Position.Add(d)
		s.strokeRect(screen, s.windowRect(r.Rect()), roomSelectedColor)
	}
}
