package room

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/tilemap"
	"github.com/weakpixel/engine/runtime/worldmap"
)

// This file keeps what the objects with [Remember] were like when their room
// was unloaded, and gives it to the engine when the room loads again
// (tilemap.SpawnOptions.Saved).

// memory is what the rooms remember. The zero value is ready to use.
type memory struct {
	// rooms are the saved objects by world key, room id and object id. What
	// it holds is never changed in place, because a room that loads reads it.
	rooms map[string]map[string]map[string]tilemap.SavedObject
	// savers add components to what every object remembers, by key.
	savers map[string]func(ecs.Entity) (json.RawMessage, error)
}

// watched is an object with [Remember] in a loaded room, which tells after the
// object's death that the room remembers it.
type watched struct {
	id     string
	entity ecs.Entity
}

// Forget makes every room forget what its objects with [Remember] were like,
// for a game that starts anew. The rooms that are loaded do not save their
// state anymore until they load again, so Forget right before a GoTo brings
// everything back.
func (r *Rooms) Forget() {
	r.memory.rooms = nil
	for i := range r.scroll.loaded {
		r.scroll.loaded[i].forget = true
	}
}

// ForgetRoom is [Rooms.Forget] for the room id of the current world.
func (r *Rooms) ForgetRoom(id string) {
	delete(r.memory.rooms[r.world], id)
	for i := range r.scroll.loaded {
		if l := &r.scroll.loaded[i]; l.id == id {
			l.forget = true
		}
	}
}

// forgetWorld forgets the rooms of world.
func (m *memory) forgetWorld(world string) { delete(m.rooms, world) }

// Memory returns what the rooms remember as JSON, for a save file. It
// includes the rooms that are loaded now, as they are. [Rooms.SetMemory]
// reads it. The form is not meant for other programs. The error names the
// objects whose state has no JSON form; the rest is in the result.
func (r *Rooms) Memory() ([]byte, error) {
	var errs []error
	for _, l := range r.scroll.loaded {
		errs = append(errs, r.saveRoom(l))
	}
	rooms := r.memory.rooms
	if rooms == nil {
		rooms = map[string]map[string]map[string]tilemap.SavedObject{}
	}
	data, err := json.Marshal(rooms)
	return data, errors.Join(append(errs, err)...)
}

// SetMemory replaces what the rooms remember with the result of an earlier
// [Rooms.Memory]. It counts for rooms that load from now on: call it before
// Start or GoTo. The rooms that are loaded do not save their state anymore.
// On an error nothing changes.
func (r *Rooms) SetMemory(data []byte) error {
	var rooms map[string]map[string]map[string]tilemap.SavedObject
	if err := json.Unmarshal(data, &rooms); err != nil {
		return fmt.Errorf("room: SetMemory: %w", err)
	}
	r.Forget()
	r.memory.rooms = rooms
	return nil
}

// RememberComponent adds the component key to what every object with
// [Remember] keeps: save returns the component of an entity as JSON, merged
// over the one in the world file when the object spawns again, or nil for
// nothing. It is for engine packages whose components hold state that the
// component does not show, as the script behaviors do; a game names
// components in Remember.Components.
func (r *Rooms) RememberComponent(key string, save func(ecs.Entity) (json.RawMessage, error)) {
	if r.memory.savers == nil {
		r.memory.savers = map[string]func(ecs.Entity) (json.RawMessage, error){}
	}
	r.memory.savers[key] = save
}

// saved returns what the room id of world remembers, for
// tilemap.SpawnOptions.Saved.
func (m *memory) saved(world, id string) map[string]tilemap.SavedObject { return m.rooms[world][id] }

// watch lists the objects of the room l that it has to remember.
func (r *Rooms) watch(l *game.Room) []watched {
	var out []watched
	for _, o := range l.Objects() {
		if !r.w.IsAlive(o.Entity) || !ecs.HasComp[Remember](r.w, o.Entity) || ecs.HasComp[Traveler](r.w, o.Entity) {
			continue
		}
		switch {
		case o.Part != "":
			r.reportOnce("part "+l.Path()+o.ID, fmt.Errorf("room: %s: object %s: Remember works on the root of a prefab, not on a part", l.Path(), o.ID))
		case o.ID == "":
			r.reportOnce("no id "+l.Path(), fmt.Errorf("room: %s: an object with Remember needs an id", l.Path()))
		default:
			out = append(out, watched{id: o.ID, entity: o.Entity})
		}
	}
	return out
}

