package worldedit

import (
	"errors"
	"fmt"
	"math"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/support/jsonedit"
)

// LayerShift is the new cellOrigin of a resized room's cells of one tile
// layer. It is what the level editor's room resize event carries.
type LayerShift struct {
	// Layer is the tile layer's id.
	Layer      string
	CellOrigin worldfile.Point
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
// In a world with a tile layer it must be whole tiles, or differ from the old
// position by whole tiles.
func MoveRoom(doc []byte, room string, pos worldfile.Vec) ([]byte, error) {
	return MoveRooms(doc, []RoomPosition{{Room: room, Position: pos}})
}

// RoomPosition is the new position of a room: its top-left corner, in world
// pixels.
type RoomPosition struct {
	Room     string
	Position worldfile.Vec
}

// MoveRooms sets the positions of several rooms as one change. Each follows
// the rule of [MoveRoom] for whole tiles, and no room is named twice.
func MoveRooms(doc []byte, moves []RoomPosition) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	if len(moves) == 0 {
		return nil, errors.New("worldedit: no room to move")
	}
	next, seen := doc, map[string]bool{}
	for _, m := range moves {
		i, err := w.room(m.Room)
		if err != nil {
			return nil, err
		}
		if seen[m.Room] {
			return nil, fmt.Errorf("worldedit: room %q is moved twice", m.Room)
		}
		seen[m.Room] = true
		if err := w.checkTiles(m.Room, "position", m.Position, w.f.Rooms[i].Position); err != nil {
			return nil, err
		}
		if next, err = set(next, m.Position, "rooms", i, "position"); err != nil {
			return done(nil, err)
		}
	}
	return done(next, nil)
}

// checkTiles refuses the value v ("position" or "size") of a room that is not
// whole tiles, in a world with a tile layer. An axis that differs from old by
// whole tiles is fine too: a room that is off the grid already (a file written
// by hand) can still be resized without moving what it holds between cells.
func (w *world) checkTiles(room, what string, v, old worldfile.Vec) error {
	if !w.f.HasTiles() {
		return nil
	}
	ok := func(v, old, tile float64) bool { return math.Mod(v, tile) == 0 || math.Mod(v-old, tile) == 0 }
	t := w.f.TileSize
	if ok(v.X, old.X, float64(t.X)) && ok(v.Y, old.Y, float64(t.Y)) {
		return nil
	}
	return fmt.Errorf("worldedit: the %s of room %q must be whole tiles of %dx%d, got %s", what, room, t.X, t.Y, v)
}

// CreateRoom appends the room id at pos with the given size, no content in
// any layer and no objects. The id must be new and not empty, and the size
// positive. In a world with a tile layer both must be whole tiles.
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
	if err := w.checkTiles(id, "position", pos, worldfile.Vec{}); err != nil {
		return nil, err
	}
	if err := w.checkTiles(id, "size", size, worldfile.Vec{}); err != nil {
		return nil, err
	}
	record, err := marshal(struct {
		ID       string        `json:"id"`
		Position worldfile.Vec `json:"position"`
		Size     worldfile.Vec `json:"size"`
		Objects  []struct{}    `json:"objects"`
	}{ID: id, Position: pos, Size: size, Objects: []struct{}{}})
	if err != nil {
		return nil, err
	}
	return done(jsonedit.Insert(doc, record, -1, "rooms"))
}

// ResizeRoom sets the room's position and size, the cellOrigin of the
// room's cells of each tile layer in layers, and each of edits, as one
// change. A resize of the left or top edge moves the room's corner; layers
// and edits then carry the shifts that keep the content where it is in the
// world (they are empty for the right and bottom edges). Cells shift by
// whole tiles only, so in a world with a tile layer the position and the size
// must be whole tiles, or differ from the old ones by whole tiles. The anchor
// of the room's camera block stays where it is in the world too. A shift of
// a layer the room has no cells in is skipped.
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
	if err := w.checkTiles(room, "position", pos, w.f.Rooms[ri].Position); err != nil {
		return nil, err
	}
	if err := w.checkTiles(room, "size", size, w.f.Rooms[ri].Size); err != nil {
		return nil, err
	}
	next, err := set(doc, pos, "rooms", ri, "position")
	if err == nil {
		next, err = set(next, size, "rooms", ri, "size")
	}
	if cam := r.Camera; err == nil && cam != nil && cam.Anchor != nil {
		// A static camera stays where it is in the world, like the content.
		was := w.f.Rooms[ri].Position
		next, err = set(next, worldfile.Vec{X: cam.Anchor.X + was.X - pos.X, Y: cam.Anchor.Y + was.Y - pos.Y}, "rooms", ri, "camera", "anchor")
	}
	for _, sh := range layers {
		if err != nil {
			break
		}
		if _, err = w.layerOf(sh.Layer, worldfile.KindTiles); err != nil {
			return nil, err
		}
		if _, has := r.Layers[sh.Layer]; has {
			next, err = set(next, sh.CellOrigin, "rooms", ri, "layers", sh.Layer, "cellOrigin")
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
