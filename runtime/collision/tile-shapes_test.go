package collision

import (
	"image"
	"math"
	"testing"
	"time"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
)

// shapedGrid is a 16x16-cell grid whose cell (0, 0) is partial: a lower-right
// triangle (0,16) (16,16) (16,0), plus a disc at (24, 8) in cell (1, 0)
// and a half-height slab in cell (2, 0).
type shapedGrid struct{ testGrid }

func newShapedGrid() *shapedGrid {
	return &shapedGrid{*newTestGrid(image.Pt(0, 0), image.Pt(1, 0), image.Pt(2, 0), image.Pt(3, 0))}
}

var shapedCells = map[image.Point][]TileShape{
	{0, 0}: {{Kind: TileShapePolygon, Bounds: rect(0, 0, 16, 16), Points: []gfx.Vec2{v(0, 16), v(16, 16), v(16, 0)}}},
	{1, 0}: {{Kind: TileShapeCircle, Bounds: rect(20, 4, 28, 12), Center: v(24, 8), Radius: 4}},
	{2, 0}: {{Kind: TileShapeRect, Bounds: rect(32, 8, 48, 16)}},
}

func (g *shapedGrid) Partial(cx, cy int) bool { return shapedCells[image.Pt(cx, cy)] != nil }
func (g *shapedGrid) Shapes(cx, cy int) []TileShape {
	return shapedCells[image.Pt(cx, cy)]
}

func TestShapedTileContacts(t *testing.T) {
	tests := []struct {
		name string
		pos  gfx.Vec2 // top-left of the collider
		size gfx.Vec2
		hit  bool
		cell image.Point
	}{
		{"box in the empty corner of the triangle", v(0, 0), v(4, 4), false, image.Pt(0, 0)},
		{"box on the hypotenuse", v(10, 10), v(4, 4), true, image.Pt(0, 0)},
		{"box in the triangle's tip", v(14, 12), v(2, 4), true, image.Pt(0, 0)},
		{"box just above the hypotenuse", v(4, 4), v(4, 4), false, image.Pt(0, 0)},
		{"box beside the disc", v(16, 0), v(3, 16), false, image.Pt(1, 0)},
		{"box in the disc", v(22, 6), v(4, 4), true, image.Pt(1, 0)},
		{"box in a corner of the disc's cell", v(16, 0), v(4, 4), false, image.Pt(1, 0)},
		{"box above the slab", v(34, 0), v(4, 7), false, image.Pt(2, 0)},
		{"box in the slab", v(34, 4), v(4, 5), true, image.Pt(2, 0)},
		{"full cell", v(50, 4), v(4, 4), true, image.Pt(3, 0)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tw := newWorld(t, Config{})
			sp := tw.sys.Space()
			sp.AddTiles(newShapedGrid(), TileOptions{Category: lWall})
			e := tw.spawn(tc.pos, Collider{Size: tc.size, Category: lPlayer, ReactsTo: lWall})
			tw.step()
			cs := sp.Contacts(e)
			if got := len(cs) > 0; got != tc.hit {
				t.Fatalf("contacts %+v, want hit = %v", cs, tc.hit)
			}
			if tc.hit && cs[0].Cell != tc.cell {
				t.Errorf("cell %v, want %v", cs[0].Cell, tc.cell)
			}
		})
	}
}

func TestShapedContactNormals(t *testing.T) {
	tw := newWorld(t, Config{})
	sp := tw.sys.Space()
	sp.AddTiles(newShapedGrid(), TileOptions{Category: lWall})
	// A box poking through the hypotenuse from above-left: pushed up-left.
	e := tw.spawn(v(4, 4), Collider{Size: v(6, 6), Category: lPlayer, ReactsTo: lWall})
	// A disc touching the triangle's slanted edge.
	c := tw.spawn(v(6, 6), Collider{Shape: ShapeCircle, Size: v(4, 0), Category: lEnemy, ReactsTo: lWall})
	tw.step()
	h := float32(math.Sqrt2 / 2)
	for _, tc := range []struct {
		name string
		e    ecs.Entity
	}{{"box", e}, {"circle", c}} {
		cs := sp.Contacts(tc.e)
		if len(cs) != 1 {
			t.Fatalf("%s: contacts %+v", tc.name, cs)
		}
		if n := cs[0].Normal; math.Abs(float64(n.X+h)) > 1e-4 || math.Abs(float64(n.Y+h)) > 1e-4 || cs[0].Depth <= 0 {
			t.Errorf("%s: normal %v depth %v, want (-0.707, -0.707)", tc.name, n, cs[0].Depth)
		}
	}
}

