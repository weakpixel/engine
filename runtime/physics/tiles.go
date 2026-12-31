package physics

import (
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/collision"
	"github.com/weakpixel/engine/xmath"
)

// addTileContact adds the contact of body a with a solid tile cell.
//
// Internal edges: a normal that points into a neighboring solid cell would
// push the body out through a face that is inside the wall. A box sliding
// along a floor of tiles gets such a contact at every seam (its front edge
// overlaps the next cell less than its bottom does) and would snag, so that
// part of the normal is dropped.
func (s *System) addTileContact(c *collision.Contact, a int32) {
	b := &s.bodies[a]
	if b.col == nil || b.col.Sensor || b.inv == (gfx.Vec2{}) {
		return
	}
	n, ok := s.outerNormal(c.Tiles, c.Cell.X, c.Cell.Y, c.Normal, b.col.ReactsTo)
	if !ok {
		return
	}
	tc := Contact{Contact: *c, a: a, b: -1, aDet: true, invA: b.inv}
	tc.Normal = n
	g := s.gridOf(c.Tiles)
	if g.opts.OneWay != collision.OneWayNone {
		_, held := s.warm[tc.key()]
		if !s.oneWayBlocks(a, -1, g.opts.OneWay, n, c.Depth, held) {
			return
		}
	}
	s.mix(&tc, &b.mat, &g.mat)
	s.contacts = append(s.contacts, tc)
}

// outerNormal drops the parts of n that point into solid neighbors of cell
// (cx, cy) of g and reports false when nothing is left. A neighbor may
// belong to another grid that a body with reactsTo collides with: two rooms side
// by side have a grid each, and their floors must be one floor.
func (s *System) outerNormal(g collision.TileGrid, cx, cy int, n gfx.Vec2, reactsTo collision.Categories) (gfx.Vec2, bool) {
	const eps = 1e-6
	if sx := int(xmath.SignEps(n.X, eps)); sx != 0 && s.solidNeighbor(g, cx+sx, cy, reactsTo) {
		n.X = 0
	}
	if sy := int(xmath.SignEps(n.Y, eps)); sy != 0 && s.solidNeighbor(g, cx, cy+sy, reactsTo) {
		n.Y = 0
	}
	return n.NormOk()
}

// solidNeighbor reports whether cell (cx, cy) of g is solid, or the same
// place is a solid cell of another grid. Only a cell that lines up with g's
// counts, since any other leaves a part of the face between them open, and
// no one-way grid, which has no solid sides.
func (s *System) solidNeighbor(g collision.TileGrid, cx, cy int, reactsTo collision.Categories) bool {
	if g.Solid(cx, cy) {
		return true
	}
	if len(s.grids) < 2 {
		return false
	}
	want := g.CellRect(cx, cy)
	for i := range s.grids {
		o := &s.grids[i]
		category := o.opts.Category
		if category == 0 {
			category = collision.DefaultCategory
		}
		if o.grid == g || o.opts.OneWay != collision.OneWayNone || !reactsTo.Any(category) {
			continue
		}
		if x, y := o.grid.CellOf(want.Center()); o.grid.Solid(x, y) && sameRect(o.grid.CellRect(x, y), want) {
			return true
		}
	}
	return false
}

// sameRect reports whether two cells cover the same place, up to the
// rounding of grids far from the origin.
func sameRect(a, b gfx.Rect) bool {
	const tol = 1.0 / 64
	return xmath.Abs(a.Min.X-b.Min.X) < tol && xmath.Abs(a.Min.Y-b.Min.Y) < tol &&
		xmath.Abs(a.Max.X-b.Max.X) < tol && xmath.Abs(a.Max.Y-b.Max.Y) < tol
}

// gridOf returns the info of a tile grid of this tick.
func (s *System) gridOf(g collision.TileGrid) *gridInfo {
	for i := range s.grids {
		if s.grids[i].grid == g {
			return &s.grids[i]
		}
	}
	// A grid added during the tick.
	opts, _ := s.space.Tiles(g)
	m, ok := s.tileMats[g]
	if !ok {
		m = s.defMat
	}
	s.grids = append(s.grids, gridInfo{grid: g, opts: opts, mat: m})
	return &s.grids[len(s.grids)-1]
}
