package tilemap

import (
	"math"
	"slices"
	"testing"

	"github.com/weakpixel/engine/collision"
	"github.com/weakpixel/engine/gfx"
)

func shapeFiles() string {
	return `{"orientation":"orthogonal","width":3,"height":2,"tilewidth":16,"tileheight":16,
		"tilesets":[{"firstgid":1,"source":"s.tsj"}],
		"layers":[{"type":"tilelayer","name":"a","width":3,"height":2,"data":[1,0,0, 2147483650,3,4]}]}`
}

func TestCollisionGridShapes(t *testing.T) {
	files := collisionFiles(t, shapeFiles())
	// gid 1: lower-right triangle; 2: the same flipped horizontally;
	// 3: a circle; 4: a concave L;
	files["s.tsj"] = textFile(`{"name":"s","image":"c.png","tilewidth":16,"tileheight":16,"columns":2,"tilecount":4,"tiles":[
		{"id":0,"objectgroup":{"objects":[{"id":1,"x":0,"y":0,"polygon":[{"x":0,"y":16},{"x":16,"y":16},{"x":16,"y":0}]}]}},
		{"id":1,"objectgroup":{"objects":[{"id":1,"x":0,"y":0,"polygon":[{"x":0,"y":16},{"x":16,"y":16},{"x":16,"y":0}]}]}},
		{"id":2,"objectgroup":{"objects":[{"id":1,"x":4,"y":4,"width":8,"height":8,"ellipse":true}]}},
		{"id":3,"objectgroup":{"objects":[{"id":1,"x":0,"y":0,"polygon":[{"x":0,"y":0},{"x":16,"y":0},{"x":16,"y":6},{"x":6,"y":6},{"x":6,"y":16},{"x":0,"y":16}]}]}}]}`)
	m := loadTestMap(t, files)

	off := gfx.Vec2{X: 100, Y: -40}
	g := NewCollisionGridAt(off, m)
	if g.Partial(2, 0) || len(g.Shapes(2, 0)) != 0 {
		t.Error("an empty cell has shapes")
	}
	pts := func(cx, cy int) []gfx.Vec2 {
		if !g.Partial(cx, cy) {
			t.Fatalf("cell (%d,%d) is not partial", cx, cy)
		}
		s := g.Shapes(cx, cy)
		if len(s) != 1 || s[0].Kind != collision.TileShapePolygon {
			t.Fatalf("cell (%d,%d) shapes %+v", cx, cy, s)
		}
		return s[0].Points
	}
	// Triangle at cell (0,0): corners (0,16) (16,16) (16,0) in the cell.
	want := []gfx.Vec2{{X: 0, Y: 16}, {X: 16, Y: 16}, {X: 16, Y: 0}}
	sameCorners(t, "triangle", pts(0, 0), want, off)
	// Flipped horizontally in cell (0,1): the lower-left triangle.
	want = []gfx.Vec2{{X: 16, Y: 16 + 16}, {X: 0, Y: 16 + 16}, {X: 0, Y: 16}}
	sameCorners(t, "flipped triangle", pts(0, 1), want, off)
	// The circle: center of cell (1,1).
	if s := g.Shapes(1, 1); len(s) != 1 || s[0].Kind != collision.TileShapeCircle ||
		s[0].Center != (gfx.Vec2{X: 24, Y: 24}).Add(off) || s[0].Radius != 4 {
		t.Errorf("circle shapes %+v", s)
	}
	// The concave L splits into convex parts that all stay inside the L.
	parts := g.Shapes(2, 1)
	if len(parts) < 2 {
		t.Fatalf("L has %d parts, want at least 2", len(parts))
	}
	var area float64
	for _, p := range parts {
		area += math.Abs(float64(polyArea(p.Points)))
	}
	if want := 16*6 + 6*10; math.Abs(area-float64(want)) > 1e-3 {
		t.Errorf("L parts cover %v, want %d", area, want)
	}
	// Moving the grid moves the shapes.
	g.SetWorldOrigin(gfx.Vec2{})
	if p := g.Shapes(1, 1)[0].Center; p != (gfx.Vec2{X: 24, Y: 24}) {
		t.Errorf("circle after SetWorldOrigin at %v", p)
	}
}

// sameCorners checks the corners of got, whatever their order and winding.
func sameCorners(t *testing.T, name string, got, want []gfx.Vec2, off gfx.Vec2) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s: %d corners, want %d", name, len(got), len(want))
		return
	}
	for _, w := range want {
		if !slices.Contains(got, w.Add(off)) {
			t.Errorf("%s: corner %v missing in %v", name, w.Add(off), got)
		}
	}
}

func polyArea(p []gfx.Vec2) float32 {
	var a float32
	for i, q := range p {
		r := p[(i+1)%len(p)]
		a += q.X*r.Y - r.X*q.Y
	}
	return a / 2
}

func TestConvexParts(t *testing.T) {
	sq := []vec2f{{0, 0}, {4, 0}, {4, 4}, {0, 4}}
	if got := convexParts(sq); len(got) != 1 {
		t.Errorf("square: %d parts", len(got))
	}
	if got := convexParts([]vec2f{{0, 0}, {4, 0}, {8, 0}}); got != nil {
		t.Errorf("flat polygon: %v", got)
	}
	// A bow tie is not simple.
	if got := convexParts([]vec2f{{0, 0}, {4, 4}, {4, 0}, {0, 4}}); got != nil {
		t.Errorf("bow tie: %v", got)
	}
	// A comb with three teeth splits into several parts.
	comb := []vec2f{{0, 0}, {9, 0}, {9, 6}, {7, 6}, {7, 2}, {5, 2}, {5, 6}, {3, 6}, {3, 2}, {2, 2}, {2, 6}, {0, 6}}
	got := convexParts(comb)
	if len(got) < 2 {
		t.Fatalf("comb: %d parts", len(got))
	}
	var area float64
	for _, p := range got {
		if !isConvex(p) {
			t.Errorf("part %v is not convex", p)
		}
		var a float64
		for i, q := range p {
			r := p[(i+1)%len(p)]
			a += q.x*r.y - r.x*q.y
		}
		area += a / 2
	}
	if want := 9*2 + 3*8; math.Abs(area-float64(want)) > 1e-9 {
		t.Errorf("comb parts cover %v, want %d", area, want)
	}
}
