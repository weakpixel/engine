package collision

import (
	"image"
	"testing"

	"github.com/weakpixel/engine/gfx"
)

// edgeGrid has partial cells that reach the line x = 16: on its left a slope
// that is 8 high there, on its right a slab of 4 (row 0) and a disc (row 1).
type edgeGrid struct{ testGrid }

var edgeCells = map[image.Point][]TileShape{
	{0, 0}: {{Kind: TileShapePolygon, Bounds: rect(0, 8, 16, 16), Points: []gfx.Vec2{v(0, 16), v(16, 16), v(16, 8)}}},
	{1, 0}: {{Kind: TileShapeRect, Bounds: rect(16.004, 12, 32, 16)}},
	{0, 1}: {{Kind: TileShapeRect, Bounds: rect(0, 16, 12, 32)}},
	{1, 1}: {{Kind: TileShapeCircle, Bounds: rect(16, 16, 32, 32), Center: v(24, 24), Radius: 8}},
}

func (g *edgeGrid) Partial(cx, cy int) bool { return edgeCells[image.Pt(cx, cy)] != nil }
func (g *edgeGrid) Shapes(cx, cy int) []TileShape {
	return edgeCells[image.Pt(cx, cy)]
}

func TestRaycastBetweenTiles(t *testing.T) {
	block := newTestGrid(image.Pt(0, 2), image.Pt(1, 2), image.Pt(0, 3), image.Pt(1, 3)) // (0,32)-(32,64)
	left, right := newTestGrid(image.Pt(0, 2), image.Pt(0, 3)), newTestGrid(image.Pt(1, 3))
	shifted := offsetGrid{newTestGrid(image.Pt(0, 0)), v(16, 40)} // (16,40)-(32,56)
	stairs := newTestGrid(image.Pt(0, 2), image.Pt(1, 3))
	slopes := &edgeGrid{*newTestGrid(image.Pt(0, 0), image.Pt(1, 0), image.Pt(0, 1), image.Pt(1, 1))}
	up, down, west, east := v(0, -1), v(0, 1), v(-1, 0), v(1, 0)
	tests := []struct {
		name     string
		grids    []TileGrid
		from, to gfx.Vec2
		ok       bool
		want     RayHit
	}{
		{"down", []TileGrid{block}, v(16, 0), v(16, 64), true, RayHit{Tiles: block, Cell: image.Pt(1, 2), Point: v(16, 32), Normal: up, Fraction: 0.5}},
		{"up", []TileGrid{block}, v(16, 128), v(16, 0), true, RayHit{Tiles: block, Cell: image.Pt(1, 3), Point: v(16, 64), Normal: down, Fraction: 0.5}},
		{"to the right", []TileGrid{block}, v(-32, 48), v(32, 48), true, RayHit{Tiles: block, Cell: image.Pt(0, 3), Point: v(0, 48), Normal: west, Fraction: 0.5}},
		{"to the left", []TileGrid{block}, v(64, 48), v(0, 48), true, RayHit{Tiles: block, Cell: image.Pt(1, 3), Point: v(32, 48), Normal: east, Fraction: 0.5}},
		{"from inside", []TileGrid{block}, v(16, 40), v(16, 100), true, RayHit{Tiles: block, Cell: image.Pt(1, 2), Point: v(16, 40)}},
		{"too short", []TileGrid{block}, v(16, 0), v(16, 31), false, RayHit{}},
		{"away from the tiles", []TileGrid{block}, v(16, 20), v(16, -100), false, RayHit{}},
		{"along the outer edge", []TileGrid{block}, v(0, 0), v(0, 100), false, RayHit{}},
		{"along the top", []TileGrid{block}, v(-10, 32), v(50, 32), false, RayHit{}},
		{"between stairs", []TileGrid{stairs}, v(16, 0), v(16, 100), false, RayHit{}},
		{"two grids", []TileGrid{left, right}, v(16, 0), v(16, 96), true, RayHit{Tiles: right, Cell: image.Pt(1, 3), Point: v(16, 48), Normal: up, Fraction: 0.5}},
		{"two grids, added the other way", []TileGrid{right, left}, v(16, 0), v(16, 96), true, RayHit{Tiles: right, Cell: image.Pt(1, 3), Point: v(16, 48), Normal: up, Fraction: 0.5}},
		{"a shifted grid", []TileGrid{left, shifted}, v(16, 0), v(16, 80), true, RayHit{Tiles: shifted, Cell: image.Pt(0, 0), Point: v(16, 40), Normal: up, Fraction: 0.5}},
		{"partial cells", []TileGrid{slopes}, v(16, -12), v(16, 36), true, RayHit{Tiles: slopes, Cell: image.Pt(1, 0), Point: v(16, 12), Normal: up, Fraction: 0.5}},
		{"partial cells with a gap", []TileGrid{slopes}, v(16, 48), v(16, 17), false, RayHit{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sp := newWorld(t, Config{}).sys.Space()
			for _, g := range tc.grids {
				sp.AddTiles(g, TileOptions{Category: lWall})
			}
			if got, ok := sp.Raycast(tc.from, tc.to, lWall); ok != tc.ok || got != tc.want {
				t.Errorf("got %+v %v, want %+v %v", got, ok, tc.want, tc.ok)
			}
			if _, ok := sp.Raycast(tc.from, tc.to, lEnemy); ok {
				t.Error("hit tiles of another category")
			}
		})
	}
}

// TestRaycastAcrossFloor sends a ray to every unit of a solid floor, those
// between two tiles included.
func TestRaycastAcrossFloor(t *testing.T) {
	sp := newWorld(t, Config{}).sys.Space()
	sp.AddTiles(floor(4, -5, 5), TileOptions{Category: lWall}) // x in [-80, 96), y in [64, 80)
	for x := float32(-79); x < 96; x++ {
		if h, ok := sp.Raycast(v(x, 0), v(x, 100), lWall); !ok || h.Point != v(x, 64) || h.Normal != v(0, -1) {
			t.Errorf("x %v: got %+v %v", x, h, ok)
		}
	}
}

func TestRaycastBetweenTilesAllocs(t *testing.T) {
	sp := newWorld(t, Config{}).sys.Space()
	sp.AddTiles(floor(4, -5, 5), TileOptions{Category: lWall})
	sp.AddTiles(&edgeGrid{*newTestGrid(image.Pt(0, 0), image.Pt(1, 0))}, TileOptions{Category: lWall})
	ray := func() { sp.Raycast(v(16, -12), v(16, 100), lWall) }
	ray()
	if a := testing.AllocsPerRun(50, ray); a != 0 {
		t.Errorf("allocs = %v, want 0", a)
	}
}
