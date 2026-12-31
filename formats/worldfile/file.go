package worldfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"hash/maphash"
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
	// MaxLayers is the most layers a world may have.
	MaxLayers = 100
	// Sublayers is the number of render layers in one layer's band; a
	// sublayer offset is in [0, Sublayers).
	Sublayers = 100
)

// File is a decoded world document. Rooms hold their raw JSON; decode one
// with [File.Room].
type File struct {
	Format      string `json:"format"`
	Version     int    `json:"version"`
	Name        string `json:"name,omitempty"`
	DefaultRoom string `json:"defaultRoom"`
	TileSize    Point  `json:"tileSize"`
	// Camera is the camera block every room inherits; nil for none.
	Camera *Camera `json:"camera,omitempty"`
	// Borders is one of [Borders], the default every room
	// inherits; "" is closed. Read a room's with [File.BordersOf].
	Borders string `json:"borders,omitempty"`
	// Script is the import path of the script library that builds what is in
	// the world ("caves/lib/setup"), "" for none: its Enter runs when the
	// world is entered, its Leave when it is left.
	Script string `json:"script,omitempty"`
	// Props are the world's custom properties, which every room inherits.
	Props    Props     `json:"props,omitempty"`
	Layers   []Layer   `json:"layers"`
	Tilesets []Tileset `json:"tilesets"`
	// Editor is data only editors read (world grid, default layer, snap
	// grids). The runtime never decodes it.
	Editor json.RawMessage `json:"editor,omitempty"`
	Rooms  []RoomRef       `json:"rooms"`

	digest uint64
}

// digestSeed seeds the digests, which only this process compares.
var digestSeed = maphash.MakeSeed()

// Digest identifies the text the File was decoded from: two Files of one
// process with the same digest come from the same bytes (up to a hash
// collision). It tells whether an asset that reloads in the background was
// built from a given text yet. It changes from run to run, and is 0 for a
// File that [Decode] did not make.
func (f *File) Digest() uint64 { return f.digest }

// Layer kinds: what a layer holds in every room.
const (
	// KindTiles layers hold cells of the layer's tilesets.
	KindTiles = "tiles"
	// KindImage layers hold one picture.
	KindImage = "image"
	// KindObjects layers hold the objects whose record names the layer.
	KindObjects = "objects"
)

// Kinds are the valid values of [Layer.Kind].
var Kinds = []string{KindTiles, KindImage, KindObjects}

// Layer is one layer of a world, defined once for every room: its kind and
// settings. Rooms only fill it ([Room.Layers] for tiles and images, the
// objects' "layer" for objects). Layers are listed back to front; layer i
// owns the render layers [i*Sublayers, i*Sublayers+Sublayers-1], its band.
type Layer struct {
	ID string `json:"id"`
	// Kind is one of [Kinds]. It never changes: delete and add instead.
	Kind string `json:"kind"`
	Name string `json:"name,omitempty"`
	// Props are the layer's custom properties, the same in every room.
	Props Props `json:"props,omitempty"`
	// Effect is a layer group over the band, nil for none; any kind.
	Effect *Effect `json:"effect,omitempty"`
	// EffectFrom is the id of the lowest layer that the effect covers: that
	// one, this one and all between them are drawn as one picture. "" is this
	// layer alone. It counts for the effects of rooms too, and a layer it
	// covers has no effect of its own. Read it with [File.EffectRange].
	EffectFrom string `json:"effectFrom,omitempty"`

	// YSort sorts the band's sprites by Y. Objects layers only.
	YSort bool `json:"ySort,omitempty"`
	// Screen fixes what is placed on the layer to the screen: it gets
	// gfx.ScreenSpace. Objects layers only.
	Screen bool `json:"screen,omitempty"`

	// Visible is whether the game draws the layer when a world installs;
	// nil (absent) is true. Any kind; read it with [Layer.IsVisible]. Game
	// code can change it at run time (game.Engine.SetWorldLayerVisible).
	Visible *bool `json:"visible,omitempty"`

	// Draw options of tile and image layers, as in tilemaps.md. Opacity
	// and Parallax are nil when absent; read them with [Layer.OpacityOr1]
	// and [Layer.ParallaxOr1].
	Offset   Vec      `json:"offset,omitzero"`
	Opacity  *float64 `json:"opacity,omitempty"`
	Parallax *Vec     `json:"parallax,omitempty"`
	// Tint is "#rrggbb[aa]" or "" for none; read it with [ParseColor].
	Tint         string     `json:"tint,omitempty"`
	Shader       string     `json:"shader,omitempty"`
	ShaderParams [4]float32 `json:"shaderParams,omitzero"`

	// Tilesets are the world tileset ids a tile layer's cells use, at least
	// one. A cell without a set is a tile of the first. Tile layers only.
	Tilesets []string `json:"tilesets,omitempty"`
	// Chunked is whether the layer's cells draw in pre-rendered chunks; nil
	// (absent) is true. Tile layers only; read it with [Layer.IsChunked].
	Chunked *bool `json:"chunked,omitempty"`
	// CollisionCategory names a collision category (collision.NameCategories). Tile
	// layers only.
	CollisionCategory string `json:"collisionCategory,omitempty"`
	// OneWay makes the solid tiles block from one side only, one of
	// [OneWays]: the blocking face, so "up" is a platform one jumps through
	// from below. "" blocks from every side. It needs a CollisionCategory.
	OneWay string `json:"oneWay,omitempty"`
	// DataOnly keeps a tile layer in each room's Map (queries, collision)
	// but never spawns or draws it. Tile layers only.
	DataOnly bool `json:"dataOnly,omitempty"`

	// Image is the picture (a sprite key) of rooms that set none; "" for
	// none. Image layers only, as are RepeatX, RepeatY and Scroll.
	Image   string `json:"image,omitempty"`
	RepeatX bool   `json:"repeatX,omitempty"`
	RepeatY bool   `json:"repeatY,omitempty"`
	// Scroll moves the picture by itself, in pixels per second; the picture
	// repeats along an axis it scrolls on.
	Scroll Vec `json:"scroll,omitzero"`
}

