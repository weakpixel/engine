package worldfile

import (
	"bytes"
	"encoding/json"
	"strconv"
)

// Map layer kinds.
const (
	KindTiles = "tiles"
	KindImage = "image"
)

// Room is one decoded room.
type Room struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	// Position is the room's top-left corner in world pixels.
	Position  Vec        `json:"position"`
	Size      Vec        `json:"size"`
	MapLayers []MapLayer `json:"mapLayers"`
	Objects   []Object   `json:"objects"`
}

// MapLayer is a tile or image layer of a room.
type MapLayer struct {
	// Kind is [KindTiles] or [KindImage].
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	// Layer is the world layer id the layer draws in; "" makes it data only
	// (never spawned or drawn).
	Layer string `json:"layer,omitempty"`
	// Sublayer is the offset in the band, in [0, Sublayers).
	Sublayer int `json:"sublayer,omitempty"`
	Offset   Vec `json:"offset"`
	// Opacity, Parallax and Visible are nil when absent; read them with
	// [MapLayer.OpacityOr1], [MapLayer.ParallaxOr1] and [MapLayer.IsVisible].
	Opacity  *float64 `json:"opacity,omitempty"`
	Parallax *Vec     `json:"parallax,omitempty"`
	Visible  *bool    `json:"visible,omitempty"`
	// Tint is "#rrggbb[aa]" or "" for none; read it with [ParseColor].
	Tint         string     `json:"tint,omitempty"`
	Shader       string     `json:"shader,omitempty"`
	ShaderParams [4]float32 `json:"shaderParams"`

	// Tile layers.
	Tileset    string `json:"tileset,omitempty"`
	CellOrigin Point  `json:"cellOrigin"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
	// Tiles holds Width*Height cells, row by row.
	Tiles []Tile `json:"tiles,omitempty"`
	// CollisionLayer names a collision layer (collision.NameLayers).
	CollisionLayer string `json:"collisionLayer,omitempty"`

	// Image layers.
	Image   string `json:"image,omitempty"`
	RepeatX bool   `json:"repeatX,omitempty"`
	RepeatY bool   `json:"repeatY,omitempty"`
}

// OpacityOr1 returns the opacity, 1 when absent.
func (l *MapLayer) OpacityOr1() float64 {
	if l.Opacity == nil {
		return 1
	}
	return *l.Opacity
}

// ParallaxOr1 returns the parallax factor, (1, 1) when absent.
func (l *MapLayer) ParallaxOr1() Vec {
	if l.Parallax == nil {
		return Vec{X: 1, Y: 1}
	}
	return *l.Parallax
}

// IsVisible returns the visibility, true when absent.
func (l *MapLayer) IsVisible() bool { return l.Visible == nil || *l.Visible }

// Flip is a set of tile flips.
type Flip uint8

// Flip bits, applied like Tiled's: diagonal first, then horizontal and
// vertical.
const (
	FlipHorizontal Flip = 1 << iota
	FlipVertical
	FlipDiagonal
)

var flipNames = [...]string{"horizontal", "vertical", "diagonal"}

// Tile is one cell of a tile layer: null (Empty), a zero-based tile id of
// the layer's tileset, or {"id": n, "flip": [...]}.
type Tile struct {
	ID    int
	Flip  Flip
	Empty bool
	// bad is why the entry is invalid, "" if it is valid. Decoding never
	// fails on a cell, so that Validate can name its index.
	bad string
}

// MarshalJSON writes the shortest form of the cell.
func (t Tile) MarshalJSON() ([]byte, error) {
	if t.Empty {
		return []byte("null"), nil
	}
	if t.Flip == 0 {
		return strconv.AppendInt(nil, int64(t.ID), 10), nil
	}
	b := append([]byte(`{"id":`), strconv.Itoa(t.ID)...)
	b = append(b, `,"flip":[`...)
	first := true
	for i, n := range flipNames {
		if t.Flip&(1<<i) == 0 {
			continue
		}
		if !first {
			b = append(b, ',')
		}
		first = false
		b = strconv.AppendQuote(b, n)
	}
	return append(b, "]}"...), nil
}

// UnmarshalJSON reads any form of the cell. A malformed cell is recorded and
// reported by validation with its index, not returned as an error.
func (t *Tile) UnmarshalJSON(data []byte) error {
	*t = Tile{}
	data = bytes.TrimSpace(data)
	switch {
	case string(data) == "null":
		t.Empty = true
	case len(data) > 0 && data[0] == '{':
		var o struct {
			ID   *int     `json:"id"`
			Flip []string `json:"flip"`
		}
		if err := json.Unmarshal(data, &o); err != nil {
			t.bad = "not a tile: " + err.Error()
			return nil
		}
		if o.ID == nil {
			t.bad = "missing id"
			return nil
		}
		t.ID = *o.ID
		for _, n := range o.Flip {
			f, ok := parseFlip(n)
			if !ok {
				t.bad = "unknown flip " + strconv.Quote(n)
				return nil
			}
			t.Flip |= f
		}
	default:
		id, err := strconv.Atoi(string(data))
		if err != nil {
			t.bad = "not a tile id: " + string(data)
			return nil
		}
		t.ID = id
	}
	if !t.Empty && t.ID < 0 {
		t.bad = "negative tile id " + strconv.Itoa(t.ID)
	}
	return nil
}

func parseFlip(name string) (Flip, bool) {
	for i, n := range flipNames {
		if n == name {
			return 1 << i, true
		}
	}
	return 0, false
}

// Object is one object record of a room: a GOD object record plus an
// optional draw layer.
type Object struct {
	ID string
	// Layer is the world layer id the object draws in, "" for none.
	Layer string
	// Prefab is the record's prefab key, "" for none.
	Prefab string
	// Record is the GOD object record without "layer", ready for god.
	Record json.RawMessage

	bad string
}

// UnmarshalJSON reads the record and strips "layer" from it.
func (o *Object) UnmarshalJSON(data []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	*o = Object{}
	fields := [...]struct {
		key string
		dst *string
	}{{"id", &o.ID}, {"layer", &o.Layer}, {"prefab", &o.Prefab}}
	for _, f := range fields {
		raw, ok := m[f.key]
		if !ok {
			continue
		}
		if err := json.Unmarshal(raw, f.dst); err != nil && o.bad == "" {
			o.bad = f.key + ": not a string"
		}
	}
	delete(m, "layer")
	rec, err := json.Marshal(m)
	if err != nil {
		return err
	}
	o.Record = rec
	return nil
}

// Document returns the room's objects as a GOD document,
// {"objects": [...]}, with every "layer" stripped. Object i of the document
// is r.Objects[i].
func (r *Room) Document() []byte {
	b := []byte(`{"objects":[`)
	for i, o := range r.Objects {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, o.Record...)
	}
	return append(b, "]}"...)
}
