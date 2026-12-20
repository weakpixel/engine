package worldedit

import (
	"fmt"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// SetRoomImage sets the picture (a sprite key) the image layer shows in the
// room; "" removes the room's picture, so the layer's own shows.
func SetRoomImage(doc []byte, room, layer, image string) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	_, ri, err := w.decoded(room)
	if err != nil {
		return nil, err
	}
	if _, err := w.layerOf(layer, worldfile.KindImage); err != nil {
		return nil, err
	}
	if image == "" {
		return done(remove(doc, "rooms", ri, "layers", layer))
	}
	return done(set(doc, worldfile.RoomLayer{Image: image}, "rooms", ri, "layers", layer))
}

// ClearRoomLayer removes the room's content of a tile or image layer: its
// cells, or its picture. A room without content of the layer is returned
// unchanged.
func ClearRoomLayer(doc []byte, room, layer string) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	_, ri, err := w.decoded(room)
	if err != nil {
		return nil, err
	}
	l, ok := w.f.Layer(layer)
	switch {
	case !ok:
		return nil, fmt.Errorf("worldedit: the world has no layer %q", layer)
	case !l.InMap():
		return nil, fmt.Errorf("worldedit: layer %q is an objects layer: delete its objects instead", layer)
	}
	return done(remove(doc, "rooms", ri, "layers", layer))
}
