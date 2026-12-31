package physics

import (
	"image"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/runtime/collision"
)

// tileWorld has a 20-cell tile floor whose top is at y=64.
func tileWorld(t *testing.T, m *Material) (*world, *grid) {
	tw := newWorld(t, platformer)
	g := newGrid().row(4, 0, 19)
	tw.sys.Space().AddTiles(g, collision.TileOptions{Category: lWall})
	if m != nil {
		tw.sys.SetTileMaterial(g, *m)
	}
	return tw, g
}

func TestSlideAcrossTileSeams(t *testing.T) {
	tw, _ := tileWorld(t, &Material{}) // ice: only seams could slow it
	b := tw.box(v(4, 52), 12, 12)
	tw.step(5)
	*tw.vel(b) = v(200, 0)
	for i := range 80 {
		tw.step(1)
		if vx := tw.vel(b).X; vx != 200 {
			t.Fatalf("tick %d at x=%v: speed %v, want 200 (snagged on a seam?)", i, tw.pos(b).X, vx)
		}
	}
	if y := tw.pos(b).Y; !near(y, 52, 0.5) {
		t.Errorf("box at y=%v, want resting at ~52", y)
	}
	if x := tw.pos(b).X; x < 250 {
		t.Errorf("box only reached x=%v", x)
	}
}

func TestWallStopsBody(t *testing.T) {
	tw, g := tileWorld(t, nil)
	for y := 0; y < 4; y++ {
		g.solid[image.Pt(10, y)] = true
	}
	b := tw.box(v(100, 52), 12, 12)
	tw.step(5)
	*tw.vel(b) = v(300, 0)
	tw.step(30)
	if x := tw.pos(b).X; !near(x, 160-12, 0.5) {
		t.Errorf("box stopped at x=%v, want ~%v (flush at the wall)", x, 160-12)
	}
	if vx := tw.vel(b).X; vx != 0 {
		t.Errorf("box still moves at %v into the wall", vx)
	}
}

func TestTileMaterial(t *testing.T) {
	tw, _ := tileWorld(t, &Material{Friction: 1, SurfaceVel: v(-40, 0)})
	b := tw.box(v(100, 52), 12, 12)
	tw.step(60)
	if vx := tw.vel(b).X; !near(vx, -40, 0.5) {
		t.Errorf("box on a conveyor grid moves at %v, want -40", vx)
	}
}

func TestLandOnSeam(t *testing.T) {
	tw, _ := tileWorld(t, nil)
	b := tw.box(v(46, 0), 12, 12) // 2 units over the seam at x=48
	*tw.vel(b) = v(0, 600)
	tw.step(60)
	if p := tw.pos(b); !near(p.X, 46, 0.01) || !near(p.Y, 52, 0.5) {
		t.Errorf("box landed at %v, want (46, ~52)", p)
	}
}

// splitFloor adds the floor of tileWorld as two grids that meet at x=160, as
// two rooms side by side have it. The right one counts its cells from its own
// corner.
func splitFloor(t *testing.T) (tw *world, left, right *grid) {
	tw = newWorld(t, platformer)
	left, right = newGrid().row(4, 0, 9), newGrid().row(4, 0, 9)
	right.off = v(160, 0)
	for _, g := range []*grid{left, right} {
		tw.sys.Space().AddTiles(g, collision.TileOptions{Category: lWall})
		tw.sys.SetTileMaterial(g, Material{}) // ice: only the seam could slow it
	}
	return tw, left, right
}

