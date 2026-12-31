package editor

import (
	"slices"

	"github.com/weakpixel/engine/gfx"
)

// Rooms of a world do not overlap: a moved room goes to a free place
// (room-move.go), and a created or resized one ends at the borders of the
// others ([worldView.clipRoom]).

// overlapTolerance is the overlap, in world units, that does not count: a
// room placed against a border at a fractional position can cross it by a
// rounding error.
const overlapTolerance = 0.01

// overlaps reports whether a and b share an area. Rectangles that touch do
// not, nor do ones whose borders cross by less than [overlapTolerance].
func overlaps(a, b gfx.Rect) bool {
	a = a.Grow(-overlapTolerance)
	return a.Min.X < b.Max.X && b.Min.X < a.Max.X && a.Min.Y < b.Max.Y && b.Min.Y < a.Max.Y
}

// overlapsRoom reports whether r overlaps the area of a room of the
// overview other than those named skip, or of a room waiting for the text.
func (w *worldView) overlapsRoom(r gfx.Rect, skip ...string) bool {
	hit := func(o Room) bool { return overlaps(r, o.Rect()) && !slices.Contains(skip, o.ID) }
	return slices.ContainsFunc(w.rooms, hit) || slices.ContainsFunc(w.created, hit)
}

// clipRoom shrinks r, the rectangle a drag gives the room named id, to end
// at the borders of the rooms it overlaps. The part keep of r always stays,
// so a room that overlaps keep itself is not cut away: the result still
// overlaps it.
func (w *worldView) clipRoom(r, keep gfx.Rect, id string) gfx.Rect {
	for _, rooms := range [][]Room{w.rooms, w.created} {
		for _, o := range rooms {
			if o.ID != id && overlaps(r, o.Rect()) {
				r = cutRect(r, keep, o.Rect())
			}
		}
	}
	return r
}

// cutRect moves the one edge of r that takes b out of it, keeps keep inside
// and leaves the largest area. It returns r when no edge does.
func cutRect(r, keep, b gfx.Rect) gfx.Rect {
	best, bestArea := r, float32(-1)
	try := func(beside bool, cut gfx.Rect) {
		size := cut.Max.Sub(cut.Min)
		if area := size.X * size.Y; beside && area > bestArea {
			best, bestArea = cut, area
		}
	}
	const tol = overlapTolerance
	try(b.Min.X >= keep.Max.X-tol, gfx.Rect{Min: r.Min, Max: gfx.Vec2{X: b.Min.X, Y: r.Max.Y}})
	try(b.Max.X <= keep.Min.X+tol, gfx.Rect{Min: gfx.Vec2{X: b.Max.X, Y: r.Min.Y}, Max: r.Max})
	try(b.Min.Y >= keep.Max.Y-tol, gfx.Rect{Min: r.Min, Max: gfx.Vec2{X: r.Max.X, Y: b.Min.Y}})
	try(b.Max.Y <= keep.Min.Y+tol, gfx.Rect{Min: gfx.Vec2{X: r.Min.X, Y: b.Max.Y}, Max: r.Max})
	return best
}