// OneWays are the values of [Layer.OneWay], "up" first: the face of a tile
// that blocks (collision.OneWay).
var OneWays = []string{"up", "down", "left", "right"}

// InMap reports whether the layer is part of each room's map: tile and
// image layers are, objects layers are not.
func (l *Layer) InMap() bool { return l.Kind == KindTiles || l.Kind == KindImage }

// OpacityOr1 returns the opacity, 1 when absent.
func (l *Layer) OpacityOr1() float64 {
	if l.Opacity == nil {
		return 1
	}
	return *l.Opacity
}

// ParallaxOr1 returns the parallax factor, (1, 1) when absent.
func (l *Layer) ParallaxOr1() Vec {
	if l.Parallax == nil {
		return Vec{X: 1, Y: 1}
	}
	return *l.Parallax
}

// IsVisible returns the visibility, true when absent.
func (l *Layer) IsVisible() bool { return l.Visible == nil || *l.Visible }

// IsChunked reports whether the layer draws in pre-rendered chunks: a tile
// layer does unless it says no, the other kinds never do.
func (l *Layer) IsChunked() bool {
	return l.Kind == KindTiles && (l.Chunked == nil || *l.Chunked)
}

// TilesetOf returns the tileset id of the cell t of the tile layer: its set,
// or the layer's first tileset when it names none.
func (l *Layer) TilesetOf(t Tile) string {
	if t.Set != "" || len(l.Tilesets) == 0 {
		return t.Set
	}
	return l.Tilesets[0]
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
	// Glow is nil for none.
	Glow *Glow `json:"glow,omitempty"`
}

// BlendNames are the valid values of [Effect.Blend], in the order of the
// renderer's blend modes.
var BlendNames = []string{"normal", "additive", "multiply", "screen", "subtract", "lighten", "erase"}

// Tileset names an external tileset of the world.
type Tileset struct {
	ID string `json:"id"`
	// Source is the asset key of a .tsj or .tsx tileset.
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
	// Borders is the room's own setting, "" for the world's
	// ([File.BordersOf]).
	Borders string
	// Effects are the room's [Room.Effects], not checked: a world needs their
	// shaders before the room loads.
	Effects map[string]RoomEffect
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
		Borders  string `json:"borders"`

		Effects map[string]RoomEffect `json:"effects"`
	}
	if err := json.Unmarshal(data, &h); err != nil {
		return err
	}
	*r = RoomRef{ID: h.ID, Name: h.Name, Position: h.Position, Size: h.Size, Borders: h.Borders, Effects: h.Effects, Raw: data}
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
	f.digest = maphash.Bytes(digestSeed, data)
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

// Layer returns the layer id, and false if the world has no such layer.
func (f *File) Layer(id string) (*Layer, bool) {
	i, ok := f.LayerIndex(id)
	if !ok {
		return nil, false
	}
	return &f.Layers[i], true
}

// MapLayers returns the world's tile and image layers in draw order: the
// layers of every room's Map, whose Layers[i] is the i-th of them.
func (f *File) MapLayers() []*Layer {
	var out []*Layer
	for i := range f.Layers {
		if f.Layers[i].InMap() {
			out = append(out, &f.Layers[i])
		}
	}
	return out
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
