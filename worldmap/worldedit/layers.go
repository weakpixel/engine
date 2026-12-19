package worldedit

import (
	"errors"
	"fmt"

	"github.com/weakpixel/engine/jsonedit"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// CreateLayer inserts l into the world's layers at index (0 is the back,
// len(layers) the front). The id must be new and not empty, and the world
// may have at most [worldfile.MaxLayers] layers afterwards. Rooms are not
// touched.
func CreateLayer(doc []byte, l worldfile.Layer, index int) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	switch {
	case l.ID == "":
		return nil, errors.New("worldedit: a layer needs an id")
	case index < 0 || index > len(w.f.Layers):
		return nil, fmt.Errorf("worldedit: layer index %d is out of range [0, %d]", index, len(w.f.Layers))
	}
	if _, ok := w.f.LayerIndex(l.ID); ok {
		return nil, fmt.Errorf("worldedit: the world already has a layer %q", l.ID)
	}
	if len(w.f.Layers) >= worldfile.MaxLayers {
		return nil, fmt.Errorf("worldedit: a world has at most %d layers", worldfile.MaxLayers)
	}
	text, err := marshal(l)
	if err != nil {
		return nil, err
	}
	return done(jsonedit.Insert(doc, text, index, "layers"))
}

// MoveLayer moves the layer id to position index of the layers (0 is the
// back, len(layers)-1 the front), keeping its text. Every layer between
// the two positions shifts one band, so what they draw changes order;
// rooms are not touched, they name layers by id.
func MoveLayer(doc []byte, id string, index int) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	from, ok := w.f.LayerIndex(id)
	if !ok {
		return nil, fmt.Errorf("worldedit: the world has no layer %q", id)
	}
	if index < 0 || index >= len(w.f.Layers) {
		return nil, fmt.Errorf("worldedit: layer index %d is out of range [0, %d]", index, len(w.f.Layers)-1)
	}
	if from == index {
		return doc, nil
	}
	span, err := jsonedit.Find(doc, "layers", from)
	if err != nil {
		return nil, fmt.Errorf("worldedit: %w", err)
	}
	text := append([]byte(nil), doc[span.Start:span.End]...)
	next, err := jsonedit.Delete(doc, "layers", from)
	if err != nil {
		return nil, fmt.Errorf("worldedit: %w", err)
	}
	return done(jsonedit.Insert(next, text, index, "layers"))
}

// SetLayer sets the name, ySort and effect of the layer l.ID to those of l;
// an empty name, a false ySort and a nil effect remove the field. The id is
// not changed (see [RenameLayer]).
func SetLayer(doc []byte, l worldfile.Layer) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	i, ok := w.f.LayerIndex(l.ID)
	if !ok {
		return nil, fmt.Errorf("worldedit: the world has no layer %q", l.ID)
	}
	next := doc
	fields := []struct {
		key   string
		keep  bool
		value any
	}{
		{"name", l.Name != "", l.Name},
		{"ySort", l.YSort, true},
		{"effect", l.Effect != nil, l.Effect},
	}
	for _, f := range fields {
		if f.keep {
			next, err = set(next, f.value, "layers", i, f.key)
		} else {
			next, err = remove(next, "layers", i, f.key)
		}
		if err != nil {
			return nil, fmt.Errorf("worldedit: %w", err)
		}
	}
	return done(next, nil)
}
