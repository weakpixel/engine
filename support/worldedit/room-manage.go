package worldedit

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/support/jsonedit"
)

// exitComponent is the component key of a room exit (room.Exit). Its
// "Target" names a room of this world when its "World" is empty.
const exitComponent = "RoomExit"

// ExitRef names a room exit: the RoomExit component of an object of a room,
// or of the part Part of a prefab instance.
type ExitRef struct {
	Room string
	// Object is the object's id, "[i]" (its index) when it has none.
	Object string
	// Part is the part of a prefab instance whose RoomExit it is, "" for
	// the object's own.
	Part string
}

// exitAt is an exit that targets a room, with the path of its "Target".
type exitAt struct {
	ref  ExitRef
	path []any
}

// exitsTo returns every RoomExit of the world whose Target is one of ids
// and whose World is empty (this world), in document order. Exits inside
// those rooms themselves are included.
func (w *world) exitsTo(ids ...string) ([]exitAt, error) {
	var out []exitAt
	for ri, ref := range w.f.Rooms {
		r, err := w.f.Room(ref.ID)
		if err != nil {
			return nil, fmt.Errorf("worldedit: %w", err)
		}
		for oi, o := range r.Objects {
			var rec struct {
				Components map[string]json.RawMessage            `json:"components"`
				Children   map[string]map[string]json.RawMessage `json:"children"`
			}
			if json.Unmarshal(o.Record, &rec) != nil {
				continue
			}
			base := []any{"rooms", ri, "objects", oi}
			name := objectName(o.ID, oi)
			if targets(rec.Components[exitComponent], ids) {
				out = append(out, exitAt{ExitRef{ref.ID, name, ""}, append(slices.Clone(base), "components", exitComponent, "Target")})
			}
			parts := make([]string, 0, len(rec.Children))
			for p := range rec.Children {
				parts = append(parts, p)
			}
			slices.Sort(parts)
			for _, p := range parts {
				if targets(rec.Children[p][exitComponent], ids) {
					out = append(out, exitAt{ExitRef{ref.ID, name, p}, append(slices.Clone(base), "children", p, exitComponent, "Target")})
				}
			}
		}
	}
	return out, nil
}

// targets reports whether the RoomExit value raw goes to one of the
// rooms ids of this world.
func targets(raw json.RawMessage, ids []string) bool {
	if raw == nil {
		return false
	}
	var e struct {
		Target string `json:"Target"`
		World  string `json:"World"`
	}
	return json.Unmarshal(raw, &e) == nil && slices.Contains(ids, e.Target) && e.World == ""
}

// SetRoomName sets the display name of the room id; "" removes it.
func SetRoomName(doc []byte, id, name string) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	i, err := w.room(id)
	if err != nil {
		return nil, err
	}
	if name == "" {
		return done(remove(doc, "rooms", i, "name"))
	}
	return done(set(doc, name, "rooms", i, "name"))
}

// SetDefaultRoom makes the room id the world's "defaultRoom", the room a
// game enters when it names none.
func SetDefaultRoom(doc []byte, id string) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	if _, err := w.room(id); err != nil {
		return nil, err
	}
	return done(set(doc, id, "defaultRoom"))
}

// RenameRoom changes the id of the room id to newID, which must be new and
// not empty, and rewrites the references to it inside the world: the
// "defaultRoom" and the Target of every RoomExit (also of prefab instance
// parts) whose World is empty. References from other world documents and
// from components other than RoomExit are left: finding them needs the
// other files or the component schemas.
func RenameRoom(doc []byte, id, newID string) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	i, err := w.room(id)
	if err != nil {
		return nil, err
	}
	switch {
	case newID == "":
		return nil, errors.New("worldedit: a room needs an id")
	case newID == id:
		return doc, nil
	}
	if _, err := w.room(newID); err == nil {
		return nil, fmt.Errorf("worldedit: the world already has a room %q", newID)
	}
	exits, err := w.exitsTo(id)
	if err != nil {
		return nil, err
	}
	next, err := set(doc, newID, "rooms", i, "id")
	if err == nil && w.f.DefaultRoom == id {
		next, err = set(next, newID, "defaultRoom")
	}
	for _, e := range exits {
		if err != nil {
			break
		}
		next, err = set(next, newID, e.path...)
	}
	return done(next, err)
}

// DeleteRoom removes the room id with its map layers and objects. The last
// room of a world is not deleted. When "defaultRoom" names the room it
// moves to the first room left. The exits of other rooms that still go to
// the room are returned and left as they are, so a host can name them when
// it asks to confirm; the editor reports them as unknown targets.
func DeleteRoom(doc []byte, id string) ([]byte, []ExitRef, error) {
	return DeleteRooms(doc, []string{id})
}

