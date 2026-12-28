package editor

import (
	"maps"
	"slices"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/runtime/hierarchy"
)

// OutlineObject is one object of the open document as a host's outline
// shows it: what it is, where it hangs and on which layer.
type OutlineObject struct {
	// ID, Prefab and Part are those of the document object (see
	// [god.Object]).
	ID, Prefab, Part string
	// Layer is the "layer" of the object's record in the open room of a
	// world; a part of a prefab instance has its root's. It is "" outside
	// a world.
	Layer string
	// Parent is the id of the document object the object's Parent
	// component points at. It is "" for an object without a Parent, or
	// whose parent entity is not an object of the document (gone, or an
	// entity the game made itself).
	Parent string
	// Components are the keys of the object's components as last applied,
	// prefab instances expanded, sorted.
	Components []string
}

// OutlineObjects returns the objects of the open document in document
// order, nil when none is open. It reads the live Parent components, so a
// parent the game deleted during Play reads as none. Cost: one pass over
// the objects; it allocates the result and an entity index.
func (s *Session) OutlineObjects() []OutlineObject {
	if len(s.order) == 0 {
		return nil
	}
	w := s.e.World()
	ids := make(map[ecs.Entity]string, len(s.order))
	for _, id := range s.order {
		if o := s.objs[id]; o != nil {
			ids[o.entity] = id
		}
	}
	out := make([]OutlineObject, 0, len(s.order))
	for _, id := range s.order {
		o := s.objs[id]
		if o == nil {
			continue
		}
		oo := OutlineObject{ID: id, Prefab: o.prefab, Part: o.part, Components: slices.Sorted(maps.Keys(o.comps))}
		if s.world != nil {
			oo.Layer = s.world.layers[o.root]
		}
		if w.IsAlive(o.entity) {
			if p := ecs.GetCompOrNil[hierarchy.Parent](w, o.entity); p != nil {
				oo.Parent = ids[p.Entity]
			}
		}
		out = append(out, oo)
	}
	return out
}
