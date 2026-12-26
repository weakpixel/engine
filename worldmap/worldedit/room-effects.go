package worldedit

import (
	"fmt"
	"strings"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// SetRoomEffect sets the room's own effect of the world layer, which may have
// none in the world; it replaces the room's whole entry for the layer. A nil fx, or one that
// sets nothing, removes the entry, and "effects" with the last one. An unknown
// room or layer and a bad entry are errors.
func SetRoomEffect(doc []byte, room, layer string, fx *worldfile.RoomEffect) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	r, ri, err := w.decoded(room)
	if err != nil {
		return nil, err
	}
	if _, ok := w.f.Layer(layer); !ok {
		return nil, fmt.Errorf("worldedit: the world has no layer %q", layer)
	}
	if fx == nil || fx.IsZero() {
		return done(removeRoomEffect(doc, r, ri, layer))
	}
	return done(set(doc, fx, "rooms", ri, "effects", layer))
}

// RemoveLayerEffect removes the effect of the world layer, and with it what
// rooms set for the layer. With keepRooms the rooms that show an effect of
// their own keep it: each gets all of it written down, so that it looks as
// before without the world's below it, and the layers that the effect covers
// stay covered. When no room keeps one, they are free again. A layer without
// an effect in the world is an error.
func RemoveLayerEffect(doc []byte, layer string, keepRooms bool) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	i, ok := w.f.LayerIndex(layer)
	switch {
	case !ok:
		return nil, fmt.Errorf("worldedit: the world has no layer %q", layer)
	case w.f.Layers[i].Effect == nil:
		return nil, fmt.Errorf("worldedit: layer %q has no effect", layer)
	}
	next, kept := doc, false
	for ri, ref := range w.f.Rooms {
		r, err := w.f.Room(ref.ID)
		if err != nil {
			return nil, fmt.Errorf("worldedit: %w", err)
		}
		own := r.Effects[layer]
		fx, shows := own.Over(w.f.Layers[i].Effect)
		if keepRooms && shows && !own.IsZero() {
			kept = true
			next, err = set(next, wholeEffect(fx), "rooms", ri, "effects", layer)
		} else {
			next, err = removeRoomEffect(next, r, ri, layer)
		}
		if err != nil {
			return nil, fmt.Errorf("worldedit: %w", err)
		}
	}
	if !kept && w.f.Layers[i].EffectFrom != "" {
		if next, err = setEffectFrom(next, i, ""); err != nil {
			return nil, fmt.Errorf("worldedit: %w", err)
		}
	}
	return done(remove(next, "layers", i, "effect"))
}

// wholeEffect returns the entry of a room that shows fx on a layer without
// an effect in the world.
func wholeEffect(fx worldfile.Effect) worldfile.RoomEffect {
	r := worldfile.RoomEffect{Blend: fx.Blend, Clear: fx.Clear, Glow: fx.Glow}
	if fx.Shader != "" {
		r.Shader = &fx.Shader
	}
	if fx.Params != [4]float32{} {
		r.Params = &fx.Params
	}
	if fx.SampleBelow {
		r.SampleBelow = &fx.SampleBelow
	}
	return r
}

// ClearRoomEffects removes the room's own effects of the world layer, in
// every room.
func ClearRoomEffects(doc []byte, layer string) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	if _, ok := w.f.Layer(layer); !ok {
		return nil, fmt.Errorf("worldedit: the world has no layer %q", layer)
	}
	next := doc
	for ri, ref := range w.f.Rooms {
		r, err := w.f.Room(ref.ID)
		if err != nil {
			return nil, fmt.Errorf("worldedit: %w", err)
		}
		if next, err = removeRoomEffect(next, r, ri, layer); err != nil {
			return nil, fmt.Errorf("worldedit: %w", err)
		}
	}
	return done(next, nil)
}

// removeRoomEffect removes the entry of layer from room r, which is the ri-th
// of doc, and "effects" when it was the only one.
func removeRoomEffect(doc []byte, r *worldfile.Room, ri int, layer string) ([]byte, error) {
	if _, ok := r.Effects[layer]; ok && len(r.Effects) == 1 {
		return remove(doc, "rooms", ri, "effects")
	}
	return remove(doc, "rooms", ri, "effects", layer)
}

// checkNoRoomEffects returns an error that names the rooms with an effect of
// their own for the layer.
func (w *world) checkNoRoomEffects(layer string) error {
	var rooms []string
	for _, ref := range w.f.Rooms {
		r, err := w.f.Room(ref.ID)
		if err != nil {
			return fmt.Errorf("worldedit: %w", err)
		}
		if _, ok := r.Effects[layer]; ok {
			rooms = append(rooms, ref.ID)
		}
	}
	if len(rooms) == 0 {
		return nil
	}
	return fmt.Errorf("worldedit: layer %q: rooms have an effect of their own on it (%s): remove those first", layer, strings.Join(rooms, ", "))
}
