package collision

import (
	"image"
	"math"
	"testing"

	"github.com/weakpixel/ecs"

	"github.com/weakpixel/engine/gfx"
)

// testGrid is a TileGrid of 16x16 cells, solid where set.
type testGrid struct{ solid map[image.Point]bool }

func newTestGrid(cells ...image.Point) *testGrid {
	g := &testGrid{solid: map[image.Point]bool{}}
	for _, c := range cells {
		g.solid[c] = true
	}
	return g
}

func (g *testGrid) Solid(cx, cy int) bool { return g.solid[image.Pt(cx, cy)] }
func (g *testGrid) CellRect(cx, cy int) gfx.Rect {
	return rect(float32(cx*16), float32(cy*16), float32(cx*16+16), float32(cy*16+16))
}
func (g *testGrid) CellOf(p gfx.Vec2) (int, int) {
	return int(math.Floor(float64(p.X / 16))), int(math.Floor(float64(p.Y / 16)))
}

// sliceGrid is a TileGrid of 16x16 cells backed by a row-major []bool over
// the cells [x0, x0+w) x [y0, y0+h), like real tile maps. Benchmarks use it
// so they measure the Space, not a map lookup.
type sliceGrid struct {
	x0, y0, w, h int
	solid        []bool
}

func (g *sliceGrid) Solid(cx, cy int) bool {
	x, y := cx-g.x0, cy-g.y0
	return x >= 0 && y >= 0 && x < g.w && y < g.h && g.solid[y*g.w+x]
}
func (g *sliceGrid) CellRect(cx, cy int) gfx.Rect { return (*testGrid)(nil).CellRect(cx, cy) }
func (g *sliceGrid) CellOf(p gfx.Vec2) (int, int) { return (*testGrid)(nil).CellOf(p) }

// sliceFloor is floor as a sliceGrid.
func sliceFloor(y, x0, x1 int) *sliceGrid {
	g := &sliceGrid{x0: x0, y0: y, w: x1 - x0 + 1, h: 1, solid: make([]bool, x1-x0+1)}
	for i := range g.solid {
		g.solid[i] = true
	}
	return g
}

// floor returns a grid with a solid row y from x0 to x1.
func floor(y, x0, x1 int) *testGrid {
	g := newTestGrid()
	for x := x0; x <= x1; x++ {
		g.solid[image.Pt(x, y)] = true
	}
	return g
}

func TestTileContacts(t *testing.T) {
	tw := newWorld(t, Config{})
	g := floor(2, 0, 9) // floor top at y=32
	sp := tw.sys.Space()
	sp.AddTiles(g, TileOptions{Category: lWall})
	// A 20 wide box standing 1 unit deep in the floor, across cells 1 and 2.
	hero := tw.spawn(v(20, 13), box(20, 20, lPlayer, lWall))
	ghost := tw.spawn(v(20, 13), box(20, 20, lPlayer, lPickup)) // does not react to walls
	en, _ := tw.step()
	if len(en) != 1 || en[0].Self != hero || en[0].Tiles != g || en[0].Other != (ecs.Entity{}) {
		t.Fatalf("enters %+v", en)
	}
	cs := sp.Contacts(hero)
	if len(cs) != 2 || cs[0].Cell != image.Pt(1, 2) || cs[1].Cell != image.Pt(2, 2) {
		t.Fatalf("contacts %+v", cs)
	}
	for _, c := range cs {
		if c.Normal != v(0, -1) || c.Depth != 1 {
			t.Errorf("contact %+v: want normal up, depth 1", c)
		}
	}
	if len(sp.Contacts(ghost)) != 0 {
		t.Error("ghost should not touch the floor")
	}
	// Walking along the floor: no new events.
	tw.move(hero, v(40, 13))
	if en, ex := tw.step(); len(en)+len(ex) != 0 {
		t.Fatalf("walking: %+v %+v", en, ex)
	}
	// Standing exactly on the floor only touches it.
	tw.move(hero, v(40, 12))
	if _, ex := tw.step(); len(ex) != 1 || ex[0].Tiles != g || ex[0].Self != hero {
		t.Fatalf("exit %+v", ex)
	}
	tw.move(hero, v(40, 13))
	tw.step()
	if !sp.RemoveTiles(g) || sp.RemoveTiles(g) {
		t.Fatal("RemoveTiles")
	}
	if _, ex := tw.step(); len(ex) != 1 || ex[0].Tiles != g {
		t.Fatalf("exit after remove %+v", ex)
	}
}

func TestAddTilesPanics(t *testing.T) {
	sp := newWorld(t, Config{}).sys.Space()
	g := newTestGrid()
	sp.AddTiles(g, TileOptions{OneWay: OneWayUp})
	if o, ok := sp.Tiles(g); !ok || o.OneWay != OneWayUp {
		t.Errorf("Tiles = %v %v", o, ok)
	}
	mustPanic(t, "collision: tile grid already added", func() { sp.AddTiles(g, TileOptions{}) })
	mustPanic(t, "collision: nil tile grid", func() { sp.AddTiles(nil, TileOptions{}) })
}

// offsetGrid is a testGrid placed at off in the world.
type offsetGrid struct {
	*testGrid
	off gfx.Vec2
}

func (g offsetGrid) CellRect(cx, cy int) gfx.Rect {
	r := g.testGrid.CellRect(cx, cy)
	return gfx.Rect{Min: r.Min.Add(g.off), Max: r.Max.Add(g.off)}
}
func (g offsetGrid) CellOf(p gfx.Vec2) (int, int) { return g.testGrid.CellOf(p.Sub(g.off)) }

func TestTilesAtOffset(t *testing.T) {
	for _, off := range []gfx.Vec2{v(-320, 64), v(48, -96)} {
		tw := newWorld(t, Config{})
		g := offsetGrid{floor(2, 0, 9), off} // floor top at off.Y+32
		sp := tw.sys.Space()
		sp.AddTiles(g, TileOptions{Category: lWall})
		// 20 wide, 1 unit deep in the floor, across cells 1 and 2.
		hero := tw.spawn(off.Add(v(20, 13)), box(20, 20, lPlayer, lWall))
		clear := tw.spawn(v(20, 13), box(20, 20, lPlayer, lWall)) // where the grid would be at (0, 0)
		tw.step()
		cs := sp.Contacts(hero)
		if len(cs) != 2 || cs[0].Cell != image.Pt(1, 2) || cs[1].Cell != image.Pt(2, 2) || cs[0].Normal != v(0, -1) || cs[0].Depth != 1 {
			t.Errorf("off %v: contacts %+v", off, cs)
		}
		if len(sp.Contacts(clear)) != 0 {
			t.Errorf("off %v: a collider at the unshifted position touches the grid", off)
		}
		from, to := off.Add(v(8, 0)), off.Add(v(8, 100))
		h, ok := sp.Raycast(from, to, lWall)
		want := RayHit{Tiles: g, Cell: image.Pt(0, 2), Point: off.Add(v(8, 32)), Normal: v(0, -1), Fraction: 0.32}
		if !ok || h != want {
			t.Errorf("off %v: raycast %+v %v, want %+v", off, h, ok, want)
		}
	}
}
