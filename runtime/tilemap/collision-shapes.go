package tilemap

import (
	"math"
	"slices"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/collision"
)

// A CollisionGrid is a collision.ShapedTileGrid: a collision.Space tests
// colliders against the real shapes of its partial cells.
var _ collision.ShapedTileGrid = (*CollisionGrid)(nil)

// ellipseSegments is how many corners approximate an ellipse that is not a
// circle (the narrow phase has no ellipse): the polygon is inscribed, so it
// is at most 1 - cos(pi/24), under 1%, smaller than the ellipse.
const ellipseSegments = 24

// cellShapes holds the exact shapes of the partial cells of a grid, in two
// copies: local (map pixels, never changed) and world (the local ones moved
// by the grid's world origin). The world copy is what [CollisionGrid.Shapes]
// returns, so the narrow phase reads prepared shapes and allocates nothing.
// Shapes of one cell are contiguous: cell i owns [start[i], start[i+1]).
type cellShapes struct {
	start        []int32
	local, world []collision.TileShape
	// localPts and worldPts hold the corners of every polygon; a shape's
	// Points is a window into one of them (shared by the cells the polygon
	// overlaps).
	localPts, worldPts []gfx.Vec2
}

// part is one convex piece of a tile shape, in map pixels.
type part struct {
	r      rectf // bounds
	kind   collision.TileShapeKind
	center vec2f   // circle
	radius float64 // circle
	pts    []vec2f // polygon
	axis   bool    // an axis-aligned rectangle: may cover whole cells
	empty  bool    // no area (a point): marks cells, has no shape
}

// cellRef says that shape `shape` of the grid's shape list overlaps `cell`.
type cellRef struct{ cell, shape int32 }

// shapeBuilder collects the shapes while the grid is built.
type shapeBuilder struct {
	parts []part
	refs  []cellRef
}

// tileXform places tile pixels on the map: scale, flips about the tile's
// center (see flipRect), then the tile's top-left corner.
type tileXform struct {
	sx, sy, w, h float64
	flip         Flip
	left, top    float64
}

func (t tileXform) point(x, y float64) vec2f {
	x, y = x*t.sx-t.w/2, y*t.sy-t.h/2
	if t.flip&FlipD != 0 {
		x, y = y, x
	}
	if t.flip&FlipH != 0 {
		x = -x
	}
	if t.flip&FlipV != 0 {
		y = -y
	}
	return vec2f{x + t.w/2 + t.left, y + t.h/2 + t.top}
}

// partsOf places the shape o of a tile on the map and splits it into convex
// parts. A point has no area: it marks its cell but has no shape.
func partsOf(o *Shape, xf tileXform) []part {
	if o.Kind == ShapePoint {
		r := scaleRect(shapeBounds(o), xf.sx, xf.sy)
		r = flipRect(r, xf.flip, xf.w, xf.h).Add(vec2f{xf.left, xf.top})
		return []part{{r: r, kind: collision.TileShapeRect, empty: true}}
	}
	return outlineParts(o, xf)
}

func outlineParts(o *Shape, xf tileXform) []part {
	// The outline in tile pixels, before rotation about (X, Y).
	var local []vec2f
	switch o.Kind {
	case ShapePolygon:
		local = make([]vec2f, len(o.Points))
		for i, p := range o.Points {
			local[i] = vec2f{p.X, p.Y}
		}
	case ShapeEllipse:
		if o.W == o.H && xf.sx == xf.sy {
			c := rotate(o, vec2f{o.W / 2, o.H / 2})
			r := o.W / 2 * math.Abs(xf.sx)
			c = xf.point(c.x, c.y)
			return []part{{
				r:    rectf{c.x - r, c.y - r, c.x + r, c.y + r},
				kind: collision.TileShapeCircle, center: c, radius: r, empty: r == 0,
			}}
		}
		for k := range ellipseSegments {
			a := 2 * math.Pi * float64(k) / ellipseSegments
			local = append(local, vec2f{o.W / 2 * (1 + math.Cos(a)), o.H / 2 * (1 + math.Sin(a))})
		}
	default:
		local = []vec2f{{0, 0}, {o.W, 0}, {o.W, o.H}, {0, o.H}}
	}
	pts := make([]vec2f, len(local))
	for i, p := range local {
		q := rotate(o, p)
		pts[i] = xf.point(q.x, q.y)
	}
	if o.Kind == ShapeRect && math.Mod(o.Rotation, 90) == 0 {
		r := boundsOf(pts)
		return []part{{r: r, kind: collision.TileShapeRect, axis: true, empty: r.x0 == r.x1 || r.y0 == r.y1}}
	}
	convex := convexParts(pts)
	if convex == nil {
		// No area or not a simple polygon: fall back to the bounding box.
		r := boundsOf(pts)
		return []part{{r: r, kind: collision.TileShapeRect, empty: r.x0 == r.x1 || r.y0 == r.y1}}
	}
	parts := make([]part, len(convex))
	for i, c := range convex {
		parts[i] = part{r: boundsOf(c), kind: collision.TileShapePolygon, pts: c}
	}
	return parts
}

