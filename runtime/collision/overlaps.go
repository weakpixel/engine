package collision

import (
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
)

// OverlapOptions say what [Space.Overlaps] leaves out. The zero value leaves
// out nothing.
type OverlapOptions struct {
	// Except is one entity that does not count, such as the one that looks
	// for room around itself.
	Except ecs.Entity
	// SkipEntities leaves out every collider, so that only tiles count.
	SkipEntities bool
	// SkipTiles leaves out the tile grids, so that only colliders count.
	SkipTiles bool
}

// Overlaps reports whether r shares an area with a collider of the last run or
// a solid tile, of one of categories. Touching is not enough, and an empty r
// overlaps nothing. Colliders count as in [Space.QueryRect]. Tiles are read
// now; a partial cell of a [ShapedTileGrid] counts by its shapes, and a
// one-way tile counts like any other.
//
// It stops at the first hit. The cost is that of the cells and colliders in r
// up to there. It does not allocate once warm.
func (s *Space) Overlaps(r gfx.Rect, categories Categories, opts OverlapOptions) bool {
	if r.Empty() {
		return false
	}
	return !opts.SkipTiles && s.overlapsTiles(r, categories) ||
		!opts.SkipEntities && s.overlapsEntities(r, categories, opts.Except)
}

func (s *Space) overlapsEntities(r gfx.Rect, categories Categories, except ecs.Entity) bool {
	for e := range s.QueryRect(r, categories) {
		if e != except {
			return true
		}
	}
	return false
}

func (s *Space) overlapsTiles(r gfx.Rect, categories Categories) bool {
	// The area lives in the Space: a local would escape to the heap, because
	// the narrow phase may hand it to a custom NarrowFunc.
	s.probe = rectShape(r)
	for i := range s.tiles {
		t := &s.tiles[i]
		if !t.category.Any(categories) {
			continue
		}
		x0, y0, x1, y1 := cellsOf(t.grid, r)
		for cy := y0; cy <= y1; cy++ {
			for cx := x0; cx <= x1; cx++ {
				if t.grid.Solid(cx, cy) && s.probeOverlapsCell(t, cx, cy) {
					return true
				}
			}
		}
	}
	return false
}

// probeOverlapsCell tests s.probe against the solid cell (cx, cy) of t.
func (s *Space) probeOverlapsCell(t *tileGrid, cx, cy int) bool {
	if t.shaped == nil || !t.shaped.Partial(cx, cy) {
		return s.probe.Bounds.Overlaps(t.grid.CellRect(cx, cy))
	}
	shapes := t.shaped.Shapes(cx, cy)
	for i := range shapes {
		if _, _, ok := s.shapeContact(&s.probe, &shapes[i]); ok {
			return true
		}
	}
	return false
}
