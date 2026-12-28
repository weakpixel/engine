package worldedit

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/support/jsonedit"
)

// world is the decoded input of one edit.
type world struct {
	text []byte
	f    *worldfile.File
}

// open decodes and validates doc, so no edit starts from a broken world.
func open(doc []byte) (*world, error) {
	if err := worldfile.Validate(doc); err != nil {
		return nil, fmt.Errorf("worldedit: the world is not valid: %w", err)
	}
	f, err := worldfile.Decode(doc)
	if err != nil {
		return nil, fmt.Errorf("worldedit: %w", err)
	}
	return &world{text: doc, f: f}, nil
}

// done checks the edited text and returns it; a result that does not
// validate is a bug of the edit or a bad argument, never returned.
func done(next []byte, err error) ([]byte, error) {
	if err != nil {
		return nil, fmt.Errorf("worldedit: %w", err)
	}
	if err := worldfile.Validate(next); err != nil {
		return nil, fmt.Errorf("worldedit: the edit makes the world invalid: %w", err)
	}
	return next, nil
}

// room returns the index of the room id in "rooms".
func (w *world) room(id string) (int, error) {
	i := slices.IndexFunc(w.f.Rooms, func(r worldfile.RoomRef) bool { return r.ID == id })
	if i < 0 {
		return 0, fmt.Errorf("worldedit: no room %q", id)
	}
	return i, nil
}

// decoded returns room id decoded and its index.
func (w *world) decoded(id string) (*worldfile.Room, int, error) {
	i, err := w.room(id)
	if err != nil {
		return nil, 0, err
	}
	r, err := w.f.Room(id)
	if err != nil {
		return nil, 0, fmt.Errorf("worldedit: %w", err)
	}
	return r, i, nil
}

// object returns the index of the object id in room r.
func object(r *worldfile.Room, id string) (int, error) {
	i := slices.IndexFunc(r.Objects, func(o worldfile.Object) bool { return o.ID == id })
	if i < 0 {
		return 0, fmt.Errorf("worldedit: room %q has no object %q", r.ID, id)
	}
	return i, nil
}

// layerOf returns the world layer id, which must be of kind.
func (w *world) layerOf(id, kind string) (*worldfile.Layer, error) {
	l, ok := w.f.Layer(id)
	switch {
	case !ok:
		return nil, fmt.Errorf("worldedit: the world has no layer %q", id)
	case l.Kind != kind:
		return nil, fmt.Errorf("worldedit: layer %q is a %s layer, not a %s layer", id, l.Kind, kind)
	}
	return l, nil
}

// set puts the JSON value of v at path.
func set(doc []byte, v any, path ...any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return setText(doc, b, path...)
}

// setText puts the JSON text at path.
func setText(doc, text []byte, path ...any) ([]byte, error) {
	return jsonedit.Set(doc, text, path...)
}

// exists reports whether the document has a value at path.
func exists(doc []byte, path ...any) bool {
	_, err := jsonedit.Find(doc, path...)
	return err == nil
}

// remove deletes the value at path when it exists.
func remove(doc []byte, path ...any) ([]byte, error) {
	if !exists(doc, path...) {
		return doc, nil
	}
	return jsonedit.Delete(doc, path...)
}

// editor decodes the "editor" block into its members; absent is empty.
func (w *world) editor() (map[string]json.RawMessage, error) {
	m := map[string]json.RawMessage{}
	if len(w.f.Editor) == 0 {
		return m, nil
	}
	if err := json.Unmarshal(w.f.Editor, &m); err != nil {
		return nil, errors.New("the editor block is not an object")
	}
	return m, nil
}

// marshal returns the JSON text of v.
func marshal(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("worldedit: %w", err)
	}
	return b, nil
}
