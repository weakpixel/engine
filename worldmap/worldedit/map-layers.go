package worldedit

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/weakpixel/engine/jsonedit"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// mapLayerText is how a new map layer is written: only the fields that are
// set, in the order of the guide's examples.
type mapLayerText struct {
	Kind           string           `json:"kind"`
	ID             string           `json:"id"`
	Name           string           `json:"name,omitempty"`
	Layer          string           `json:"layer,omitempty"`
	Sublayer       int              `json:"sublayer,omitempty"`
	Offset         *worldfile.Vec   `json:"offset,omitempty"`
	Opacity        *float64         `json:"opacity,omitempty"`
	Parallax       *worldfile.Vec   `json:"parallax,omitempty"`
	Visible        *bool            `json:"visible,omitempty"`
	Tint           string           `json:"tint,omitempty"`
	Shader         string           `json:"shader,omitempty"`
	ShaderParams   *[4]float32      `json:"shaderParams,omitempty"`
	Tileset        string           `json:"tileset,omitempty"`
	CellOrigin     *worldfile.Point `json:"cellOrigin,omitempty"`
	Width          int              `json:"width,omitempty"`
	Height         int              `json:"height,omitempty"`
	Tiles          []worldfile.Tile `json:"tiles,omitempty"`
	CollisionLayer string           `json:"collisionLayer,omitempty"`
	Image          string           `json:"image,omitempty"`
	RepeatX        bool             `json:"repeatX,omitempty"`
	RepeatY        bool             `json:"repeatY,omitempty"`
}

// textOf returns l as it is written: zero offsets, cell origins and shader
// params are left out.
func textOf(l worldfile.MapLayer) mapLayerText {
	t := mapLayerText{
		Kind: l.Kind, ID: l.ID, Name: l.Name, Layer: l.Layer, Sublayer: l.Sublayer,
		Opacity: l.Opacity, Parallax: l.Parallax, Visible: l.Visible, Tint: l.Tint,
		Shader: l.Shader, Tileset: l.Tileset, Width: l.Width, Height: l.Height,
		Tiles: l.Tiles, CollisionLayer: l.CollisionLayer, Image: l.Image,
		RepeatX: l.RepeatX, RepeatY: l.RepeatY,
	}
	if l.Offset != (worldfile.Vec{}) {
		t.Offset = &l.Offset
	}
	if l.ShaderParams != ([4]float32{}) {
		t.ShaderParams = &l.ShaderParams
	}
	if l.CellOrigin != (worldfile.Point{}) {
		t.CellOrigin = &l.CellOrigin
	}
	return t
}

// CreateMapLayer inserts l into the map layers of the room at index (0 is
// drawn first within a band and sublayer, len(mapLayers) last). The id must
// be new in the room and not empty. l is written with the fields that are
// set only; a host makes a new tile layer with Width and Height 0 and no
// Tiles, and the first paint stroke grows it ([ResizeTileLayer]).
func CreateMapLayer(doc []byte, room string, l worldfile.MapLayer, index int) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	r, ri, err := w.decoded(room)
	if err != nil {
		return nil, err
	}
	switch {
	case l.ID == "":
		return nil, errors.New("worldedit: a map layer needs an id")
	case index < 0 || index > len(r.MapLayers):
		return nil, fmt.Errorf("worldedit: map layer index %d is out of range [0, %d]", index, len(r.MapLayers))
	}
	if _, err := mapLayer(r, l.ID); err == nil {
		return nil, fmt.Errorf("worldedit: room %q already has a map layer %q", room, l.ID)
	}
	text, err := marshal(textOf(l))
	if err != nil {
		return nil, err
	}
	return done(jsonedit.Insert(doc, text, index, "rooms", ri, "mapLayers"))
}

// DeleteMapLayer removes the map layer id from the room, with its tiles or
// image. Nothing else names a map layer.
func DeleteMapLayer(doc []byte, room, id string) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	r, ri, err := w.decoded(room)
	if err != nil {
		return nil, err
	}
	li, err := mapLayer(r, id)
	if err != nil {
		return nil, err
	}
	return done(jsonedit.Delete(doc, "rooms", ri, "mapLayers", li))
}

