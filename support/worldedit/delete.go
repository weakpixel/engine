package worldedit

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/support/jsonedit"
)

// Removed lists what [DeleteLayer] took out of the rooms.
type Removed struct {
	Rooms []RoomRemoved
}

// RoomRemoved is what one room lost: the ids of its objects (the object's
// index in brackets when it has no id), whether it had cells or a picture in
// the layer, and whether it had values of its own for the layer's effect.
type RoomRemoved struct {
	Room    string
	Objects []string
	Content bool
	Effect  bool
}

// DeleteLayer removes the layer id and its content in every room: the
// room's cells or picture of a tile or image layer; its own values of the
// layer's effect; the objects of an objects layer, with every object attached
// to a removed object through its Parent, whatever its layer, because a
// Parent naming a missing object stops the room from loading. It also removes editor.defaultLayer when it names
// the layer, and its editor.layerGrids entry. Removed lists what went.
//
// Other references to a removed object inside components are not found
// here (that needs the component schemas); the editor's apply and the
// offline checks report them.
func DeleteLayer(doc []byte, id string) ([]byte, Removed, error) {
	var gone Removed
	w, err := open(doc)
	if err != nil {
		return nil, gone, err
	}
	i, ok := w.f.LayerIndex(id)
	if !ok {
		return nil, gone, fmt.Errorf("worldedit: the world has no layer %q", id)
	}
	// Rooms from the last: deleting inside one never moves another.
	next := doc
	for ri := len(w.f.Rooms) - 1; ri >= 0; ri-- {
		ref := w.f.Rooms[ri]
		r, err := w.f.Room(ref.ID)
		if err != nil {
			return nil, gone, fmt.Errorf("worldedit: %w", err)
		}
		objects := doomed(r.Objects, id)
		_, content := r.Layers[id]
		_, effect := r.Effects[id]
		if len(objects) == 0 && !content && !effect {
			continue
		}
		rr := RoomRemoved{Room: ref.ID, Content: content, Effect: effect}
		for _, j := range slices.Backward(objects) {
			if next, err = jsonedit.Delete(next, "rooms", ri, "objects", j); err != nil {
				return nil, Removed{}, fmt.Errorf("worldedit: %w", err)
			}
		}
		for _, j := range objects {
			rr.Objects = append(rr.Objects, objectName(r.Objects[j].ID, j))
		}
		if content {
			if next, err = jsonedit.Delete(next, "rooms", ri, "layers", id); err != nil {
				return nil, Removed{}, fmt.Errorf("worldedit: %w", err)
			}
		}
		if effect {
			if next, err = removeRoomEffect(next, r, ri, id); err != nil {
				return nil, Removed{}, fmt.Errorf("worldedit: %w", err)
			}
		}
		gone.Rooms = append([]RoomRemoved{rr}, gone.Rooms...)
	}
	if by, ok := w.f.CoveredBy(i); ok && w.f.Layers[by].EffectFrom == id {
		left := slices.Delete(layerIDsOf(w.f), i, i+1)
		if next, err = setEffectFrom(next, by, rangeAfter(w.f, by, left, []string{id})); err != nil {
			return nil, Removed{}, fmt.Errorf("worldedit: %w", err)
		}
	}
	if next, err = w.dropEditorRefs(next, id); err == nil {
		next, err = jsonedit.Delete(next, "layers", i)
	}
	next, err = done(next, err)
	if err != nil {
		return nil, Removed{}, err
	}
	return next, gone, nil
}

// objectName is an object's id for reports, "[i]" when it has none.
func objectName(id string, i int) string {
	if id == "" {
		return fmt.Sprintf("[%d]", i)
	}
	return id
}

// doomed returns the indexes of the objects on layer id and of every object
// attached to one of them through Parent, ascending.
func doomed(objects []worldfile.Object, id string) []int {
	gone := map[int]bool{}
	ids := map[string]bool{}
	for j, o := range objects {
		if o.Layer == id {
			gone[j] = true
			if o.ID != "" {
				ids[o.ID] = true
			}
		}
	}
	for grew := len(gone) > 0; grew; {
		grew = false
		for j, o := range objects {
			if gone[j] {
				continue
			}
			if p := parentOf(o.Record); p != "" && ids[p] {
				gone[j] = true
				grew = true
				if o.ID != "" {
					ids[o.ID] = true
				}
			}
		}
	}
	out := make([]int, 0, len(gone))
	for j := range objects {
		if gone[j] {
			out = append(out, j)
		}
	}
	return out
}

// parentOf returns the id in the record's Parent component, "" for none.
func parentOf(record json.RawMessage) string {
	var rec struct {
		Components struct {
			Parent struct {
				Entity string `json:"Entity"`
			} `json:"Parent"`
		} `json:"components"`
	}
	if json.Unmarshal(record, &rec) != nil {
		return ""
	}
	return rec.Components.Parent.Entity
}

// dropEditorRefs removes the editor block's references to a layer.
func (w *world) dropEditorRefs(doc []byte, id string) ([]byte, error) {
	ed, err := w.editor()
	if err != nil {
		return nil, err
	}
	var def string
	if raw, ok := ed["defaultLayer"]; ok && json.Unmarshal(raw, &def) == nil && def == id {
		if doc, err = jsonedit.Delete(doc, "editor", "defaultLayer"); err != nil {
			return nil, err
		}
	}
	var grids map[string]json.RawMessage
	if raw, ok := ed["layerGrids"]; ok && json.Unmarshal(raw, &grids) == nil {
		if _, ok := grids[id]; ok {
			return jsonedit.Delete(doc, "editor", "layerGrids", id)
		}
	}
	return doc, nil
}
