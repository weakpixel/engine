package room

import (
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

const (
	// edgeTolerance is how far apart, in world units, two edges may be and
	// still count as shared, and how much of an overlap does not count: the
	// editor places rooms with the same tolerance.
	edgeTolerance = 0.01
	// crossDepth is how far, in world units, a traveler has to be out of the
	// current room before the room it is in takes over, so one that stands
	// on the border does not flip between the two.
	crossDepth = 4
)

// layout is where the rooms of a world are and which of them connect: a pure
// function of the world document, made once per version of it.
type layout struct {
	file   *worldfile.File
	places []place
	// overlaps are pairs of open rooms that share an area, which is a
	// mistake in the world.
	overlaps [][2]string
}

// place is one room of a layout.
type place struct {
	id   string
	rect gfx.Rect
	// open is whether the borders are not closed, and slide whether crossing
	// them slides the view.
	open, slide bool
	// links are the places that connect to this one: both are open and
	// share an edge of some length.
	links []int
	// group numbers the places that reach each other through links.
	group int
}

func newLayout(f *worldfile.File) *layout {
	l := &layout{file: f, places: make([]place, len(f.Rooms))}
	for i := range f.Rooms {
		r := &f.Rooms[i]
		pos := gfx.Vec2{X: float32(r.Position.X), Y: float32(r.Position.Y)}
		size := gfx.Vec2{X: float32(r.Size.X), Y: float32(r.Size.Y)}
		borders := f.BordersOf(r)
		l.places[i] = place{
			id: r.ID, rect: gfx.Rect{Min: pos, Max: pos.Add(size)}, group: -1,
			open: borders != worldfile.BordersClosed, slide: borders == worldfile.BordersSlide,
		}
	}
	for i := range l.places {
		for j := range i {
			l.connect(i, j)
		}
	}
	groups := 0
	for i := range l.places {
		if l.places[i].group < 0 {
			l.fill(i, groups)
			groups++
		}
	}
	return l
}

// connect links the places i and j if they are open and share an edge.
func (l *layout) connect(i, j int) {
	a, b := &l.places[i], &l.places[j]
	if !a.open || !b.open {
		return
	}
	// The overlap of the two rectangles, negative for a gap: two rooms
	// side by side have none on one axis and some on the other.
	x := min(a.rect.Max.X, b.rect.Max.X) - max(a.rect.Min.X, b.rect.Min.X)
	y := min(a.rect.Max.Y, b.rect.Max.Y) - max(a.rect.Min.Y, b.rect.Min.Y)
	switch {
	case x > edgeTolerance && y > edgeTolerance:
		l.overlaps = append(l.overlaps, [2]string{b.id, a.id})
	case x >= -edgeTolerance && y > edgeTolerance, y >= -edgeTolerance && x > edgeTolerance:
	default:
		return
	}
	a.links = append(a.links, j)
	b.links = append(b.links, i)
}

// fill gives i and every place it reaches the group n.
func (l *layout) fill(i, n int) {
	l.places[i].group = n
	for _, j := range l.places[i].links {
		if l.places[j].group < 0 {
			l.fill(j, n)
		}
	}
}

// index returns the place of the room id, -1 for an unknown one.
func (l *layout) index(id string) int {
	for i := range l.places {
		if l.places[i].id == id {
			return i
		}
	}
	return -1
}

// connected reports whether the rooms at i and j reach each other through
// open borders.
func (l *layout) connected(i, j int) bool {
	return i >= 0 && j >= 0 && l.places[i].group == l.places[j].group
}

// slides reports whether the view slides between the rooms at i and j,
// instead of running across their border.
func (l *layout) slides(i, j int) bool { return l.places[i].slide || l.places[j].slide }

// crossed returns the place a traveler at p has moved to from here: a
// connected one that contains p, once p is crossDepth out of here. It
// returns here while that is not so, also when p is in no room.
func (l *layout) crossed(here int, p gfx.Vec2) int {
	if l.places[here].rect.Grow(crossDepth).Contains(p) {
		return here
	}
	for i := range l.places {
		if i != here && l.connected(here, i) && l.places[i].rect.Contains(p) {
			return i
		}
	}
	return here
}

// side is a direction in which reach looks for the next room.
type side struct{ x, y float32 }

var sides = [...]side{{x: 1}, {x: -1}, {y: 1}, {y: -1}}

// reach is the rectangle the view may show while a traveler is at p in the
// room here: the room, extended on each side through the connected rooms
// beside it at the traveler's height or column, up to a border that slides. It goes on until an edge is
// at least far away from p, so that no edge near the view moves when the
// traveler comes into the next room.
func (l *layout) reach(here int, p, far gfx.Vec2) gfx.Rect {
	out := l.places[here].rect
	p = out.Grow(-2 * edgeTolerance).ClampPoint(p)
	for _, s := range sides {
		at := here
		for !beyond(out, p, far, s) {
			next, ok := l.beside(at, p, s)
			if !ok {
				break
			}
			at = next
			r := l.places[at].rect
			switch {
			case s.x > 0:
				out.Max.X = r.Max.X
			case s.x < 0:
				out.Min.X = r.Min.X
			case s.y > 0:
				out.Max.Y = r.Max.Y
			default:
				out.Min.Y = r.Min.Y
			}
		}
	}
	return out
}

// beyond reports whether the edge s of r is at least far away from p.
func beyond(r gfx.Rect, p, far gfx.Vec2, s side) bool {
	switch {
	case s.x > 0:
		return r.Max.X >= p.X+far.X
	case s.x < 0:
		return r.Min.X <= p.X-far.X
	case s.y > 0:
		return r.Max.Y >= p.Y+far.Y
	}
	return r.Min.Y <= p.Y-far.Y
}

// beside returns the place linked to at whose rectangle begins on its side s
// and spans p on the other axis, if the view runs across that border.
func (l *layout) beside(at int, p gfx.Vec2, s side) (int, bool) {
	a := l.places[at].rect
	for _, j := range l.places[at].links {
		if l.slides(at, j) {
			continue
		}
		b := l.places[j].rect
		spansX := b.Min.X <= p.X && p.X < b.Max.X
		spansY := b.Min.Y <= p.Y && p.Y < b.Max.Y
		// The far edge has to be further out, so overlapping rooms cannot
		// send the walk back and forth.
		switch {
		case s.x > 0 && spansY && near(b.Min.X, a.Max.X) && b.Max.X > a.Max.X,
			s.x < 0 && spansY && near(b.Max.X, a.Min.X) && b.Min.X < a.Min.X,
			s.y > 0 && spansX && near(b.Min.Y, a.Max.Y) && b.Max.Y > a.Max.Y,
			s.y < 0 && spansX && near(b.Max.Y, a.Min.Y) && b.Min.Y < a.Min.Y:
			return j, true
		}
	}
	return 0, false
}

func near(a, b float32) bool { return a-b <= edgeTolerance && b-a <= edgeTolerance }

// gap is the distance between the view and the rectangle r on the axis
// where it is larger, in views: 0 when they touch.
func gap(view, r gfx.Rect) float32 {
	x := max(r.Min.X-view.Max.X, view.Min.X-r.Max.X, 0)
	y := max(r.Min.Y-view.Max.Y, view.Min.Y-r.Max.Y, 0)
	return max(x/max(view.W(), 1), y/max(view.H(), 1))
}