// RenameMapLayer changes the id of the room's map layer id to newID, which
// must be new in the room and not empty. Map layer ids are per room.
func RenameMapLayer(doc []byte, room, id, newID string) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	r, ri, err := w.decoded(room)
	if err != nil {
		return nil, err
	}
	li, err := mapLayer(r, id)
	if err != nil {
		return nil, err
	}
	switch {
	case newID == "":
		return nil, errors.New("worldedit: a map layer needs an id")
	case newID == id:
		return doc, nil
	}
	if _, err := mapLayer(r, newID); err == nil {
		return nil, fmt.Errorf("worldedit: room %q already has a map layer %q", room, newID)
	}
	return done(set(doc, newID, "rooms", ri, "mapLayers", li, "id"))
}

// MoveMapLayer moves the room's map layer id to position index of its map
// layers (0 first, len(mapLayers)-1 last), keeping its text.
func MoveMapLayer(doc []byte, room, id string, index int) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	r, ri, err := w.decoded(room)
	if err != nil {
		return nil, err
	}
	from, err := mapLayer(r, id)
	if err != nil {
		return nil, err
	}
	if index < 0 || index >= len(r.MapLayers) {
		return nil, fmt.Errorf("worldedit: map layer index %d is out of range [0, %d]", index, len(r.MapLayers)-1)
	}
	if from == index {
		return doc, nil
	}
	span, err := jsonedit.Find(doc, "rooms", ri, "mapLayers", from)
	if err != nil {
		return nil, fmt.Errorf("worldedit: %w", err)
	}
	text := bytes.Clone(doc[span.Start:span.End])
	next, err := jsonedit.Delete(doc, "rooms", ri, "mapLayers", from)
	if err != nil {
		return nil, fmt.Errorf("worldedit: %w", err)
	}
	return done(jsonedit.Insert(next, text, index, "rooms", ri, "mapLayers"))
}

// SetMapLayer sets every field of the room's map layer l.ID to those of l
// but its id, its kind and its tile data (cellOrigin, width, height and
// tiles, which [ResizeTileLayer] and [SetTiles] own). Only the fields that
// change are written; a field set to its zero value (or nil) is removed.
// The kind may not change: delete the layer and create another.
func SetMapLayer(doc []byte, room string, l worldfile.MapLayer) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	r, ri, err := w.decoded(room)
	if err != nil {
		return nil, err
	}
	li, err := mapLayer(r, l.ID)
	if err != nil {
		return nil, err
	}
	old := r.MapLayers[li]
	if l.Kind != old.Kind {
		return nil, fmt.Errorf("worldedit: map layer %q of room %q is a %s layer; its kind does not change", l.ID, room, old.Kind)
	}
	before, after := textOf(old), textOf(l)
	fields := []struct {
		key      string
		old, new any
		keep     bool
	}{
		{"name", before.Name, after.Name, l.Name != ""},
		{"layer", before.Layer, after.Layer, l.Layer != ""},
		{"sublayer", before.Sublayer, after.Sublayer, l.Sublayer != 0},
		{"offset", before.Offset, after.Offset, after.Offset != nil},
		{"opacity", before.Opacity, after.Opacity, l.Opacity != nil},
		{"parallax", before.Parallax, after.Parallax, l.Parallax != nil},
		{"visible", before.Visible, after.Visible, l.Visible != nil},
		{"tint", before.Tint, after.Tint, l.Tint != ""},
		{"shader", before.Shader, after.Shader, l.Shader != ""},
		{"shaderParams", before.ShaderParams, after.ShaderParams, after.ShaderParams != nil},
		{"tileset", before.Tileset, after.Tileset, l.Tileset != ""},
		{"collisionLayer", before.CollisionLayer, after.CollisionLayer, l.CollisionLayer != ""},
		{"image", before.Image, after.Image, l.Image != ""},
		{"repeatX", before.RepeatX, after.RepeatX, l.RepeatX},
		{"repeatY", before.RepeatY, after.RepeatY, l.RepeatY},
	}
	next := doc
	for _, f := range fields {
		same, err := sameJSON(f.old, f.new)
		if err != nil {
			return nil, err
		}
		if same {
			continue
		}
		if f.keep {
			next, err = set(next, f.new, "rooms", ri, "mapLayers", li, f.key)
		} else {
			next, err = remove(next, "rooms", ri, "mapLayers", li, f.key)
		}
		if err != nil {
			return nil, fmt.Errorf("worldedit: %w", err)
		}
	}
	return done(next, nil)
}

// sameJSON reports whether a and b have the same JSON text.
func sameJSON(a, b any) (bool, error) {
	at, err := marshal(a)
	if err != nil {
		return false, err
	}
	bt, err := marshal(b)
	if err != nil {
		return false, err
	}
	return bytes.Equal(at, bt), nil
}
