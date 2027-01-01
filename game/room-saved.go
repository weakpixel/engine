package game

import (
	"encoding/json"
	"fmt"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/tilemap"
)

// savedDocument returns the GOD document of room with the saved components
// merged over those of its objects. It leaves room, which other readers of
// the world share, as it is. Object i stays entry i of the document.
func savedDocument(room *worldfile.Room, saved map[string]tilemap.SavedObject) ([]byte, error) {
	if len(saved) == 0 {
		return room.Document(), nil
	}
	changed := worldfile.Room{Objects: make([]worldfile.Object, len(room.Objects))}
	copy(changed.Objects, room.Objects)
	for i := range changed.Objects {
		o := &changed.Objects[i]
		comps := saved[o.ID].Components
		if o.ID == "" || len(comps) == 0 {
			continue
		}
		patch, err := json.Marshal(map[string]any{"components": comps})
		if err != nil {
			return nil, fmt.Errorf("saved state of object %s: %w", o.ID, err)
		}
		if o.Record, err = god.MergePatch(o.Record, patch); err != nil {
			return nil, fmt.Errorf("saved state of object %s: %w", o.ID, err)
		}
	}
	return changed.Document(), nil
}
