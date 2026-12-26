package tiled

import (
	"strings"
	"testing"
)

func TestFitsCell(t *testing.T) {
	collection := func(sizes ...int) *Tileset {
		ts := &Tileset{}
		for i, s := range sizes {
			ts.Tiles = append(ts.Tiles, Tile{ID: i, Image: "a.png", ImageWidth: s, ImageHeight: s})
		}
		return ts
	}
	tests := []struct {
		name string
		ts   *Tileset
		want string // "" when it fits
	}{
		{"exact", &Tileset{Image: "a.png", TileWidth: 16, TileHeight: 16}, ""},
		{"larger", &Tileset{Image: "a.png", TileWidth: 32, TileHeight: 32}, "its tiles are 32x32, the world's 16x16"},
		{"only the height differs", &Tileset{Image: "a.png", TileWidth: 16, TileHeight: 24}, "its tiles are 16x24"},
		{"scaled to the cell", &Tileset{Image: "a.png", TileWidth: 32, TileHeight: 32, TileRenderSize: "grid"}, ""},
		{"offset", &Tileset{Image: "a.png", TileWidth: 16, TileHeight: 16, TileOffset: Point{X: 0, Y: 4}}, "tileoffset 0, 4"},
		{"scaled but offset", &Tileset{Image: "a.png", TileWidth: 16, TileHeight: 16, TileRenderSize: "grid", TileOffset: Point{X: 1}}, "tileoffset 1, 0"},
		{"collection", collection(16, 16), ""},
		{"collection with a larger image", collection(16, 48), "its tile 1 is 48x48"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.ts.FitsCell(16, 16)
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
				t.Errorf("FitsCell = %v, want %q", err, tt.want)
			}
		})
	}
}
