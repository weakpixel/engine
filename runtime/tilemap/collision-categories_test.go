package tilemap

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/weakpixel/engine/gfx"
)

// categoryFiles is a map of 16 px tiles: 0 wall with a full shape, 1 without
// shape or category, 2 hazard without a shape, 3 hazard in its lower half, 4
// says the layer's own category and has no shape, 5 has a bad property.
func categoryFiles(t *testing.T, w int, tiles string) fstest.MapFS {
	hazard := `"properties":[{"name":"collisionCategory","type":"string","value":"hazard"}]`
	return fstest.MapFS{
		mWorld: textFile(oneRoom(w, 1, 16, []string{"c.tsj"}, tilesLayer("a", "c", ""), roomTiles("a", w, 1, tiles))),
		"c.tsj": textFile(`{"name":"c","image":"c.png","tilewidth":16,"tileheight":16,"columns":2,"tilecount":6,"tiles":[
			{"id":0,"objectgroup":{"objects":[{"id":1,"x":0,"y":0,"width":16,"height":16}]}},
			{"id":2,` + hazard + `},
			{"id":3,` + hazard + `,"objectgroup":{"objects":[{"id":1,"x":0,"y":8,"width":16,"height":8}]}},
			{"id":4,` + strings.Replace(hazard, "hazard", "wall", 1) + `},
			{"id":5,` + strings.Replace(hazard, "hazard", "", 1) + `}]}`),
		"c.png": pngFile(t, 32, 48),
	}
}

func TestNewCategoryGrids(t *testing.T) {
	for _, tt := range []struct {
		name, tiles string
		want        string
	}{
		{"only the layer's", "0,1,0,1", "wall:#.#."},
		{"own categories", "0,2,3,1", "wall:#... hazard:.#p."},
		{"flipped", `{"id":3,"flipY":true},0,2,2`, "wall:.#.. hazard:p.##"},
		{"the layer's name on a tile", "0,4,4,1", "wall:###."},
		{"no tile of the layer's", "2,2,1,1", "wall:.... hazard:##.."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := loadTestMap(t, categoryFiles(t, 4, tt.tiles))
			grids, err := NewCategoryGrids(gfx.Vec2{X: 100}, m, &m.Layers[0], "wall")
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, g := range grids {
				got = append(got, g.Category+":"+strings.TrimSpace(gridString(g.Grid)))
				if g.Grid.WorldOrigin().X != 100 {
					t.Errorf("%s: origin %v", g.Category, g.Grid.WorldOrigin())
				}
			}
			if s := strings.Join(got, " "); s != tt.want {
				t.Errorf("grids %q, want %q", s, tt.want)
			}
		})
	}
	m := loadTestMap(t, categoryFiles(t, 2, "0,5"))
	if _, err := NewCategoryGrids(gfx.Vec2{}, m, &m.Layers[0], "wall"); err == nil || !strings.Contains(err.Error(), `tileset "c": tile 5: property collisionCategory: want a name`) {
		t.Errorf("empty name: %v", err)
	}
	if got := gridString(NewCollisionGrid(m)); got != "#.\n" {
		t.Errorf("a grid without categories: %q", got)
	}
}
