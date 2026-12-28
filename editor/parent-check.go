package editor

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/weakpixel/engine/runtime/prefab"
)

// checkParents rejects a document whose Parent links the World cannot hold,
// before anything is decoded, so that the document stays as it was:
//
//   - an object attached to itself, directly or through other objects: the
//     hierarchy stage would panic on the cycle;
//   - in a prefab stage, an object that does not reach the root (the first
//     object) through Parent: the prefab would not load
//     ([prefab.Unattached]), and the hierarchy stage would delete an object
//     whose Parent names no entity, leaving nothing to inspect and fix.
//
// docs are expanded: an instance's parts name their parent by qualified id.
// A Parent the codec cannot read is left to the codec to report. Errors name
// the object as objects[i] (id), and the Parent component when the object
// has one, so a host can show them on the field.
func (s *Session) checkParents(docs []docObject) error {
	ids := make([]string, len(docs))
	index := make(map[string]int, len(docs))
	parent := make(map[string]string, len(docs))
	for i, d := range docs {
		ids[i], index[d.ID] = d.ID, i
		raw, ok := d.Components[ParentKey]
		if !ok {
			continue
		}
		var p struct{ Entity *string }
		if json.Unmarshal(raw, &p) == nil && p.Entity != nil {
			parent[d.ID] = *p.Entity
		}
	}
	var errs []error
	for i, d := range docs {
		if onCycle(d.ID, parent, index) {
			errs = append(errs, fmt.Errorf("objects[%d] (%s): %s: object %q is attached to itself", i, d.ID, ParentKey, d.ID))
		}
	}
	if s.cfg.Stage != nil {
		for _, id := range prefab.Unattached(ids, parent) {
			i := index[id]
			if _, ok := docs[i].Components[ParentKey]; ok {
				errs = append(errs, fmt.Errorf("objects[%d] (%s): %s: object %q is not attached to the root %q", i, id, ParentKey, id, ids[0]))
			} else {
				errs = append(errs, fmt.Errorf("objects[%d] (%s): object %q is not attached to the root %q (no %s)", i, id, id, ids[0], ParentKey))
			}
		}
	}
	return errors.Join(errs...)
}

// onCycle reports whether following parent from id, through objects of the
// document (index), comes back to id.
func onCycle(id string, parent map[string]string, index map[string]int) bool {
	at := id
	for range len(index) {
		next, ok := parent[at]
		if !ok {
			return false
		}
		if _, ok := index[next]; !ok {
			return false
		}
		if next == id {
			return true
		}
		at = next
	}
	return false
}
