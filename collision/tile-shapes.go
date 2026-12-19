package collision

import (
	"math"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/xmath"
)

// TileShapeKind is the geometry of a [TileShape].
type TileShapeKind uint8

// Tile shape kinds.
const (
	// TileShapeRect is the axis-aligned box Bounds.
	TileShapeRect TileShapeKind = iota
	// TileShapeCircle is the disc at Center with Radius.
	TileShapeCircle
	// TileShapePolygon is the convex polygon Points.
	TileShapePolygon
)

// TileShape is one solid shape inside a partial cell of a [ShapedTileGrid],
// in world units. It is a prepared value: nothing is derived from it per
// tick.
type TileShape struct {
	Kind TileShapeKind
	// Bounds is the axis-aligned box around the shape, for every kind.
	Bounds gfx.Rect
	// Center and Radius describe a TileShapeCircle.
	Center gfx.Vec2
	Radius float32
	// Points are the corners of a TileShapePolygon: convex, at least three,
	// either winding. A concave outline is split into convex parts by the
	// grid, each of them one TileShape.
	Points []gfx.Vec2
}

// ShapedTileGrid is a [TileGrid] that knows the exact shapes inside some of
// its solid cells (a half-height slab, a diagonal polygon). [Space.AddTiles]
// checks for it once; a plain TileGrid counts every solid cell as a full box.
type ShapedTileGrid interface {
	TileGrid
	// Partial reports whether cell (cx, cy) holds Shapes that do not cover
	// it. It implies Solid. A solid cell that is not partial is a full box.
	Partial(cx, cy int) bool
	// Shapes returns the shapes of a partial cell. The slice belongs to the
	// grid and stays valid until the grid changes; it is not copied, so that
	// the narrow phase does not allocate.
	Shapes(cx, cy int) []TileShape
}

// shapeContact tests the collider sh against one tile shape. Rect and circle
// tile shapes go through the built-in pairs; polygons use SAT. The normal
// points from sh out of the tile shape. sh is a rect or a circle.
func (s *Space) shapeContact(sh *Shape, ts *TileShape) (gfx.Vec2, float32, bool) {
	switch ts.Kind {
	case TileShapeRect:
		s.cell = rectShape(ts.Bounds)
		return s.narrow.test(sh, &s.cell)
	case TileShapeCircle:
		s.cell = Shape{Kind: ShapeCircle, Bounds: ts.Bounds, Center: ts.Center, Radius: ts.Radius}
		return s.narrow.test(sh, &s.cell)
	}
	if sh.Kind == ShapeCircle {
		return circlePoly(sh, ts.Points)
	}
	return rectPoly(sh, ts.Points)
}

// satAxis is the running result of a separating-axis test.
type satAxis struct {
	n     gfx.Vec2
	depth float32
}

// try folds in the axis n (unit length): the box or disc projects to
// [lo, hi] and the polygon to [plo, phi]. It reports false when they are
// apart, so the shapes do not overlap.
func (r *satAxis) try(n gfx.Vec2, lo, hi, plo, phi float32) bool {
	o := min(hi, phi) - max(lo, plo)
	if o <= 0 {
		return false
	}
	if o < r.depth {
		r.depth = o
		// Push self away from the polygon along the axis.
		if lo+hi < plo+phi {
			r.n = n.Neg()
		} else {
			r.n = n
		}
	}
	return true
}

func project(pts []gfx.Vec2, n gfx.Vec2) (lo, hi float32) {
	lo, hi = float32(math.Inf(1)), float32(math.Inf(-1))
	for _, p := range pts {
		d := p.Dot(n)
		lo, hi = min(lo, d), max(hi, d)
	}
	return lo, hi
}

// edgeAxis returns the unit normal of the edge a-b, false for a zero edge.
func edgeAxis(a, b gfx.Vec2) (gfx.Vec2, bool) {
	e := b.Sub(a)
	return gfx.Vec2{X: e.Y, Y: -e.X}.NormOk()
}

// rectPoly separates the box a from the convex polygon pts: the normal
// pushes the box out.
func rectPoly(a *Shape, pts []gfx.Vec2) (gfx.Vec2, float32, bool) {
	res := satAxis{depth: float32(math.Inf(1))}
	b := a.Bounds
	c := b.Center()
	h := gfx.Vec2{X: (b.Max.X - b.Min.X) / 2, Y: (b.Max.Y - b.Min.Y) / 2}
	axis := func(n gfx.Vec2) bool {
		r := h.X*xmath.Abs(n.X) + h.Y*xmath.Abs(n.Y)
		m := c.Dot(n)
		plo, phi := project(pts, n)
		return res.try(n, m-r, m+r, plo, phi)
	}
	if !axis(gfx.Vec2{X: 1}) || !axis(gfx.Vec2{Y: 1}) {
		return gfx.Vec2{}, 0, false
	}
	for i, p := range pts {
		if n, ok := edgeAxis(pts[(i+len(pts)-1)%len(pts)], p); ok && !axis(n) {
			return gfx.Vec2{}, 0, false
		}
	}
	return res.n, res.depth, true
}

// circlePoly separates the disc a from the convex polygon pts: the normal
// pushes the disc out.
func circlePoly(a *Shape, pts []gfx.Vec2) (gfx.Vec2, float32, bool) {
	res := satAxis{depth: float32(math.Inf(1))}
	axis := func(n gfx.Vec2) bool {
		m := a.Center.Dot(n)
		plo, phi := project(pts, n)
		return res.try(n, m-a.Radius, m+a.Radius, plo, phi)
	}
	nearest, nd := pts[0], float32(math.Inf(1))
	for i, p := range pts {
		if d := p.DistSq(a.Center); d < nd {
			nearest, nd = p, d
		}
		if n, ok := edgeAxis(pts[(i+len(pts)-1)%len(pts)], p); ok && !axis(n) {
			return gfx.Vec2{}, 0, false
		}
	}
	// The corner nearest to the center: the axis a rounded disc can be
	// stopped on that no edge normal covers.
	if n, ok := a.Center.Sub(nearest).NormOk(); ok && !axis(n) {
		return gfx.Vec2{}, 0, false
	}
	return res.n, res.depth, true
}

// rayTileShape tests the ray against one tile shape.
func rayTileShape(from, d gfx.Vec2, ts *TileShape) (xmath.Hit, bool) {
	switch ts.Kind {
	case TileShapeRect:
		return xmath.RayRect(from, d, ts.Bounds)
	case TileShapeCircle:
		return xmath.RayCircle(from, d, xmath.Circle{C: ts.Center, R: ts.Radius})
	}
	if xmath.PointInPolygon(from, ts.Points) {
		return xmath.Hit{Point: from}, true
	}
	best, found := xmath.Hit{T: float32(math.Inf(1))}, false
	for i, b := range ts.Points {
		a := ts.Points[(i+len(ts.Points)-1)%len(ts.Points)]
		if h, ok := xmath.RaySegment(from, d, a, b); ok && h.T < best.T {
			best, found = h, true
		}
	}
	return best, found
}
