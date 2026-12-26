package worldedit

import (
	"strings"
	"testing"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// TestRoomsOnTiles: in a world with a tile layer (testWorld, tiles of 8x8)
// every edit of a room's rectangle and of the world grid keeps whole tiles.
func TestRoomsOnTiles(t *testing.T) {
	type vec = worldfile.Vec
	offGrid := strings.Replace(testWorld, `"id": "b", "position": {"x": 64,`, `"id": "b", "position": {"x": 61,`, 1)
	if offGrid == testWorld {
		t.Fatal("testWorld has no room b at x 64")
	}
	free := `{"format":"weakpixel.world","version":0,"defaultRoom":"b","tileSize":{"x":8,"y":8},"layers":[{"id":"o","kind":"objects"}],
		"rooms":[{"id":"b","position":{"x":64,"y":0},"size":{"x":64,"y":32},"objects":[]}]}`
	tests := []struct {
		name, doc string
		edit      func(doc []byte) ([]byte, error)
		want      string // "" when it is fine
	}{
		{"move", testWorld, func(d []byte) ([]byte, error) { return MoveRoom(d, "b", vec{X: 60}) },
			`the position of room "b" must be whole tiles of 8x8, got 60, 0`},
		{"move without tiles", free, func(d []byte) ([]byte, error) { return MoveRoom(d, "b", vec{X: 60}) }, ""},
		{"create, position", testWorld, func(d []byte) ([]byte, error) { return CreateRoom(d, "n", vec{X: 1}, vec{X: 8, Y: 8}) }, `the position of room "n"`},
		{"create, size", testWorld, func(d []byte) ([]byte, error) { return CreateRoom(d, "n", vec{}, vec{X: 8, Y: 9}) }, `the size of room "n"`},
		{"duplicate", testWorld, func(d []byte) ([]byte, error) { return DuplicateRoom(d, "b", "n", vec{Y: 3}) }, `the position of room "n"`},
		{"resize", testWorld, func(d []byte) ([]byte, error) { return ResizeRoom(d, "b", vec{X: 64}, vec{X: 70, Y: 32}, nil, nil) }, `the size of room "b"`},
		{"resize a room off the grid by whole tiles", offGrid, func(d []byte) ([]byte, error) {
			return ResizeRoom(d, "b", vec{X: 53}, vec{X: 72, Y: 32}, nil, nil)
		}, ""},
		{"resize a room off the grid by part of one", offGrid, func(d []byte) ([]byte, error) {
			return ResizeRoom(d, "b", vec{X: 55}, vec{X: 72, Y: 32}, nil, nil)
		}, `the position of room "b"`},
		{"grid", testWorld, func(d []byte) ([]byte, error) {
			return SetWorldGrid(d, &worldfile.Grid{CellSize: vec{X: 13, Y: 2}})
		}, "cell size must be whole tiles of 8x8, got 13x2: 16x8 fits"},
		{"grid origin", testWorld, func(d []byte) ([]byte, error) {
			return SetWorldGrid(d, &worldfile.Grid{CellSize: vec{X: 16, Y: 8}, Origin: vec{X: 1}})
		}, "origin must be whole tiles of 8x8, got 1, 0"},
		{"grid without tiles", free, func(d []byte) ([]byte, error) {
			return SetWorldGrid(d, &worldfile.Grid{CellSize: vec{X: 13, Y: 2}, Origin: vec{X: 1}})
		}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.edit([]byte(tt.doc))
			if tt.want == "" {
				if err != nil {
					t.Error(err)
				}
				return
			}
			wantErr(t, err, tt.want)
		})
	}
}
