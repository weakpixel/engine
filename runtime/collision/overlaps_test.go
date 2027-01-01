package collision

import (
	"testing"

	"github.com/weakpixel/engine/gfx"
)

func TestOverlaps(t *testing.T) {
	tw := newWorld(t, Config{})
	crate := tw.spawn(v(100, 0), box(10, 10, lWall, 0))
	tw.spawn(v(104, 0), box(10, 10, lEnemy, 0))
	sp := tw.sys.Space()
	sp.AddTiles(floor(4, -5, 5), TileOptions{Category: lWall}) // x in [-80, 96), y in [64, 80)
	sp.AddTiles(offsetGrid{floor(0, 0, 0), v(200, 8)}, TileOptions{Category: lPlayer, OneWay: OneWayUp})
	sp.AddTiles(newShapedGrid(), TileOptions{Category: lEnemy})
	tw.step()
	noTiles, noEntities := OverlapOptions{SkipTiles: true}, OverlapOptions{SkipEntities: true}
	onFloor, onCrate := rect(10, 50, 20, 70), rect(95, 2, 103, 8)
	tests := []struct {
		name       string
		r          gfx.Rect
		categories Categories
		opts       OverlapOptions
		want       bool
	}{
		{"floor", onFloor, lWall, OverlapOptions{}, true},
		{"inside one tile", rect(2, 66, 4, 68), lWall, OverlapOptions{}, true},
		{"touching the floor", rect(10, 50, 20, 64), lWall, OverlapOptions{}, false},
		{"floor of another category", onFloor, lEnemy, OverlapOptions{}, false},
		{"floor without tiles", onFloor, lWall, noTiles, false},
		{"floor without entities", onFloor, lWall, noEntities, true},
		{"crate", onCrate, lWall, OverlapOptions{}, true},
		{"crate without tiles", onCrate, lWall, noTiles, true},
		{"crate without entities", onCrate, lWall, noEntities, false},
		{"except the crate", onCrate, lWall, OverlapOptions{Except: crate}, false},
		{"another entity than the exception", rect(95, 2, 106, 8), AllCategories, OverlapOptions{Except: crate}, true},
		{"tiles count with an exception", onFloor, lWall, OverlapOptions{Except: crate}, true},
		{"nothing counts", onFloor, lWall, OverlapOptions{SkipTiles: true, SkipEntities: true}, false},
		{"one-way tile of a shifted grid", rect(205, 20, 206, 30), lPlayer, OverlapOptions{}, true},
		{"above the shifted grid", rect(205, 0, 206, 8), lPlayer, OverlapOptions{}, false},
		{"empty part of a slope", rect(1, 1, 5, 5), lEnemy, OverlapOptions{}, false},
		{"solid part of a slope", rect(10, 10, 12, 12), lEnemy, OverlapOptions{}, true},
		{"beside a disc", rect(16, 0, 20, 4), lEnemy, OverlapOptions{}, false},
		{"empty area", rect(10, 70, 10, 70), lWall, OverlapOptions{}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := sp.Overlaps(tc.r, tc.categories, tc.opts); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestOverlapsAllocs(t *testing.T) {
	tw := newWorld(t, Config{})
	e := tw.spawn(v(0, 0), box(10, 10, lWall, 0))
	sp := tw.sys.Space()
	sp.AddTiles(newShapedGrid(), TileOptions{Category: lWall})
	tw.step()
	check := func() {
		if sp.Overlaps(rect(1, 1, 5, 5), lWall, OverlapOptions{Except: e}) {
			t.Fatal("the area is not free")
		}
	}
	check()
	if a := testing.AllocsPerRun(50, check); a != 0 {
		t.Errorf("allocs = %v, want 0", a)
	}
}
