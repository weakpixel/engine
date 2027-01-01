package game

import (
	"bytes"
	"maps"
	"slices"
	"strings"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/runtime/god"
)

// This file keeps track of objects that left their room alive (the hero
// that walked into the next room), so that loading the room again does not
// spawn a second one.

// spawnedRecord is an object record of a room and its place in the room's
// list.
type spawnedRecord struct {
	index  int
	object *worldfile.Object
}

// same reports whether other is this record in another load of the room: by
// id, or for a record without one by its place and its text.
func (s spawnedRecord) same(other spawnedRecord) bool {
	if s.object.ID != "" || other.object.ID != "" {
		return s.object.ID == other.object.ID
	}
	return s.index == other.index && bytes.Equal(s.object.Record, other.object.Record)
}

// takenRecord is a record whose object was taken out of its room.
type takenRecord struct {
	spawnedRecord
	// owner is the entity that must be alive for the record to stay out.
	owner ecs.Entity
	// ids are the entities of the record's objects (the root and, for a
	// prefab instance, its parts) by their document ids.
	ids map[string]ecs.Entity
}

// TakeObjects takes the objects with the entities ents out of the room:
// UnloadRoom keeps them, and as long as owner is alive, loading the room
// again does not spawn their records. A reference to such an object, from
// another object of the room, then resolves to the entity that was taken.
// Entities that are not objects of the room are ignored. A prefab instance
// stays out as a whole when its root is among ents.
//
// The room director calls it for a traveler (the owner) and what hangs on
// it. After owner's death the room spawns the records again.
func (r *Room) TakeObjects(owner ecs.Entity, ents ...ecs.Entity) {
	if r.world != nil {
		for _, en := range ents {
			if rec, ok := r.world.records[en]; ok {
				delete(r.world.records, en)
				r.world.e.takeRecord(r.path, takenRecord{spawnedRecord: rec, owner: owner, ids: r.idsOf(rec.object.ID)})
			}
		}
	}
	if r.world != nil {
		r.world.screen = slices.DeleteFunc(r.world.screen, func(en ecs.Entity) bool {
			if !slices.Contains(ents, en) {
				return false
			}
			if w := r.world.e.world; w.IsAlive(en) {
				setScreenHidden(w, en, false) // no longer tied to this room
			}
			return true
		})
	}
	r.objects = slices.DeleteFunc(slices.Clone(r.objects), func(o god.Object) bool { return slices.Contains(ents, o.Entity) })
}

// idsOf returns the entities of the object id and of its prefab parts by
// their ids; nothing for "".
func (r *Room) idsOf(id string) map[string]ecs.Entity {
	if id == "" {
		return nil
	}
	ids := map[string]ecs.Entity{}
	for _, o := range r.objects {
		if o.ID == id || strings.HasPrefix(o.ID, id+"/") {
			ids[o.ID] = o.Entity
		}
	}
	return ids
}

// TakenObjects returns the living objects with the document id id that
// [Room.TakeObjects] took out of their rooms, such as a hero that walked into
// another room, or a part "hero/sword" of it. Objects of different rooms can
// have the same id; they come in the order of their worlds and rooms. An
// object that is in the list of a room is not one of them. It searches all
// taken objects, so it is for tests and tools.
func (e *Engine) TakenObjects(id string) []ecs.Entity {
	var out []ecs.Entity
	for _, path := range slices.Sorted(maps.Keys(e.taken)) {
		for _, t := range e.taken[path] {
			if en, ok := t.ids[id]; ok && e.world.IsAlive(en) && !slices.Contains(out, en) {
				out = append(out, en)
			}
		}
	}
	return out
}

// takeRecord notes that rec of the room path is out.
func (e *Engine) takeRecord(path string, rec takenRecord) {
	if e.taken == nil {
		e.taken = map[string][]takenRecord{}
	}
	e.taken[path] = append(e.taken[path], rec)
}

// recordsToSpawn returns the records of rm that are not out, the indexes of
// the others and their entities by id, the zero entity for an object the room
// remembers as deleted.
func (e *Engine) recordsToSpawn(rm *Room) (records []spawnedRecord, out map[int]bool, existing map[string]ecs.Entity) {
	r := rm.world
	if rm.opts.Fresh {
		delete(e.taken, rm.path)
	}
	taken := slices.DeleteFunc(e.taken[rm.path], func(t takenRecord) bool { return !e.world.IsAlive(t.owner) })
	if len(taken) == 0 {
		delete(e.taken, rm.path)
	} else {
		e.taken[rm.path] = taken
	}
	out, existing = map[int]bool{}, map[string]ecs.Entity{}
	for i := range r.room.Objects {
		rec := spawnedRecord{index: i, object: &r.room.Objects[i]}
		if j := slices.IndexFunc(taken, func(t takenRecord) bool { return t.same(rec) }); j >= 0 {
			for id, en := range taken[j].ids {
				existing[id] = en
			}
			out[i] = true
			continue
		}
		if gone := r.saved[rec.object.ID].Gone; rec.object.ID != "" && len(gone) > 0 {
			for _, id := range gone {
				existing[id] = ecs.Entity{}
			}
			out[i] = true
			continue
		}
		records = append(records, rec)
	}
	return records, out, existing
}