// DeleteRooms is [DeleteRoom] for several rooms as one change; naming a room
// twice is the same as once. At least one room of the world stays. The exits
// returned are those of the rooms that stay.
func DeleteRooms(doc []byte, ids []string) ([]byte, []ExitRef, error) {
	w, err := open(doc)
	if err != nil {
		return nil, nil, err
	}
	if len(ids) == 0 {
		return nil, nil, errors.New("worldedit: no room to delete")
	}
	var at []int
	for _, id := range ids {
		i, err := w.room(id)
		if err != nil {
			return nil, nil, err
		}
		at = append(at, i)
	}
	slices.Sort(at)
	at = slices.Compact(at)
	switch {
	case len(w.f.Rooms) == 1:
		return nil, nil, fmt.Errorf("worldedit: room %q is the world's only room", ids[0])
	case len(at) == len(w.f.Rooms):
		return nil, nil, errors.New("worldedit: a world keeps at least one room")
	}
	exits, err := w.exitsTo(ids...)
	if err != nil {
		return nil, nil, err
	}
	var dangling []ExitRef
	for _, e := range exits {
		if !slices.Contains(ids, e.ref.Room) {
			dangling = append(dangling, e.ref)
		}
	}
	next := doc
	for _, i := range slices.Backward(at) { // from the end, so the indices before stay right
		if next, err = jsonedit.Delete(next, "rooms", i); err != nil {
			return nil, nil, fmt.Errorf("worldedit: %w", err)
		}
	}
	if slices.Contains(ids, w.f.DefaultRoom) {
		stays := slices.IndexFunc(w.f.Rooms, func(r worldfile.RoomRef) bool { return !slices.Contains(ids, r.ID) })
		next, err = set(next, w.f.Rooms[stays].ID, "defaultRoom")
	}
	if next, err = done(next, err); err != nil {
		return nil, nil, err
	}
	return next, dangling, nil
}

// DuplicateRoom appends a copy of the room id as newID at pos (its top-left
// corner in world pixels). The copy keeps the text of the room's name, map
// layers and objects: their ids are per room, so they stay, and its exits
// go where the original's go. In a world with a tile layer pos must be whole
// tiles.
func DuplicateRoom(doc []byte, id, newID string, pos worldfile.Vec) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	if newID == "" {
		return nil, errors.New("worldedit: a room needs an id")
	}
	if _, err := w.room(newID); err == nil {
		return nil, fmt.Errorf("worldedit: the world already has a room %q", newID)
	}
	if err := w.checkTiles(newID, "position", pos, worldfile.Vec{}); err != nil {
		return nil, err
	}
	room, err := RoomText(doc, id)
	if err != nil {
		return nil, err
	}
	room, err = set(room, newID, "id")
	if err == nil {
		room, err = set(room, pos, "position")
	}
	if err != nil {
		return done(nil, err)
	}
	return done(appendRaw(doc, room, len(w.f.Rooms)-1))
}

// RoomCopy names a copy for [DuplicateRooms]: of the room Room, with the id ID
// and its top-left corner at Position.
type RoomCopy struct {
	Room, ID string
	Position worldfile.Vec
}

// DuplicateRooms is [DuplicateRoom] for several rooms as one change, except
// that the exits among them follow the copies: an exit of a copy that led to
// one of the copied rooms, its own too, leads to the copy of that room. A room
// is copied at most once per call.
func DuplicateRooms(doc []byte, copies []RoomCopy) ([]byte, error) {
	if len(copies) == 0 {
		return nil, errors.New("worldedit: no room to copy")
	}
	next := doc
	made := make(map[string]string, len(copies)) // the copy of each room
	for _, c := range copies {
		if _, ok := made[c.Room]; ok {
			return nil, fmt.Errorf("worldedit: room %q is copied twice", c.Room)
		}
		var err error
		if next, err = DuplicateRoom(next, c.Room, c.ID, c.Position); err != nil {
			return nil, err
		}
		made[c.Room] = c.ID
	}
	w, err := open(next)
	if err != nil {
		return nil, err
	}
	for _, c := range copies {
		exits, err := w.exitsTo(c.Room)
		if err != nil {
			return nil, err
		}
		for _, e := range exits {
			if !slices.ContainsFunc(copies, func(c RoomCopy) bool { return c.ID == e.ref.Room }) {
				continue
			}
			// Setting a value moves no path, so those found before stay right.
			if next, err = set(next, c.ID, e.path...); err != nil {
				return done(nil, err)
			}
		}
	}
	return next, nil
}

// appendRaw puts room after the last room (index last) as it is written,
// separated as the last room is from what comes before it. jsonedit.Insert
// would lay the copy out again in the document's style; a duplicate keeps
// the original's.
func appendRaw(doc, room []byte, last int) ([]byte, error) {
	span, err := jsonedit.Find(doc, "rooms", last)
	if err != nil {
		return nil, err
	}
	lead := span.Start
	for lead > 0 && (doc[lead-1] == ' ' || doc[lead-1] == '\t' || doc[lead-1] == '\n' || doc[lead-1] == '\r') {
		lead--
	}
	sep := doc[lead:span.Start]
	if len(sep) == 0 {
		sep = []byte(" ")
	}
	next := make([]byte, 0, len(doc)+len(sep)+len(room)+1)
	next = append(next, doc[:span.End]...)
	next = append(append(append(next, ','), sep...), room...)
	return append(next, doc[span.End:]...), nil
}
