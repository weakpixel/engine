package collision

import (
	"image"
	"math"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/xmath"
)

// seamSlack is how far, in world units, a shape of a partial cell may end
// beside the cell edge and still count as reaching it: tile editors leave
// rounding noise in shapes.
const seamSlack = 1.0 / 64

// raySeams finds what the tests cell by cell miss: a ray that runs exactly
// along the line between two cells only grazes each of them, yet it is inside
// solid ground where both sides of the line are solid. The two sides may be
// cells of different grids, as where two rooms meet or where the tiles of a
// layer have different categories. It keeps the nearest hit in best.
func (s *Space) raySeams(from, d gfx.Vec2, categories Categories, best *RayHit) {
	if (d.X == 0) == (d.Y == 0) {
		return // only a ray parallel to one axis can run along a line of cells
	}
	r := seamRay{from: from, d: d, vertical: d.X == 0}
	for i := range s.tiles {
		low := &s.tiles[i]
		if !low.category.Any(categories) || !r.onSeam(low.grid) {
			continue
		}
		for j := range s.tiles {
			high := &s.tiles[j]
			if !high.category.Any(categories) || !r.onSeam(high.grid) {
				continue
			}
			if h, ok := r.cast(low, high); ok && h.Fraction < best.Fraction {
				*best = h
			}
		}
	}
}

// seamRay is a ray parallel to one axis. Positions on it are the coordinate
// of that axis (along); line is its fixed coordinate on the other one. The
// low side of the line is the one with the smaller coordinates.
type seamRay struct {
	from, d  gfx.Vec2
	vertical bool
}

// split returns the coordinates of p along the ray and across it.
func (r *seamRay) split(p gfx.Vec2) (along, across float32) {
	if r.vertical {
		return p.Y, p.X
	}
	return p.X, p.Y
}

// point is the inverse of split.
func (r *seamRay) point(along, across float32) gfx.Vec2 {
	if r.vertical {
		return gfx.Vec2{X: across, Y: along}
	}
	return gfx.Vec2{X: along, Y: across}
}

func (r *seamRay) line() float32 {
	_, line := r.split(r.from)
	return line
}

// onSeam reports whether the ray runs along a line between cells of grid.
func (r *seamRay) onSeam(grid TileGrid) bool {
	_, edge := r.split(grid.CellRect(grid.CellOf(r.from)).Min)
	return edge == r.line()
}

// cellAt returns the cell of grid on the high or the low side of the line, at
// the position along the ray. CellOf gives the high one, because a cell
// contains its Min edge.
func (r *seamRay) cellAt(grid TileGrid, along float32, highSide bool) image.Point {
	cx, cy := grid.CellOf(r.point(along, r.line()))
	c := image.Point{X: cx, Y: cy}
	if highSide {
		return c
	}
	if r.vertical {
		c.X--
	} else {
		c.Y--
	}
	return c
}

// next returns the cell n cells further along the axis of the ray.
func (r *seamRay) next(c image.Point, n int) image.Point {
	if r.vertical {
		c.Y += n
	} else {
		c.X += n
	}
	return c
}

// cellsBetween returns how many cells b is after a along the axis of the ray.
func (r *seamRay) cellsBetween(a, b image.Point) int {
	if r.vertical {
		return b.Y - a.Y
	}
	return b.X - a.X
}

// cast returns the first place on the ray where the low side of the line is
// solid in low and the high side is solid in high.
func (r *seamRay) cast(low, high *tileGrid) (RayHit, bool) {
	start, _ := r.split(r.from)
	end, _ := r.split(r.from.Add(r.d))
	c := r.cellAt(low.grid, start, false)
	n := r.cellsBetween(c, r.cellAt(low.grid, end, false))
	step := 1
	if n < 0 {
		step = -1
	}
	for range xmath.Abs(n) + 1 {
		best := RayHit{Fraction: float32(math.Inf(1))}
		for i := range low.edgeCount(c) {
			if lo, hi, ok := r.solidEdge(low, c, i, false); ok {
				r.castEdge(high, lo, hi, &best)
			}
		}
		if !math.IsInf(float64(best.Fraction), 1) {
			return best, true
		}
		c = r.next(c, step)
	}
	return RayHit{}, false
}

// castEdge tests the ray against the parts of [lo, hi], where the low side of
// the line is solid, in which the high side is solid in high too. It keeps the
// nearest hit in best.
func (r *seamRay) castEdge(high *tileGrid, lo, hi float32, best *RayHit) {
	line := r.line()
	c := r.cellAt(high.grid, lo, true)
	for range r.cellsBetween(c, r.cellAt(high.grid, hi, true)) + 1 {
		for i := range high.edgeCount(c) {
			a, b, ok := r.solidEdge(high, c, i, true)
			a, b = max(a, lo), min(b, hi)
			if !ok || a >= b {
				continue
			}
			// Any box with the line inside it gives the hit: the ray enters
			// through the end of [a, b], with the rules of every other box.
			box := gfx.Rect{Min: r.point(a, line-1), Max: r.point(b, line+1)}
			if h, ok := xmath.RayRect(r.from, r.d, box); ok && h.T < best.Fraction {
				*best = RayHit{Tiles: high.grid, Cell: c, Normal: h.Normal, Fraction: h.T}
			}
		}
		c = r.next(c, 1)
	}
}

// solidEdge returns the range along the ray in which shape i of the cell c
// reaches the line from its side; false if it does not reach it.
func (r *seamRay) solidEdge(t *tileGrid, c image.Point, i int, highSide bool) (lo, hi float32, ok bool) {
	if !t.partial(c) {
		rect := t.grid.CellRect(c.X, c.Y)
		lo, _ = r.split(rect.Min)
		hi, _ = r.split(rect.Max)
		return lo, hi, true
	}
	ts := &t.shaped.Shapes(c.X, c.Y)[i]
	line := r.line()
	switch ts.Kind {
	case TileShapeRect:
		lo, lowEdge := r.split(ts.Bounds.Min)
		hi, highEdge := r.split(ts.Bounds.Max)
		edge := highEdge
		if highSide {
			edge = lowEdge
		}
		return lo, hi, xmath.Abs(edge-line) <= seamSlack
	case TileShapePolygon:
		// Convex, so its corners on the line are the ends of one edge.
		lo, hi = float32(math.Inf(1)), float32(math.Inf(-1))
		for _, p := range ts.Points {
			if along, across := r.split(p); xmath.Abs(across-line) <= seamSlack {
				lo, hi = min(lo, along), max(hi, along)
			}
		}
		return lo, hi, lo < hi
	}
	return 0, 0, false // a circle touches the line in one point at most
}

// partial reports whether t has exact shapes for the cell c.
func (t *tileGrid) partial(c image.Point) bool {
	return t.shaped != nil && t.shaped.Partial(c.X, c.Y)
}

// edgeCount returns how many shapes of the cell c can reach its edge: none
// for an empty cell and one for a full one.
func (t *tileGrid) edgeCount(c image.Point) int {
	switch {
	case !t.grid.Solid(c.X, c.Y):
		return 0
	case t.partial(c):
		return len(t.shaped.Shapes(c.X, c.Y))
	}
	return 1
}
