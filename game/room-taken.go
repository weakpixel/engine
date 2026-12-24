package game

import (
	"bytes"
	"slices"
	"strings"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/god"
	"github.com/weakpixel/engine/worldmap/worldfile"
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

// takeRecord notes that rec of the room path is out.
func (e *Engine) takeRecord(path string, rec takenRecord) {
	if e.taken == nil {
		e.taken = map[string][]takenRecord{}
	}
	e.taken[path] = append(e.taken[path], rec)
}

// recordsToSpawn returns the records of rm that are not out, the GOD document
// that spawns them (nil for a room without objects) and the entities of the
// others by id.
func (e *Engine) recordsToSpawn(rm *Room) (records []spawnedRecord, doc []byte, existing map[string]ecs.Entity) {
	r := rm.world
	if r.doc == nil {
		return nil, nil, nil
	}
	taken := slices.DeleteFunc(e.taken[rm.path], func(t takenRecord) bool { return !e.world.IsAlive(t.owner) })
	if len(taken) == 0 {
		delete(e.taken, rm.path)
	} else {
		e.taken[rm.path] = taken
	}
	existing = map[string]ecs.Entity{}
	var rest worldfile.Room
	for i := range r.room.Objects {
		rec := spawnedRecord{index: i, object: &r.room.Objects[i]}
		if j := slices.IndexFunc(taken, func(t takenRecord) bool { return t.same(rec) }); j >= 0 {
			for id, en := range taken[j].ids {
				existing[id] = en
			}
			continue
		}
		records = append(records, rec)
		rest.Objects = append(rest.Objects, *rec.object)
	}
	if len(records) == len(r.room.Objects) {
		return records, r.doc, nil
	}
	return records, rest.Document(), existing
}