func TestGridSeam(t *testing.T) {
	for _, speed := range []float32{60, 200, -200} {
		tw, _, _ := splitFloor(t)
		b := tw.box(v(150-speed/4, 52), 12, 12)
		tw.step(5)
		*tw.vel(b) = v(speed, 0)
		for range 30 {
			tw.step(1)
			if got := tw.vel(b).X; got != speed {
				t.Fatalf("speed %v at x=%v, want %v (snagged on the seam?)", got, tw.pos(b).X, speed)
			}
			if y := tw.pos(b).Y; !near(y, 52, 0.5) {
				t.Fatalf("box at y=%v while sliding, want ~52", y)
			}
		}
	}
	t.Run("land", func(t *testing.T) {
		tw, _, _ := splitFloor(t)
		b := tw.box(v(158, 0), 12, 12) // 2 units left of the seam, 10 right
		*tw.vel(b) = v(0, 600)
		tw.step(60)
		if p := tw.pos(b); !near(p.X, 158, 0.01) || !near(p.Y, 52, 0.5) {
			t.Errorf("box landed at %v, want (158, ~52)", p)
		}
	})
	// Only what the body collides with, and only where the cells line up,
	// closes the side of a tile.
	for name, open := range map[string]func(tw *world, right *grid){
		"other category": func(tw *world, right *grid) {
			tw.sys.Space().RemoveTiles(right)
			tw.sys.Space().AddTiles(right, collision.TileOptions{Category: lBody << 5})
		},
		"not in line": func(_ *world, right *grid) { right.off = v(160, 8) },
	} {
		t.Run(name, func(t *testing.T) {
			tw, left, right := splitFloor(t)
			open(tw, right)
			if tw.sys.solidNeighbor(left, 10, 4, lWall) {
				t.Error("the cell right of the left floor counts as solid")
			}
		})
	}
	t.Run("wall", func(t *testing.T) {
		tw, _, right := splitFloor(t)
		for y := range 4 {
			right.solid[image.Pt(0, y)] = true
		}
		b := tw.box(v(100, 52), 12, 12)
		tw.step(5)
		*tw.vel(b) = v(300, 0)
		tw.step(30)
		if p := tw.pos(b); !near(p.X, 160-12, 0.5) || !near(p.Y, 52, 0.5) {
			t.Errorf("box at %v, want flush at the wall on the seam, (148, ~52)", p)
		}
	})
	t.Run("fast fall while moving", func(t *testing.T) {
		tw, _, _ := splitFloor(t)
		b := tw.box(v(120, 0), 12, 12)
		*tw.vel(b) = v(200, 500)
		tw.step(60)
		if p, vx := tw.pos(b), tw.vel(b).X; vx != 200 || !near(p.Y, 52, 0.5) {
			t.Errorf("box at %v with speed %v, want 200 along the floor", p, vx)
		}
	})
}

// TestSlideAcrossCategories: the solid tiles of one floor in two grids, as a
// tile layer with two categories has them, are one floor to a body that reacts
// to both. A body that reacts to one of them falls through the other.
func TestSlideAcrossCategories(t *testing.T) {
	const lIce = collision.Categories(1 << 12)
	tw := newWorld(t, platformer)
	even, odd := newGrid(), newGrid()
	for x := range 20 {
		g := even
		if x%2 == 1 {
			g = odd
		}
		g.solid[image.Pt(x, 4)] = true
	}
	tw.sys.Space().AddTiles(even, collision.TileOptions{Category: lWall})
	tw.sys.Space().AddTiles(odd, collision.TileOptions{Category: lIce})
	tw.sys.SetTileMaterial(even, Material{})
	tw.sys.SetTileMaterial(odd, Material{})
	b, ghost := tw.box(v(4, 52), 12, 12), tw.box(v(18, 40), 12, 12)
	ecs.GetComp[collision.Collider](tw.w, b).ReactsTo = lWall | lIce
	ecs.GetComp[collision.Collider](tw.w, ghost).ReactsTo = lWall
	tw.step(5)
	*tw.vel(b) = v(200, 0)
	for i := range 60 {
		tw.step(1)
		if vx := tw.vel(b).X; vx != 200 {
			t.Fatalf("tick %d at x=%v: speed %v, want 200 (snagged on a seam?)", i, tw.pos(b).X, vx)
		}
	}
	if y := tw.pos(b).Y; !near(y, 52, 0.5) {
		t.Errorf("box at y=%v, want resting at ~52", y)
	}
	if y := tw.pos(ghost).Y; y < 80 {
		t.Errorf("the box that does not react to ice rests on it at y=%v", y)
	}
}
