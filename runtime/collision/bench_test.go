package collision

import (
	"math/rand/v2"
	"strconv"
	"testing"
	"time"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
)

// BenchmarkSystemRun measures one detection tick with n moving colliders and
// 10k static ones, spread uniformly or clustered in a small area.
func BenchmarkSystemRun(b *testing.B) {
	for _, n := range []int{1000, 10000} {
		for _, layout := range []struct {
			name string
			size float32
		}{{"uniform", 4000}, {"clustered", 800}} {
			b.Run(strconv.Itoa(n)+"/"+layout.name, func(b *testing.B) {
				_, tick := populate(b, n, 10000, layout.size)
				for range 10 {
					tick()
				}
				b.ReportAllocs()
				for b.Loop() {
					tick()
				}
			})
		}
	}
}

func BenchmarkRaycast(b *testing.B) {
	sys, tick := populate(b, 1000, 10000, 4000)
	tick()
	sp := sys.Space()
	b.ReportAllocs()
	for b.Loop() {
		sp.Raycast(v(0, 0), v(4000, 3900), AllCategories)
	}
}

// BenchmarkBullets measures one tick of a bullet-hell scene: 5,000 bullets
// that only detect enemies and walls, 200 enemies that detect bullets and
// 10k statics, spread over 4000x4000 (sparse) or 1000x1000 (dense, where
// many bullets share cells). Bullet pairs share cells but never react.
func BenchmarkBullets(b *testing.B) {
	for _, layout := range []struct {
		name string
		size float32
	}{{"sparse", 4000}, {"dense", 1000}} {
		b.Run(layout.name, func(b *testing.B) { benchBullets(b, layout.size) })
	}
}

func benchBullets(b *testing.B, size float32) {
	w := ecs.NewWorld()
	sys := NewSystem(w, Config{Stay: true})
	var sched system.Schedule
	sched.AddRunner(sys)
	r := rand.New(rand.NewPCG(7, 8))
	pos := func() gfx.Transform { return gfx.Transform{Pos: v(r.Float32()*size, r.Float32()*size)} }
	bullets := make([]ecs.Entity, 5000)
	for i := range bullets {
		bullets[i] = w.NewEntity(pos(), Collider{Size: v(4, 4), Category: lBullet, ReactsTo: CategoriesOf(lEnemy, lWall)})
	}
	for range 200 {
		w.NewEntity(pos(), Collider{Size: v(16, 16), Category: lEnemy, ReactsTo: CategoriesOf(lBullet)})
	}
	for range 10000 {
		w.NewEntity(pos(), Collider{Size: v(16, 16), Category: lWall, Static: true})
	}
	ticks := 0
	tick := func() {
		d := float32(ticks%7) - 3
		for _, e := range bullets {
			ecs.GetComp[gfx.Transform](w, e).Pos.X += d
		}
		sched.Run(w, time.Second/60)
		ticks++
	}
	for range 10 {
		tick()
	}
	b.ReportAllocs()
	for b.Loop() {
		tick()
	}
}

// triGrid is a sliceGrid whose solid cells are all partial: each holds one
// triangle (the lower-right half of the cell).
type triGrid struct {
	*sliceGrid
	shapes []TileShape
}

func newTriGrid(n int) *triGrid {
	g := &sliceGrid{w: n, h: n, solid: make([]bool, n*n)}
	for i := range g.solid {
		g.solid[i] = (i/n+i%n)%3 != 0
	}
	t := &triGrid{sliceGrid: g, shapes: make([]TileShape, n*n)}
	for i := range t.shapes {
		x, y := float32(i%n*16), float32(i/n*16)
		t.shapes[i] = TileShape{Kind: TileShapePolygon, Bounds: rect(x, y, x+16, y+16),
			Points: []gfx.Vec2{v(x, y+16), v(x+16, y+16), v(x+16, y)}}
	}
	return t
}

func (g *triGrid) Partial(cx, cy int) bool { return g.Solid(cx, cy) }
func (g *triGrid) Shapes(cx, cy int) []TileShape {
	return g.shapes[cy*g.w+cx : cy*g.w+cx+1]
}

// BenchmarkTileShapes measures one tick of 1000 moving colliders over a
// 60x60 tile map: solid cells as full boxes against the same cells as exact
// triangles.
func BenchmarkTileShapes(b *testing.B) {
	for _, mode := range []struct {
		name string
		opts TileOptions
	}{{"full", TileOptions{Category: lWall, FullCells: true}}, {"partial", TileOptions{Category: lWall}}} {
		b.Run(mode.name, func(b *testing.B) {
			w := ecs.NewWorld()
			sys := NewSystem(w, Config{})
			var sched system.Schedule
			sched.AddRunner(sys)
			sys.Space().AddTiles(newTriGrid(60), mode.opts)
			r := rand.New(rand.NewPCG(3, 4))
			dyn := make([]ecs.Entity, 1000)
			for i := range dyn {
				c := Collider{Size: v(8, 12), Category: lPlayer, ReactsTo: lWall}
				if i%4 == 0 {
					c.Shape, c.Size = ShapeCircle, v(5, 0)
				}
				dyn[i] = w.NewEntity(gfx.Transform{Pos: v(r.Float32()*960, r.Float32()*960)}, c)
			}
			ticks := 0
			tick := func() {
				d := float32(ticks%7) - 3
				for _, e := range dyn {
					ecs.GetComp[gfx.Transform](w, e).Pos.X += d
				}
				sched.Run(w, time.Second/60)
				ticks++
			}
			for range 10 {
				tick()
			}
			b.ReportAllocs()
			for b.Loop() {
				tick()
			}
		})
	}
}
