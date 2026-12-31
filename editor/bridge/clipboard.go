package bridge

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/weakpixel/engine/editor"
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
func (b *Bridge) pasteObjects(clip *editor.Clip) {
	if clip == nil {
		b.sendError(errors.New("paste: no clip"))
		return
	}
	if err := b.checkClipPrefabs(*clip); err != nil {
		b.sendError(fmt.Errorf("paste: %w", err))
		return
	}
	b.sendCreateAll("paste")(b.PasteObjects(*clip))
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
