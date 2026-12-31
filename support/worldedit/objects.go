package worldedit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/support/jsonedit"
)

// SetObjectComponent writes the component of one object of the room: the
// value at components.<Component> of its record, or at
// children.<Part>.<Component> for a part of a prefab instance. With
// Override and the empty object {} the entry is dropped instead, as for
// prefab files. Missing members are created.
func SetObjectComponent(doc []byte, room string, e ObjectEdit) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	r, ri, err := w.decoded(room)
	if err != nil {
		return nil, err
	}
	return done(setComponent(doc, r, ri, e))
}

// setComponent is [SetObjectComponent] on room r, the ri-th room of doc.
// It changes values and members only, never array positions, so indexes
// found before stay valid across several edits.
func setComponent(doc []byte, r *worldfile.Room, ri int, e ObjectEdit) ([]byte, error) {
	oi, err := object(r, e.ID)
	if err != nil {
		return nil, err
	}
	if e.Component == "" {
		return nil, errors.New("worldedit: an object edit needs a component")
	}
	path := []any{"rooms", ri, "objects", oi}
	if e.Part != "" {
		path = append(path, "children", e.Part, e.Component)
	} else {
		path = append(path, "components", e.Component)
	}
	if e.Override && bytes.Equal(bytes.TrimSpace(e.JSON), []byte("{}")) {
		return remove(doc, path...)
	}
	if !json.Valid(e.JSON) {
		return nil, fmt.Errorf("the value of %s of %q is not JSON", e.Component, e.ID)
	}
	return jsonedit.Set(doc, e.JSON, path...)
}

// AddObject appends the object record (a JSON object with its id, and
// "layer", "prefab" and "components" as the document has them) to the room's
// objects. The id must be new in the room.
func AddObject(doc []byte, room string, record []byte) ([]byte, error) {
	return AddObjects(doc, room, []json.RawMessage{record})
}

// AddObjects appends the object records to the room's objects as one change,
// each as [AddObject] does. When one cannot be added, none is.
func AddObjects(doc []byte, room string, records []json.RawMessage) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	ri, err := w.room(room)
	if err != nil {
		return nil, err
	}
	for _, record := range records {
		var rec map[string]json.RawMessage
		if err := json.Unmarshal(record, &rec); err != nil {
			return nil, errors.New("worldedit: an object record is a JSON object")
		}
		if doc, err = jsonedit.Insert(doc, record, -1, "rooms", ri, "objects"); err != nil {
			return nil, fmt.Errorf("worldedit: %w", err)
		}
	}
	return done(doc, nil)
}

// SetObjectLayer puts the object id of the room on the world layer layer;
// "" removes the object's layer. The layer must be an objects layer.
func SetObjectLayer(doc []byte, room, id, layer string) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	r, ri, err := w.decoded(room)
	if err != nil {
		return nil, err
	}
	oi, err := object(r, id)
	if err != nil {
		return nil, err
	}
	if layer == "" {
		return done(remove(doc, "rooms", ri, "objects", oi, "layer"))
	}
	if _, err := w.layerOf(layer, worldfile.KindObjects); err != nil {
		return nil, err
	}
	return done(set(doc, layer, "rooms", ri, "objects", oi, "layer"))
}

// SetObjectField writes the string value at field of the object id of the
// room: field[0] is the component's key and the rest the path inside its
// value (the asset field a drop or a picker chose), so the text gets
// components.<field[0]>.<field[1]>... A numeric step addresses an array
// element where the value has an array at that point, else an object
// member. Missing members are created.
func SetObjectField(doc []byte, room, id string, field []string, value string) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	r, ri, err := w.decoded(room)
	if err != nil {
		return nil, err
	}
	oi, err := object(r, id)
	if err != nil {
		return nil, err
	}
	if len(field) == 0 || field[0] == "" {
		return nil, errors.New("worldedit: a field names a component first")
	}
	path := []any{"rooms", ri, "objects", oi, "components"}
	for _, step := range field {
		if n, err := strconv.Atoi(step); err == nil && exists(doc, append(slices.Clone(path), n)...) {
			path = append(path, n)
			continue
		}
		path = append(path, step)
	}
	return done(set(doc, value, path...))
}