func TestShapedGridOptions(t *testing.T) {
	// With FullCells (per grid) or Config.FullTileCells, the empty corner of
	// the triangle's cell blocks like a full box.
	for _, tc := range []struct {
		name string
		cfg  Config
		opts TileOptions
	}{
		{"option", Config{}, TileOptions{Category: lWall, FullCells: true}},
		{"config", Config{FullTileCells: true}, TileOptions{Category: lWall}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tw := newWorld(t, tc.cfg)
			sp := tw.sys.Space()
			sp.AddTiles(newShapedGrid(), tc.opts)
			e := tw.spawn(v(0, 0), Collider{Size: v(4, 4), Category: lPlayer, ReactsTo: lWall})
			tw.step()
			if len(sp.Contacts(e)) != 1 {
				t.Error("no full-box contact")
			}
		})
	}
}

func TestShapedRaycast(t *testing.T) {
	tw := newWorld(t, Config{})
	sp := tw.sys.Space()
	g := newShapedGrid()
	sp.AddTiles(g, TileOptions{Category: lWall})
	tw.step()
	h := float32(math.Sqrt2 / 2)
	tests := []struct {
		name     string
		from, to gfx.Vec2
		ok       bool
		want     RayHit
	}{
		// Down through the empty corner, then onto the hypotenuse at x=8: y=8.
		{"onto the hypotenuse", v(8, -4), v(8, 20), true, RayHit{Tiles: g, Cell: image.Pt(0, 0), Point: v(8, 8), Normal: v(-h, -h), Fraction: 0.5}},
		// Along the top of the empty corner: passes cell (0,0) above the
		// triangle and enters the disc's cell without a hit there too.
		{"through the empty part", v(-4, 2), v(13, 2), false, RayHit{}},
		{"into the disc", v(18, 8), v(30, 8), true, RayHit{Tiles: g, Cell: image.Pt(1, 0), Point: v(20, 8), Normal: v(-1, 0), Fraction: 1.0 / 6}},
		{"above the slab", v(33, 2), v(47, 2), false, RayHit{}},
		{"into the slab", v(40, 0), v(40, 20), true, RayHit{Tiles: g, Cell: image.Pt(2, 0), Point: v(40, 8), Normal: v(0, -1), Fraction: 0.4}},
		{"from inside the triangle", v(12, 12), v(12, 20), true, RayHit{Tiles: g, Cell: image.Pt(0, 0), Point: v(12, 12)}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := sp.Raycast(tc.from, tc.to, lWall)
			if ok != tc.ok {
				t.Fatalf("hit = %v (%+v), want %v", ok, got, tc.ok)
			}
			near := func(a, b gfx.Vec2) bool { return a.Dist(b) < 1e-3 }
			if ok && (got.Tiles != g || got.Cell != tc.want.Cell || !near(got.Point, tc.want.Point) || !near(got.Normal, tc.want.Normal) || math.Abs(float64(got.Fraction-tc.want.Fraction)) > 1e-4) {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestShapedTilesAllocs(t *testing.T) {
	w := ecs.NewWorld()
	sys := NewSystem(w, Config{})
	var sched system.Schedule
	sched.AddRunner(sys)
	g := newShapedGrid()
	sys.Space().AddTiles(g, TileOptions{Category: lWall})
	for i := range 20 {
		w.NewEntity(gfx.Transform{Pos: v(float32(i*2), 4)}, Collider{Size: v(6, 6), Category: lPlayer, ReactsTo: lWall})
		w.NewEntity(gfx.Transform{Pos: v(float32(i*2), 4)}, Collider{Shape: ShapeCircle, Size: v(3, 0), Category: lPlayer, ReactsTo: lWall})
	}
	run := func() { sched.Run(w, time.Second/60) }
	for range 5 {
		run()
	}
	if a := testing.AllocsPerRun(50, run); a != 0 {
		t.Errorf("run allocs = %v, want 0", a)
	}
	ray := func() { sys.Space().Raycast(v(8, -4), v(8, 20), AllCategories) }
	ray()
	if a := testing.AllocsPerRun(50, ray); a != 0 {
		t.Errorf("raycast allocs = %v, want 0", a)
	}
}
