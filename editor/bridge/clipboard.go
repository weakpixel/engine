package bridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/gfx"
)

// copyObjects answers "copy" with "copied", or with nothing when ids names no
// object.
func (b *Bridge) copyObjects(ids []string) {
	clip, err := b.CopyObjects(ids...)
	if err != nil {
		b.sendError(fmt.Errorf("copy: %w", err))
		return
	}
	if len(clip.Objects) == 0 {
		return
	}
	msg := copiedMsg{Type: "copied", Clip: clip}
	for _, o := range clip.Objects {
		msg.IDs = append(msg.IDs, o.ID)
	}
	b.send(msg)
}

// pasteObjects answers "paste" with "createAll".
func (b *Bridge) pasteObjects(m inbound) {
	if m.Clip == nil {
		b.sendError(errors.New("paste: no clip"))
		return
	}
	if err := b.checkClipPrefabs(*m.Clip); err != nil {
		b.sendError(fmt.Errorf("paste: %w", err))
		return
	}
	if m.At != nil {
		b.sendCreateAll("paste")(b.PasteObjectsAt(*m.Clip, b.windowPoint(*m.At)))
		return
	}
	b.sendCreateAll("paste")(b.PasteObjects(*m.Clip))
}

// pasteRooms answers "pasteRooms" with "roomsCopy".
func (b *Bridge) pasteRooms(m inbound) {
	if m.At != nil {
		b.sendRoomsCopy("paste")(b.PasteRoomsAt(b.windowPoint(*m.At), m.Rooms...))
		return
	}
	b.sendRoomsCopy("paste")(b.PasteRooms(m.Rooms...))
}

// sendRoomsCopy returns the function that asks the host for copies, or reports
// err; without copies it sends nothing.
func (b *Bridge) sendRoomsCopy(what string) func(copies []editor.RoomCopy, err error) {
	return func(copies []editor.RoomCopy, err error) {
		if err != nil {
			b.sendError(fmt.Errorf("%s: %w", what, err))
			return
		}
		if len(copies) == 0 {
			return
		}
		msg := roomsCopyMsg{Type: "roomsCopy"}
		for _, c := range copies {
			msg.Copies = append(msg.Copies, roomCopy{Room: c.Room, ID: c.ID, Position: vec{c.Position.X, c.Position.Y}})
		}
		b.send(msg)
	}
}

// windowPoint is the world position of a point in window pixels.
func (b *Bridge) windowPoint(p vec) gfx.Vec2 {
	return b.WindowToWorld(image.Pt(int(math.Round(float64(p.X))), int(math.Round(float64(p.Y)))))
}

// duplicateObjects answers "duplicate" with "createAll".
func (b *Bridge) duplicateObjects(ids []string) {
	b.sendCreateAll("duplicate")(b.DuplicateObjects(ids...))
}

// checkClipPrefabs loads the prefabs of clip's instances and reports one that
// is missing, or that would make a cycle in the open prefab: the document
// would not load with it.
func (b *Bridge) checkClipPrefabs(clip editor.Clip) error {
	if b.Document() == nil {
		return nil // PasteObjects says so
	}
	checked := map[string]bool{"": true}
	for _, o := range clip.Objects {
		if checked[o.Prefab] {
			continue
		}
		checked[o.Prefab] = true
		h, err := loadPrefab(b, o.Prefab)
		if err != nil {
			return err
		}
		if err := b.CheckNesting(b.Engine().Stores().Prefabs().Get(h).Types()); err != nil {
			return err
		}
	}
	return nil
}

// sendCreateAll returns the function that asks the host to append objs to the
// document, or reports err; without objects it sends nothing.
func (b *Bridge) sendCreateAll(what string) func(objs []json.RawMessage, err error) {
	return func(objs []json.RawMessage, err error) {
		switch {
		case err != nil:
			b.sendError(fmt.Errorf("%s: %w", what, err))
		case len(objs) > 0:
			b.send(createAllMsg{Type: "createAll", Room: b.OpenRoom(), Objects: objs})
		}
	}
}
