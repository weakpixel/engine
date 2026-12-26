package worldfile

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestOffTiles(t *testing.T) {
	file := func(kind, editor string, rooms ...RoomRef) *File {
		return &File{TileSize: Point{X: 16, Y: 8}, Layers: []Layer{{ID: "l", Kind: kind}}, Rooms: rooms, Editor: json.RawMessage(editor)}
	}
	on := RoomRef{ID: "a", Position: Vec{X: -32, Y: 8}, Size: Vec{X: 160, Y: 80}}
	off := RoomRef{ID: "b", Position: Vec{X: -24, Y: 8}, Size: Vec{X: 160, Y: 81}}
	tests := []struct {
		name string
		f    *File
		want []string
	}{
		{"on the grid", file(KindTiles, "", on), nil},
		{"off the grid", file(KindTiles, "", on, off), []string{
			"rooms[b].position: -24, 8 is not whole tiles of 16x8", "rooms[b].size: 160, 81 is not whole tiles of 16x8"}},
		{"no tile layer", file(KindObjects, "", off), nil},
		{"world grid", file(KindTiles, `{"worldGrid":{"cellSize":{"x":24,"y":8},"origin":{"x":0,"y":4}}}`, on), []string{
			"editor.worldGrid.cellSize: 24, 8 is not whole tiles of 16x8", "editor.worldGrid.origin: 0, 4 is not whole tiles of 16x8"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, err := range tt.f.OffTiles() {
				got = append(got, err.Error())
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("OffTiles = %q, want %q", got, tt.want)
			}
		})
	}
}
