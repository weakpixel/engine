package worldfile

import (
	"encoding/json"
	"fmt"
)

// New room size of [New], in tiles.
const (
	NewRoomWidth  = 20
	NewRoomHeight = 12
)

// New returns the text of a new world named name (no "name" when empty)
// with tiles of tileSize pixels: one layer "main", no tilesets, and one room
// "start" of [NewRoomWidth] by [NewRoomHeight] tiles at the origin, which is
// the default room. The text is indented with two spaces and passes
// [Validate] for a positive tileSize. Hosts write it for "New World".
func New(name string, tileSize Point) []byte {
	type room struct {
		ID        string     `json:"id"`
		Position  Vec        `json:"position"`
		Size      Vec        `json:"size"`
		MapLayers []struct{} `json:"mapLayers"`
		Objects   []struct{} `json:"objects"`
	}
	doc := struct {
		Format      string    `json:"format"`
		Version     int       `json:"version"`
		Name        string    `json:"name,omitempty"`
		DefaultRoom string    `json:"defaultRoom"`
		TileSize    Point     `json:"tileSize"`
		Layers      []Layer   `json:"layers"`
		Tilesets    []Tileset `json:"tilesets"`
		Rooms       []room    `json:"rooms"`
	}{
		Format: Format, Name: name, DefaultRoom: "start", TileSize: tileSize,
		Layers:   []Layer{{ID: "main"}},
		Tilesets: []Tileset{},
		Rooms: []room{{
			ID:        "start",
			Size:      Vec{X: float64(NewRoomWidth * tileSize.X), Y: float64(NewRoomHeight * tileSize.Y)},
			MapLayers: []struct{}{}, Objects: []struct{}{},
		}},
	}
	text, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		panic(fmt.Sprintf("worldfile: New: %v", err)) // only plain values: cannot fail
	}
	return append(text, '\n')
}
