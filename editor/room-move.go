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

// dragRoomTo puts the dragged room where the cursor at world position p
// takes it, rounded by [Session.roomSnap]. Other rooms are in the way:
// the room holds at their borders ([Session.holdRoom]) until the drag goes
// [roomHoldReach] past them.
func (s *Session) dragRoomTo(p gfx.Vec2) {
	ms := &s.mouse
	i := s.world.roomIndex(ms.room)
	if i < 0 || s.world.maps[ms.room] == nil {
		return
	}
	d := p.Sub(ms.grab)
	pos := s.roomSnap(ms.roomStart.Add(d), gfx.Vec2{X: axisMoved(1, d.X), Y: axisMoved(1, d.Y)})
	if pos != ms.roomStart {
		pos = s.holdRoom(s.world.rooms[i], pos)
	}
	s.placeRoom(i, pos)
	ms.moved = ms.moved || pos != ms.roomStart
}

// holdRoom returns where the room r goes when the cursor wants it at want:
// the closest free place while that is within [roomHoldReach], else want
// itself, over another room. It depends on want alone and not on the way
// there, so a room lets go of a border and takes hold of the opposite one
// at the same distance, and dragging back undoes a drag.
func (s *Session) holdRoom(r Room, want gfx.Vec2) gfx.Vec2 {
	free := s.world.freePlace(r, want)
	if s.windowDist(want, free) <= roomHoldReach*s.gizmoPx() {
		return free
	}
	return want
}

// landRoom ends a move of the room id: released over another room, it goes
// to the closest free place, so a moved room never rests on another one. A
// room dragged back to where it began stays there, overlapping or not.
func (s *Session) landRoom(id string) {
	i := s.world.roomIndex(id)
	if i < 0 || s.world.rooms[i].Position == s.mouse.roomStart {
		return
	}
	r := s.world.rooms[i]
	s.placeRoom(i, s.world.freePlace(r, r.Position))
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

// freePlace returns the position closest to want where the room r overlaps
// no other room: want itself when it is free. Otherwise the room touches a
// border of another room on at least one axis, and on the other axis it
// touches one too or keeps want's value, so those are all the places tried.
func (w *worldView) freePlace(r Room, want gfx.Vec2) gfx.Vec2 {
	free := func(p gfx.Vec2) bool {
		return !w.overlapsRoom(gfx.Rect{Min: p, Max: p.Add(r.Size)}, r.ID)
	}
	if free(want) {
		return want
	}
	xs, ys := []float32{want.X}, []float32{want.Y}
	for _, rooms := range [][]Room{w.rooms, w.created} {
		for _, o := range rooms {
			if o.ID != r.ID {
				b := o.Rect()
				xs = append(xs, b.Min.X-r.Size.X, b.Max.X)
				ys = append(ys, b.Min.Y-r.Size.Y, b.Max.Y)
			}
		}
	}
	sortByDistance(xs, want.X)
	sortByDistance(ys, want.Y)
	// Closest values first, so both loops stop at the first value that is
	// already farther away than the best place: a world of hundreds of rooms
	// tries few of its places on a tick of a drag.
	best, bestDist := want, float32(math.Inf(1))
	for _, x := range xs {
		if abs32(x-want.X) >= bestDist {
			break
		}
		for _, y := range ys {
			p := gfx.Vec2{X: x, Y: y}
			dist := p.Sub(want).Len()
			if dist >= bestDist {
				break
			}
			if free(p) {
				best, bestDist = p, dist
			}
		}
	}
	return best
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

// drawRoomLanding outlines the place the dragged room goes to when it is
// released, while it is over another room.
func (s *Session) drawRoomLanding(screen ebiten.FinalScreen) {
	if s.mouse.mode != dragRoom || !s.mouse.moved {
		return
	}
	i := s.world.roomIndex(s.mouse.room)
	if i < 0 {
		return
	}
	r := s.world.rooms[i]
	if free := s.world.freePlace(r, r.Position); free != r.Position {
		s.strokeRect(screen, s.windowRect(gfx.Rect{Min: free, Max: free.Add(r.Size)}), roomSelectedColor)
	}
}
