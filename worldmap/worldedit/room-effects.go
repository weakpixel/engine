package worldedit

import (
	"fmt"
	"strings"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// SetRoomEffect sets the room's own values of the effect of the world layer;
// it replaces the room's whole entry for the layer. A nil fx, or one that
// sets nothing, removes the entry, and "effects" with the last one. An unknown
// room or layer, a layer without an effect and a bad color are errors.
func SetRoomEffect(doc []byte, room, layer string, fx *worldfile.RoomEffect) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	r, ri, err := w.decoded(room)
	if err != nil {
		return nil, err
	}
	switch l, ok := w.f.Layer(layer); {
	case !ok:
		return nil, fmt.Errorf("worldedit: the world has no layer %q", layer)
	case l.Effect == nil:
		return nil, fmt.Errorf("worldedit: layer %q has no effect", layer)
	}
	if fx == nil || fx.IsZero() {
		return done(removeRoomEffect(doc, r, ri, layer))
	}
	return done(set(doc, fx, "rooms", ri, "effects", layer))
}

// ClearRoomEffects removes the values that rooms set for the effect of the
// world layer, in every room, so that the effect can be removed from the
// layer ([SetLayer]).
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

// checkNoRoomEffects returns an error that names the rooms with values of
// their own for the effect of the layer.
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
	return fmt.Errorf("worldedit: layer %q: rooms have values of their own for its effect (%s): remove those first", layer, strings.Join(rooms, ", "))
}