// rotate returns p, relative to (X, Y), rotated clockwise by o.Rotation about
// it and placed in tile pixels, as shapeBounds does.
func rotate(o *Shape, p vec2f) vec2f {
	sin, cos := math.Sincos(o.Rotation * math.Pi / 180)
	if o.Rotation == 0 {
		sin, cos = 0, 1
	}
	return vec2f{o.X + p.x*cos - p.y*sin, o.Y + p.x*sin + p.y*cos}
}

func boundsOf(pts []vec2f) rectf {
	r := rectf{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for _, p := range pts {
		r = rectf{min(r.x0, p.x), min(r.y0, p.y), max(r.x1, p.x), max(r.y1, p.y)}
	}
	return r
}

// add marks the cells the parts overlap on g and remembers the parts with
// area for the cells they overlap.
func (b *shapeBuilder) add(g *CollisionGrid, parts []part) {
	for _, p := range parts {
		g.mark(p.r, p.axis)
		if p.empty {
			continue
		}
		b.parts = append(b.parts, p)
		tw, th := float64(g.CellSize.X), float64(g.CellSize.Y)
		x0, x1 := overlapRange(p.r.x0, p.r.x1, tw)
		y0, y1 := overlapRange(p.r.y0, p.r.y1, th)
		for cy := y0; cy < y1; cy++ {
			for cx := x0; cx < x1; cx++ {
				if i, ok := g.index(cx, cy); ok {
					b.refs = append(b.refs, cellRef{int32(i), int32(len(b.parts) - 1)})
				}
			}
		}
	}
}

// finish lays the shapes out cell by cell and places them at the grid's
// world origin.
func (b *shapeBuilder) finish(g *CollisionGrid) {
	cs := &g.shapes
	cs.start = make([]int32, len(g.cells)+1)
	if len(b.refs) == 0 {
		return
	}
	// Stable: the shapes of a cell keep the order they were added in.
	slices.SortStableFunc(b.refs, func(a, c cellRef) int { return int(a.cell) - int(c.cell) })
	// One window into localPts per polygon.
	type window struct{ a, b int32 }
	wins := make([]window, len(b.parts))
	for i, p := range b.parts {
		wins[i].a = int32(len(cs.localPts))
		for _, q := range p.pts {
			cs.localPts = append(cs.localPts, gfx.Vec2{X: float32(q.x), Y: float32(q.y)})
		}
		wins[i].b = int32(len(cs.localPts))
	}
	cs.worldPts = make([]gfx.Vec2, len(cs.localPts))
	for _, r := range b.refs {
		p := &b.parts[r.shape]
		ts := collision.TileShape{
			Kind:   p.kind,
			Bounds: gfx.Rect{Min: gfx.Vec2{X: float32(p.r.x0), Y: float32(p.r.y0)}, Max: gfx.Vec2{X: float32(p.r.x1), Y: float32(p.r.y1)}},
			Center: gfx.Vec2{X: float32(p.center.x), Y: float32(p.center.y)},
			Radius: float32(p.radius),
		}
		w := ts
		if p.kind == collision.TileShapePolygon {
			ts.Points = cs.localPts[wins[r.shape].a:wins[r.shape].b]
			w.Points = cs.worldPts[wins[r.shape].a:wins[r.shape].b]
		}
		cs.local = append(cs.local, ts)
		cs.world = append(cs.world, w)
		cs.start[r.cell+1]++
	}
	for i := range g.cells {
		cs.start[i+1] += cs.start[i]
	}
	g.placeShapes()
}

// placeShapes recomputes the world shapes from the local ones.
func (g *CollisionGrid) placeShapes() {
	cs := &g.shapes
	o := g.world
	for i, p := range cs.localPts {
		cs.worldPts[i] = p.Add(o)
	}
	for i := range cs.local {
		l, w := &cs.local[i], &cs.world[i]
		w.Bounds = gfx.Rect{Min: l.Bounds.Min.Add(o), Max: l.Bounds.Max.Add(o)}
		w.Center = l.Center.Add(o)
	}
}

// Partial reports whether cell (cx, cy) is [CollisionPartial] and holds
// exact shapes: [CollisionGrid.Shapes] are what a collider is tested
// against. A cell that [CollisionGrid.Set] made partial has none and counts
// as a full box.
func (g *CollisionGrid) Partial(cx, cy int) bool {
	i, ok := g.index(cx, cy)
	return ok && g.cells[i] == CollisionPartial && g.shapes.start[i+1] > g.shapes.start[i]
}

// Shapes returns the shapes of cell (cx, cy) in world pixels, placed like
// the tile is drawn (anchor, tileset offset, grid scale, flips, layer offset
// and the grid's world origin): the shapes of the tile in the cell and of
// the tiles around it that reach into it. It is nil for a cell without
// shapes. The slice belongs to the grid: do not change it; it is valid until
// [CollisionGrid.SetWorldOrigin]. Polygons are convex (a concave outline is
// split), and an ellipse that is not a circle is a 24-sided polygon inside
// it. Cost O(1), no allocation.
func (g *CollisionGrid) Shapes(cx, cy int) []collision.TileShape {
	i, ok := g.index(cx, cy)
	if !ok || len(g.shapes.world) == 0 {
		return nil
	}
	return g.shapes.world[g.shapes.start[i]:g.shapes.start[i+1]]
}
