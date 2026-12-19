package worldfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
)

const (
	// Format is the value of the document's "format" field.
	Format = "weakpixel.world"
	// Version is the only document version this package reads. It stays 0
	// and changes without compatibility code until the first release.
	Version = 0
	// Suffix is the file name suffix of a world document.
	Suffix = ".world.json"
	// MaxLayers is the most draw layers a world may have.
	MaxLayers = 100
	// Sublayers is the number of render layers in one layer's band; a
	// sublayer offset is in [0, Sublayers).
	Sublayers = 100
)

// File is a decoded world document. Rooms hold their raw JSON; decode one
// with [File.Room].
type File struct {
	Format      string    `json:"format"`
	Version     int       `json:"version"`
	Name        string    `json:"name,omitempty"`
	DefaultRoom string    `json:"defaultRoom"`
	TileSize    Point     `json:"tileSize"`
	Layers      []Layer   `json:"layers"`
	Tilesets    []Tileset `json:"tilesets"`
	// Editor is data only editors read (world grid, default layer, snap
	// grids). The runtime never decodes it.
	Editor json.RawMessage `json:"editor,omitempty"`
	Rooms  []RoomRef       `json:"rooms"`
}

// Layer is one draw layer of a world. Layers are listed back to front; layer
// i owns the render layers [i*Sublayers, i*Sublayers+Sublayers-1].
type Layer struct {
	ID     string  `json:"id"`
	Name   string  `json:"name,omitempty"`
	YSort  bool    `json:"ySort,omitempty"`
	Effect *Effect `json:"effect,omitempty"`
}

// Effect is a layer group over a whole band.
type Effect struct {
	// Shader is the asset key of a Kage shader, "" for none.
	Shader string     `json:"shader,omitempty"`
	Params [4]float32 `json:"params"`
	// Blend is one of [BlendNames]; "" is "normal".
	Blend string `json:"blend,omitempty"`
	// Clear is the color the group image is cleared to ("#rrggbb[aa]"),
	// "" for transparent. Read it with [ParseColor].
	Clear       string `json:"clear,omitempty"`
	SampleBelow bool   `json:"sampleBelow,omitempty"`
}

// BlendNames are the valid values of [Effect.Blend], in the order of the
// renderer's blend modes.
var BlendNames = []string{"normal", "additive", "multiply", "screen", "subtract", "lighten", "erase"}

// Tileset names an external tileset of the world.
type Tileset struct {
	ID string `json:"id"`
	// Source is the asset key of a .tsj tileset.
	Source string `json:"source"`
}

// Point is an integer point or size.
type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// Vec is a point, size or factor in pixels.
type Vec struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// RoomRef is a room as [Decode] keeps it: its header and its raw JSON.
type RoomRef struct {
	ID       string
	Name     string
	Position Vec
	Size     Vec
	// Raw is the room's whole JSON object. It shares memory with the data
	// given to Decode.
	Raw json.RawMessage
}

// UnmarshalJSON keeps the raw room and decodes only its header.
func (r *RoomRef) UnmarshalJSON(data []byte) error {
	var h struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Position Vec    `json:"position"`
		Size     Vec    `json:"size"`
	}
	if err := json.Unmarshal(data, &h); err != nil {
		return err
	}
	*r = RoomRef{ID: h.ID, Name: h.Name, Position: h.Position, Size: h.Size, Raw: data}
	return nil
}

// Decode reads a world document and checks everything but the contents of
// its rooms: format and version, tile size, layers, tilesets, room ids and
// the default room. Rooms stay raw; [File.Room] decodes one. On an error
// the File is nil.
func Decode(data []byte) (*File, error) {
	var f File
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("worldfile: %w", err)
	}
	if dec.More() {
		return nil, errors.New("worldfile: data after the document")
	}
	if err := f.check(); err != nil {
		return nil, err
	}
	return &f, nil
}

// DecodeRoom decodes the world and its room id ("" is the default room).
func DecodeRoom(data []byte, id string) (*File, *Room, error) {
	f, err := Decode(data)
	if err != nil {
		return nil, nil, err
	}
	r, err := f.Room(id)
	if err != nil {
		return nil, nil, err
	}
	return f, r, nil
}

// Validate checks a whole document, every room included, and returns all
// problems joined.
func Validate(data []byte) error {
	f, err := Decode(data)
	if err != nil {
		return err
	}
	var errs []error
	for _, ref := range f.Rooms {
		if _, err := f.decodeRoom(ref); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// LayerIndex returns the index of the layer id, and false if the world has
// no such layer. It scans the layers.
func (f *File) LayerIndex(id string) (int, bool) {
	for i, l := range f.Layers {
		if l.ID == id {
			return i, true
		}
	}
	return 0, false
}

// TilesetIndex returns the index of the tileset id, and false if the world
// has no such tileset.
func (f *File) TilesetIndex(id string) (int, bool) {
	for i, t := range f.Tilesets {
		if t.ID == id {
			return i, true
		}
	}
	return 0, false
}

// RoomRef returns the room id ("" is the default room), and false if the
// world has no such room.
func (f *File) RoomRef(id string) (*RoomRef, bool) {
	if id == "" {
		id = f.DefaultRoom
	}
	for i := range f.Rooms {
		if f.Rooms[i].ID == id {
			return &f.Rooms[i], true
		}
	}
	return nil, false
}

// Room decodes and checks the room id ("" is the default room). Every
// problem of the room is returned, joined.
func (f *File) Room(id string) (*Room, error) {
	ref, ok := f.RoomRef(id)
	if !ok {
		if id == "" {
			id = f.DefaultRoom
		}
		return nil, fmt.Errorf("rooms: unknown room %q", id)
	}
	return f.decodeRoom(*ref)
}

func (f *File) decodeRoom(ref RoomRef) (*Room, error) {
	var r Room
	if err := json.Unmarshal(ref.Raw, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", roomPath(ref.ID, 0), err)
	}
	if err := f.checkRoom(&r); err != nil {
		return nil, err
	}
	return &r, nil
}

// DepPath returns key, an asset key relative to the asset root (how a world
// document names tilesets, images and shaders), as a path relative to the
// folder of worldKey: what an asset loader of the world passes to
// asset.Dep, which resolves against the loading file's folder.
func DepPath(worldKey, key string) string {
	dir := path.Dir(worldKey)
	if dir == "." {
		return key
	}
	return strings.Repeat("../", strings.Count(dir, "/")+1) + key
}
