package worldfile

import (
	"bytes"
	"encoding/json"
	"strconv"
)

// Room is one decoded room.
type Room struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	// Position is the room's top-left corner in world pixels.
	Position Vec `json:"position"`
	Size     Vec `json:"size"`
	// Camera overrides the world's camera block field by field in this
	// room; nil for none.
	Camera *Camera `json:"camera,omitempty"`
	// Borders overrides the world's Borders; "" inherits it.
	Borders string `json:"borders,omitempty"`
	// Props are the room's own custom properties. They go over the world's
	// by name ([Props.Merge]).
	Props Props `json:"props,omitempty"`
	// Layers is the room's content of the world's tile and image layers, by
	// layer id. A layer without an entry is empty in the room (an image
	// layer then shows its own Image). Objects layers have no entry: their
	// content is Objects.
	Layers  map[string]RoomLayer `json:"layers,omitempty"`
	Objects []Object             `json:"objects"`
	// Effects are the room's own effects of the world's layers, by layer id.
	// They show while the room is the active one.
	Effects map[string]RoomEffect `json:"effects,omitempty"`

	// oldFormat is set when the room has "mapLayers", the format before
	// layers were defined on the world.
	oldFormat bool
}

// UnmarshalJSON decodes the room and notes the old format.
func (r *Room) UnmarshalJSON(data []byte) error {
	type plain Room
	var v struct {
		plain
		MapLayers json.RawMessage `json:"mapLayers"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*r = Room(v.plain)
	r.oldFormat = v.MapLayers != nil
	return nil
}

// RoomEffect is a room's own effect of a world layer. It goes over the
// layer's [Effect] field by field, or over an empty one when the world gives
// the layer none: what is absent is the world's.
type RoomEffect struct {
	// Off shows the layer without an effect. No other field may be set then.
	Off bool `json:"off,omitempty"`
	// Shader replaces Effect.Shader; "" is no shader, nil is absent. The
	// world's Params are for the world's shader, so with a Shader here
	// absent Params are zero.
	Shader *string `json:"shader,omitempty"`
	// Params replaces all four of Effect.Params; nil is absent.
	Params *[4]float32 `json:"params,omitempty"`
	// Blend replaces Effect.Blend; "" is absent, so the default is "normal".
	Blend string `json:"blend,omitempty"`
	// Clear replaces Effect.Clear ("#rrggbb[aa]"); "" is absent, so
	// transparent is "#00000000". Read it with [ParseColor].
	Clear string `json:"clear,omitempty"`
	// SampleBelow replaces Effect.SampleBelow; nil is absent.
	SampleBelow *bool `json:"sampleBelow,omitempty"`
	// Glow replaces Effect.Glow; nil is absent, so none is a glow with the
	// Strength 0.
	Glow *Glow `json:"glow,omitempty"`
}

// IsZero reports whether the entry sets nothing.
func (r RoomEffect) IsZero() bool { return r == RoomEffect{} }

// Over returns the effect the room shows of a layer whose effect in the
// world is fx, nil for none. It reports false when the room shows none.
func (r RoomEffect) Over(fx *Effect) (Effect, bool) {
	if r.Off || fx == nil && r.IsZero() {
		return Effect{}, false
	}
	var o Effect
	if fx != nil {
		o = *fx
	}
	if r.Shader != nil {
		o.Shader, o.Params = *r.Shader, [4]float32{}
	}
	if r.Params != nil {
		o.Params = *r.Params
	}
	if r.Blend != "" {
		o.Blend = r.Blend
	}
	if r.Clear != "" {
		o.Clear = r.Clear
	}
	if r.SampleBelow != nil {
		o.SampleBelow = *r.SampleBelow
	}
	if r.Glow != nil {
		o.Glow = r.Glow
	}
	return o, true
}

// RoomLayer is a room's content of one tile or image layer of the world.
type RoomLayer struct {
	// Tile layers: the cells' rectangle in tiles and Width*Height cells,
	// row by row. Width and Height 0 and no Tiles is an empty layer.
	CellOrigin Point  `json:"cellOrigin,omitzero"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
	Tiles      []Tile `json:"tiles,omitempty"`

	// Image layers: the room's picture (a sprite key), "" for the layer's.
	Image string `json:"image,omitempty"`
}

// ImageOf returns the picture the image layer l shows in the room: the
// room's, else the layer's own.
func (r *Room) ImageOf(l *Layer) string {
	if c := r.Layers[l.ID]; c.Image != "" {
		return c.Image
	}
	return l.Image
}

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
// the layer's first tileset, or {"set": "<tileset>", "id": n, "flip": [...]}
// with set and flip optional.
type Tile struct {
	// Set is the tileset id of the cell, "" for the layer's first tileset
	// (see [Layer.TilesetOf]).
	Set   string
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
	if t.Flip == 0 && t.Set == "" {
		return strconv.AppendInt(nil, int64(t.ID), 10), nil
	}
	b := []byte{'{'}
	if t.Set != "" {
		set, err := json.Marshal(t.Set)
		if err != nil {
			return nil, err
		}
		b = append(append(append(b, `"set":`...), set...), ',')
	}
	b = append(append(b, `"id":`...), strconv.Itoa(t.ID)...)
	if t.Flip == 0 {
		return append(b, '}'), nil
	}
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
			Set  string   `json:"set"`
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
		t.ID, t.Set = *o.ID, o.Set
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
// optional objects layer.
type Object struct {
	ID string
	// Layer is the id of the objects layer the object draws in, "" for
	// none.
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
	}{{"id", &o.ID}, {"layer", &o.Layer}, {"runtime/prefab", &o.Prefab}}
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
