package worldedit

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/weakpixel/engine/jsonedit"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// Removed lists what [DeleteLayer] took out of the rooms.
type Removed struct {
	Rooms []RoomRemoved
}

// RoomRemoved is what one room lost: the ids of its objects (the object's
// index in brackets when it has no id) and of its map layers.
type RoomRemoved struct {
	Room      string
	Objects   []string
	MapLayers []string
}

// DeleteLayer removes the layer id and its content: in every room the
// objects and the map layers drawn in it, and every object attached to a
// removed object through its Parent, whatever its layer, because a Parent
// naming a missing object stops the room from loading. It also removes
// editor.defaultLayer when it names the layer, and its editor.layerGrids
// entry. Data-only map layers stay. Removed lists what went.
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
		var maps []int
		for j, l := range r.MapLayers {
			if l.Layer == id {
				maps = append(maps, j)
			}
		}
		if len(objects) == 0 && len(maps) == 0 {
			continue
		}
		rr := RoomRemoved{Room: ref.ID}
		for _, j := range slices.Backward(objects) {
			if next, err = jsonedit.Delete(next, "rooms", ri, "objects", j); err != nil {
				return nil, Removed{}, fmt.Errorf("worldedit: %w", err)
			}
		}
		for _, j := range objects {
			rr.Objects = append(rr.Objects, objectName(r.Objects[j].ID, j))
		}
		for _, j := range slices.Backward(maps) {
			if next, err = jsonedit.Delete(next, "rooms", ri, "mapLayers", j); err != nil {
				return nil, Removed{}, fmt.Errorf("worldedit: %w", err)
			}
		}
		for _, j := range maps {
			rr.MapLayers = append(rr.MapLayers, r.MapLayers[j].ID)
		}
		gone.Rooms = append([]RoomRemoved{rr}, gone.Rooms...)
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