// saveRoom stores the state of the objects that the loaded room l remembers.
// What it knew of objects that are not there stays: one that was deleted
// before the last visit is not among them.
func (r *Rooms) saveRoom(l loadedRoom) error {
	if !l.live || l.forget || l.room.Unloaded() || len(l.watched) == 0 {
		return nil
	}
	world := l.room.World()
	objs := maps.Clone(r.memory.saved(world, l.id))
	if objs == nil {
		objs = map[string]tilemap.SavedObject{}
	}
	var errs []error
	for _, o := range l.watched {
		if !r.w.IsAlive(o.entity) {
			// An editor replaces an object whose record changes during Play.
			o.entity = r.living(l.room, o.id)
		}
		if o.entity == (ecs.Entity{}) {
			objs[o.id] = tilemap.SavedObject{Gone: idsOf(l.room, o.id)}
			continue
		}
		rem := ecs.GetCompOrNil[Remember](r.w, o.entity)
		if rem == nil || r.Travels(o.entity) {
			continue
		}
		comps, err := r.saveComponents(l.room, o.entity, rem.Components)
		if err != nil {
			errs = append(errs, fmt.Errorf("room: %s: object %s: %w", l.room.Path(), o.id, err))
		}
		objs[o.id] = tilemap.SavedObject{Components: comps}
	}
	if r.memory.rooms == nil {
		r.memory.rooms = map[string]map[string]map[string]tilemap.SavedObject{}
	}
	if r.memory.rooms[world] == nil {
		r.memory.rooms[world] = map[string]map[string]tilemap.SavedObject{}
	}
	r.memory.rooms[world][l.id] = objs
	return errors.Join(errs...)
}

// save is saveRoom for a room of the director, with the problems reported.
func (r *Rooms) save(l *game.Room) {
	for _, o := range r.scroll.loaded {
		if o.room == l {
			if err := r.saveRoom(o); err != nil {
				r.report(err)
			}
		}
	}
}

// living returns the living object id of l, or the zero Entity.
func (r *Rooms) living(l *game.Room, id string) ecs.Entity {
	for _, o := range l.Objects() {
		if o.ID == id && r.w.IsAlive(o.Entity) {
			return o.Entity
		}
	}
	return ecs.Entity{}
}

// idsOf lists the object id of l and the parts of its prefab, which other
// objects may refer to.
func idsOf(l *game.Room, id string) []string {
	var out []string
	for _, o := range l.Objects() {
		if o.ID == id || strings.HasPrefix(o.ID, id+"/") {
			out = append(out, o.ID)
		}
	}
	return out
}

// saveComponents returns the components of en to remember, by key: those of
// the savers, and keys. It leaves out a component en does not have.
func (r *Rooms) saveComponents(l *game.Room, en ecs.Entity, keys []string) (map[string]json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	var errs []error
	add := func(key string, data json.RawMessage, err error) {
		if err != nil {
			errs = append(errs, fmt.Errorf("remember %s: %w", key, err))
		} else if data != nil {
			out[key] = data
		}
	}
	for _, key := range slices.Sorted(maps.Keys(r.memory.savers)) {
		data, err := r.memory.savers[key](en)
		add(key, data, err)
	}
	for _, key := range keys {
		if r.memory.savers[key] == nil {
			data, err := r.encode(l, en, key)
			add(key, data, err)
		}
	}
	return out, errors.Join(errs...)
}

// encode returns the component key of en as the world file would hold it.
func (r *Rooms) encode(l *game.Room, en ecs.Entity, key string) (json.RawMessage, error) {
	schemas := god.ObjectComponents(slices.Values([]string{key}))
	if len(schemas) == 0 {
		return nil, errors.New("unknown component")
	}
	v := r.w.GetCompOrNil(en, schemas[0].RuntimeID)
	if v == nil {
		return nil, nil
	}
	if t, ok := v.(*gfx.Transform); ok && worldmap.InRoomSpace(r.w, en) {
		moved := *t
		moved.Pos = moved.Pos.Sub(l.Bounds().Min)
		v = &moved
	}
	data, err := god.EncodeComponent(r.w, schemas[0], v, god.ObjectRefs(l.Objects()))
	if err != nil || !worldmap.Draws(key) {
		return data, err
	}
	// A spawned object has the render layer of its world layer's band, the
	// file an offset in it. The file's stays.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	delete(fields, "Layer")
	return json.Marshal(fields)
}

// stopSaving keeps the room l from saving its state again when it unloads.
func (r *Rooms) stopSaving(l *game.Room) {
	for i := range r.scroll.loaded {
		if r.scroll.loaded[i].room == l {
			r.scroll.loaded[i].forget = true
		}
	}
}
