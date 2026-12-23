package worldedit

import (
	"errors"
	"fmt"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// PropTarget says whose custom properties an edit changes: a room's, a
// layer's, or with both fields empty the world's. Setting both is an error.
type PropTarget struct {
	Room  string
	Layer string
}

// props returns the path of the target's "props" and its present value.
func (w *world) props(t PropTarget) ([]any, worldfile.Props, error) {
	switch {
	case t.Room != "" && t.Layer != "":
		return nil, nil, errors.New("worldedit: a property is a room's or a layer's, not both")
	case t.Room != "":
		r, i, err := w.decoded(t.Room)
		if err != nil {
			return nil, nil, err
		}
		return []any{"rooms", i, "props"}, r.Props, nil
	case t.Layer != "":
		i, ok := w.f.LayerIndex(t.Layer)
		if !ok {
			return nil, nil, fmt.Errorf("worldedit: the world has no layer %q", t.Layer)
		}
		return []any{"layers", i, "props"}, w.f.Layers[i].Props, nil
	}
	return []any{"props"}, w.f.Props, nil
}

// SetProp sets the custom property name of the target to value: a string,
// bool, int or float64. An existing property keeps its place, a new one goes
// last. A nil value removes the property, and "props" with the last one;
// removing a missing property changes nothing.
func SetProp(doc []byte, t PropTarget, name string, value any) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	path, props, err := w.props(t)
	if err != nil {
		return nil, err
	}
	if value == nil {
		if _, ok := props.Get(name); ok && len(props) == 1 {
			return done(remove(doc, path...))
		}
		return done(remove(doc, append(path, name)...))
	}
	text, err := worldfile.PropValueJSON(value)
	if err != nil {
		return nil, fmt.Errorf("worldedit: property %q: %w", name, err)
	}
	return done(setText(doc, text, append(path, name)...))
}

// RenameProp gives the custom property name of the target the name to. It
// keeps its value and its place. A missing property and a name that is taken
// are errors.
func RenameProp(doc []byte, t PropTarget, name, to string) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	path, props, err := w.props(t)
	if err != nil {
		return nil, err
	}
	if _, ok := props.Get(name); !ok {
		return nil, fmt.Errorf("worldedit: no property %q", name)
	}
	if name == to {
		return doc, nil
	}
	if _, ok := props.Get(to); ok {
		return nil, fmt.Errorf("worldedit: there is already a property %q", to)
	}
	for i := range props {
		if props[i].Name == name {
			props[i].Name = to
		}
	}
	text, err := props.MarshalJSON()
	if err != nil {
		return nil, fmt.Errorf("worldedit: %w", err)
	}
	return done(setText(doc, text, path...))
}
