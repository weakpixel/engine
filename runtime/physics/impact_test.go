package physics

import (
	"image"
	"testing"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/collision"
)

func TestOf(t *testing.T) {
	w := ecs.NewWorld()
	collision.NewSystem(w, collision.Config{})
	if Of(w) != nil {
		t.Error("Of a World with only a collision system is not nil")
	}
	if tw := newWorld(t, platformer); Of(tw.w) != tw.sys {
		t.Error("Of is not the World's system")
	}
}

// TestImpactPerSide: one Impact for each side of a body that a tile grid
// starts to touch, and none for the seams between its cells.
func TestImpactPerSide(t *testing.T) {
	floor := func() *grid { return newGrid().row(10, -4, 20) }
	withWall := func() *grid {
		g := floor()
		for y := range 10 {
			g.solid[image.Pt(3, y)] = true
		}
		return g
	}
	tests := []struct {
		name string
		grid *grid
		pos  gfx.Vec2
		runX float32 // speed the body keeps along X
		want []gfx.Vec2
	}{
		{"landing beside a wall", withWall(), v(30, 0), 60, []gfx.Vec2{v(-1, 0), v(0, -1)}},
		{"running into a wall", withWall(), v(0, 151), 60, []gfx.Vec2{v(0, -1), v(-1, 0)}},
		{"sliding over seams", floor(), v(0, 151), 60, []gfx.Vec2{v(0, -1)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := platformer
			cfg.DefaultMaterial = &Material{}
			tw := newWorld(t, cfg)
			r := system.NewEventReader[Impact](tw.w)
			tw.sys.Space().AddTiles(tt.grid, collision.TileOptions{Category: lWall})
			b := tw.box(tt.pos, 8, 8)
			var got []Impact
			for range 90 {
				tw.vel(b).X = tt.runX
				tw.step(1)
				for ev := range r.Read() {
					got = append(got, ev)
				}
			}
			if len(got) != len(tt.want) {
				t.Fatalf("impacts %+v, want normals %v", got, tt.want)
			}
			for i, ev := range got {
				if ev.Normal != tt.want[i] {
					t.Errorf("impact %d has normal %v, want %v", i, ev.Normal, tt.want[i])
				}
			}
			if tt.name == "landing beside a wall" && !near(got[1].Speed, 555, 20) {
				t.Errorf("landing speed %v, want ~555", got[1].Speed)
			}
		})
	}
}
