package worldedit

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/weakpixel/engine/support/jsonedit"
)

// RoomText returns the JSON object of the room id as the document writes
// it. A room has its own "objects", so the paths of document edits reach them:
// a host edits the room's objects with its document code on this text and
// writes the result back with [EditRoom]. The result is a copy.
func RoomText(doc []byte, id string) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	i, err := w.room(id)
	if err != nil {
		return nil, err
	}
	span, err := jsonedit.Find(doc, "rooms", i)
	if err != nil {
		return nil, fmt.Errorf("worldedit: %w", err)
	}
	return bytes.Clone(doc[span.Start:span.End]), nil
}

// EditRoom runs f on the text of the room id (as [RoomText] returns it) and
// puts what f returns in place of the room, byte for byte; the rest of the
// document keeps every byte. An error from f is returned as it is. f must
// not change the room's "id" ([RenameRoom] does that with its references),
// and the new world must validate. f may keep or modify the slice it gets.
func EditRoom(doc []byte, id string, f func(room []byte) ([]byte, error)) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	i, err := w.room(id)
	if err != nil {
		return nil, err
	}
	span, err := jsonedit.Find(doc, "rooms", i)
	if err != nil {
		return nil, fmt.Errorf("worldedit: %w", err)
	}
	room, err := f(bytes.Clone(doc[span.Start:span.End]))
	if err != nil {
		return nil, err
	}
	var head struct {
		ID *string `json:"id"`
	}
	if err := json.Unmarshal(room, &head); err != nil {
		return nil, fmt.Errorf("worldedit: room %q: the edited room is not a JSON object: %w", id, err)
	}
	if head.ID == nil || *head.ID != id {
		return nil, fmt.Errorf("worldedit: room %q: an edit of the room may not change its id (use RenameRoom)", id)
	}
	next := make([]byte, 0, len(doc)-(span.End-span.Start)+len(room))
	next = append(append(append(next, doc[:span.Start]...), room...), doc[span.End:]...)
	return done(next, nil)
}
