package worldedit

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/weakpixel/engine/support/jsonedit"
)

// RenameLayer renames the layer id to newID and rewrites every reference
// to it: the "layer" of objects and the keys of the rooms' content and
// effect values of it in every room, editor.defaultLayer and the key of editor.layerGrids. Rooms
// without a reference keep every byte.
func RenameLayer(doc []byte, id, newID string) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	i, ok := w.f.LayerIndex(id)
	if !ok {
		return nil, fmt.Errorf("worldedit: the world has no layer %q", id)
	}
	if newID == "" {
		return nil, errors.New("worldedit: a layer needs an id")
	}
	if newID == id {
		return doc, nil
	}
	if _, taken := w.f.LayerIndex(newID); taken {
		return nil, fmt.Errorf("worldedit: the world already has a layer %q", newID)
	}
	next, err := set(doc, newID, "layers", i, "id")
	if by, ok := w.f.CoveredBy(i); ok && w.f.Layers[by].EffectFrom == id && err == nil {
		next, err = setEffectFrom(next, by, newID)
	}
	for ri, ref := range w.f.Rooms {
		if err != nil {
			break
		}
		var r, derr = w.f.Room(ref.ID)
		if derr != nil {
			return nil, fmt.Errorf("worldedit: %w", derr)
		}
		for j, o := range r.Objects {
			if o.Layer == id && err == nil {
				next, err = set(next, newID, "rooms", ri, "objects", j, "layer")
			}
		}
		if _, has := r.Layers[id]; has && err == nil {
			next, err = renameMember(next, id, newID, "rooms", ri, "layers")
		}
		if _, has := r.Effects[id]; has && err == nil {
			next, err = renameMember(next, id, newID, "rooms", ri, "effects")
		}
	}
	if err == nil {
		next, err = w.renameInEditor(next, id, newID)
	}
	return done(next, err)
}

// renameInEditor rewrites the editor block's references to a layer.
func (w *world) renameInEditor(doc []byte, id, newID string) ([]byte, error) {
	ed, err := w.editor()
	if err != nil {
		return nil, err
	}
	var def string
	if raw, ok := ed["defaultLayer"]; ok && json.Unmarshal(raw, &def) == nil && def == id {
		if doc, err = set(doc, newID, "editor", "defaultLayer"); err != nil {
			return nil, err
		}
	}
	var grids map[string]json.RawMessage
	if raw, ok := ed["layerGrids"]; ok && json.Unmarshal(raw, &grids) == nil {
		if grid, ok := grids[id]; ok {
			if doc, err = jsonedit.Delete(doc, "editor", "layerGrids", id); err != nil {
				return nil, err
			}
			return jsonedit.Set(doc, grid, "editor", "layerGrids", newID)
		}
	}
	return doc, nil
}

// renameMember moves the member id of the object at path to the key newID,
// with its value as written. The member goes to the end of the object.
func renameMember(doc []byte, id, newID string, path ...any) ([]byte, error) {
	at := append(append([]any(nil), path...), id)
	span, err := jsonedit.Find(doc, at...)
	if err != nil {
		return nil, err
	}
	value := append([]byte(nil), doc[span.Start:span.End]...)
	if doc, err = jsonedit.Delete(doc, at...); err != nil {
		return nil, err
	}
	return jsonedit.Set(doc, value, append(append([]any(nil), path...), newID)...)
}
