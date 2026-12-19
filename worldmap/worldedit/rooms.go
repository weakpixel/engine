package worldedit

import (
	"errors"
	"fmt"

	"github.com/weakpixel/engine/jsonedit"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// LayerShift is the new placement of one map layer of a resized room: its
// cellOrigin (tile layers only) and its offset. It is what the level
// editor's room resize event carries.
type LayerShift struct {
	// Layer is the map layer's id in the room.
	Layer      string
	CellOrigin worldfile.Point
	Offset     worldfile.Vec
}

// ObjectEdit is the new value of one component of an object of a room.
type ObjectEdit struct {
	// ID is the object's id in the room. With Part, it is the id of the
	// prefab instance root.
	ID string
	// Part is set for an object of a multi-object prefab instance that is
	// not its root: the edit goes to "children.<Part>" of the instance's
	// record.
	Part string
	// Component is the component key, "Name" or "group.Name".
	Component string
	// JSON is the component's new value, or with Override the override.
	JSON []byte
	// Override is set for a prefab instance: JSON is the component's
	// override, and the empty object {} drops it.
	Override bool
}

// MoveRoom sets the room's position (its top-left corner, in world pixels).
func MoveRoom(doc []byte, room string, pos worldfile.Vec) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	i, err := w.room(room)
	if err != nil {
		return nil, err
	}
	return done(set(doc, pos, "rooms", i, "position"))
}

// CreateRoom appends the room id at pos with the given size and no map
// layers or objects. The id must be new and not empty, and the size
// positive.
func CreateRoom(doc []byte, id string, pos, size worldfile.Vec) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	switch {
	case id == "":
		return nil, errors.New("worldedit: a room needs an id")
	case size.X <= 0 || size.Y <= 0:
		return nil, fmt.Errorf("worldedit: the size of room %q must be positive, got %gx%g", id, size.X, size.Y)
	}
	if _, err := w.room(id); err == nil {
		return nil, fmt.Errorf("worldedit: the world already has a room %q", id)
	}
	record, err := marshal(struct {
		ID        string        `json:"id"`
		Position  worldfile.Vec `json:"position"`
		Size      worldfile.Vec `json:"size"`
		MapLayers []struct{}    `json:"mapLayers"`
		Objects   []struct{}    `json:"objects"`
	}{ID: id, Position: pos, Size: size, MapLayers: []struct{}{}, Objects: []struct{}{}})
	if err != nil {
		return nil, err
	}
	return done(jsonedit.Insert(doc, record, -1, "rooms"))
}

// ResizeRoom sets the room's position and size, the placement of each map
// layer in layers, and each of edits, as one change. A resize of the left or
// top edge moves the room's corner; layers and edits then carry the shifts
// that keep the content where it is in the world (they are empty for the
// right and bottom edges).
func ResizeRoom(doc []byte, room string, pos, size worldfile.Vec, layers []LayerShift, edits []ObjectEdit) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	r, ri, err := w.decoded(room)
	if err != nil {
		return nil, err
	}
	if size.X <= 0 || size.Y <= 0 {
		return nil, fmt.Errorf("worldedit: the size of room %q must be positive, got %gx%g", room, size.X, size.Y)
	}
	next, err := set(doc, pos, "rooms", ri, "position")
	if err == nil {
		next, err = set(next, size, "rooms", ri, "size")
	}
	for _, sh := range layers {
		if err != nil {
			break
		}
		var li int
		if li, err = mapLayer(r, sh.Layer); err != nil {
			return nil, err
		}
		if r.MapLayers[li].Kind == worldfile.KindTiles {
			next, err = set(next, sh.CellOrigin, "rooms", ri, "mapLayers", li, "cellOrigin")
		}
		if err == nil {
			next, err = set(next, sh.Offset, "rooms", ri, "mapLayers", li, "offset")
		}
	}
	for _, e := range edits {
		if err != nil {
			break
		}
		next, err = setComponent(next, r, ri, e)
	}
	return done(next, err)
}
