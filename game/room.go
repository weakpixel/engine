package game

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/hierarchy"
	"github.com/weakpixel/engine/runtime/prefab"
	"github.com/weakpixel/engine/runtime/tilemap"
	"github.com/weakpixel/engine/runtime/worldmap"
)

// Room is a loaded room of a native world ([Engine.LoadRoom]): its tile map,
// its Game Objects and the asset scope that holds the assets of both. A tool
// can also hold a document of Game Objects alone in one
// ([Engine.LoadDocument]); such a room has no world and no map.
type Room struct {
	path    string
	name    string
	scope   *asset.Scope
	objects []god.Object
	// owner is the scene that loaded the room, nil for the root's; its
	// entities are recorded for Engine.SceneOf as they spawn.
	owner *Scene

	opts    tilemap.SpawnOptions
	tiles   RoomMap
	bounds  gfx.Rect
	spawned bool
	// err is why the room did not spawn.
	err error

	// world is the part of a room of a native world, nil for a document.
	world *worldRoom

	// Rooms inside a library package: the hold of the package's packs, and
	// whether they are mounted and the room's assets started to load.
	load    *library.Load
	started bool

	// doc is a document waiting for its prefabs, nil once it spawned.
	doc *pendingDoc

	// effects is set once the room may show its own values of the layer
	// effects: it spawned without KeepEffects, or ApplyRoomEffects picked it.
	effects bool

	// replaces is the spawned room that shows until this one settles
	// ([Engine.ReplaceRoomData]), nil for none.
	replaces *Room
}

// pendingDoc is a document whose prefabs are still loading.
type pendingDoc struct {
	data    []byte
	prefabs []prefab.Handle
}

// RoomMap is the spawned tile map of a room.
type RoomMap struct {
	// Handle is the map's handle; read it with tilemap.MapStoreOf.
	Handle tilemap.MapHandle
	// Pos is the world position of the map's top-left corner.
	Pos gfx.Vec2
	// Layers are the map's layer entities, in draw order.
	Layers []ecs.Entity
}

// Unloaded reports whether the room was unloaded ([Engine.UnloadRoom],
// directly or by the pop of its scene). Path is then the only other method
// that may be called.
func (r *Room) Unloaded() bool { return r.scope == nil }

// Path returns "<world key>#<room id>", without the "#" part until the world
// is Ready for a load of the default room, and the name given to
// [Engine.LoadDocument] for a document.
func (r *Room) Path() string { return r.path }

// Name returns the optional "name" of the room, a label for editors: "" when
// it has none, before the world is Ready and after UnloadRoom. Names are not
// unique and nothing looks rooms up by them.
func (r *Room) Name() string { return r.name }

// World returns the key of the room's world ("forest.world.json"), "" for a
// document.
func (r *Room) World() string {
	if r.world == nil {
		return ""
	}
	return r.world.ref.key
}

// ID returns the room's id in its world: "" for a document, and until the
// world is Ready for a load of the default room.
func (r *Room) ID() string {
	if r.world == nil {
		return ""
	}
	return r.world.id
}

// Objects returns the room's spawned Game Objects, in document order.
func (r *Room) Objects() []god.Object { return r.objects }

// SetObjects replaces the room's object list, for tools that create and
// delete a room's objects in place (an editor applying a changed document):
// [Engine.UnloadRoom] deletes the entities listed here. The room keeps
// objs; the caller must not change it afterwards.
func (r *Room) SetObjects(objs []god.Object) { r.objects = objs }

// Scope returns the asset scope that holds the room's assets; nil after
// [Engine.UnloadRoom]. Tools that decode more components for the room
// resolve their asset keys into it (resolver.Resolver.SetScope).
func (r *Room) Scope() *asset.Scope { return r.scope }

// Map returns the room's tile map and its layer entities. It is the zero
// RoomMap until [Room.Spawned], and for a document.
func (r *Room) Map() RoomMap { return r.tiles }

// Bounds returns the room's rectangle in the world. It is the zero Rect
// until [Room.Spawned], and for a document.
func (r *Room) Bounds() gfx.Rect { return r.bounds }

// WorldFile returns the decoded document of the room's world, of the world's
// latest version (a reload replaces it): the other rooms' places and
// settings, for code that decides which of them to load. It is read-only,
// nil until [Room.Spawned] and for a document, and allocates nothing but
// once after a reload.
func (r *Room) WorldFile() *worldfile.File {
	if r.world == nil || !r.spawned {
		return nil
	}
	_, f := r.world.e.currentRoom(r.world)
	return f
}

// TileAt returns the tile at the world position pos on the tile layer layer
// (a world layer id), for its class and custom properties. ok is false for a
// layer that is no tile layer of the world, an empty cell, a position outside
// the room and a room that has not spawned. The layer's offset is taken into
// account, its parallax is not.
//
// The tile is read-only and valid until the next asset.Server.Update. It
// allocates nothing; layers are found by a scan of their names.
func (r *Room) TileAt(layer string, pos gfx.Vec2) (tile *tilemap.Tile, ok bool) {
	if r.world == nil || !r.spawned {
		return nil, false
	}
	m := r.world.e.Stores().Maps().Get(r.tiles.Handle)
	l, ok := m.LayerByName(layer)
	if !ok {
		return nil, false
	}
	id, _, ok := m.CellAt(l, pos.Sub(r.tiles.Pos))
	if !ok {
		return nil, false
	}
	return m.Tile(id)
}

// Spawned reports whether the room's entities exist: from the tick on in
// which its world, map and prefabs are Ready. A room that failed never
// spawns: check [Room.Err].
func (r *Room) Spawned() bool { return r.spawned }

// Progress returns how many of the room's assets are ready and how many it
// references; use it for a loading bar. A room whose package is packed
// counts the packs first (see library.Load.Progress).
func (r *Room) Progress() (ready, total int) {
	if r.load != nil && !r.started {
		return r.load.Progress()
	}
	return r.scope.Progress()
}

// Done reports whether every asset of the room is ready (or failed). A
// room is not done before it has spawned, and it is done when it cannot
// spawn: the packs of its package or its world failed.
func (r *Room) Done() bool {
	if r.load != nil && !r.started {
		return r.load.Done() && r.load.Err() != nil
	}
	if r.world != nil && !r.spawned && r.err == nil {
		// The room's assets are known once its world and its objects are
		// read; until then its scope may look done.
		return false
	}
	return r.scope.Done()
}

// Err returns why the room did not spawn (an unreadable or invalid world, a
// failed prefab, failed packs) joined with its asset errors, or nil.
func (r *Room) Err() error {
	if r.load != nil && !r.started {
		return errors.Join(r.err, r.load.Err())
	}
	return errors.Join(r.err, r.scope.Err())
}

// LayerTable returns the layer table of the room's world, or the zero table
// for a document and before the world is Ready.
func (r *Room) LayerTable() worldmap.LayerTable {
	if r.world == nil || r.world.room == nil {
		return worldmap.LayerTable{}
	}
	return r.world.table
}

// LoadDocument spawns the objects of the GOD document data as a room without
// a world, for tools and tests: an editor's prefab stage shows the text of a
// prefab this way. A game loads rooms with [Engine.LoadRoom] and spawns
// prefabs with package prefab. name only names the room (its asset scope and
// [Room.Path]); nothing is read from it. Assets load from Config.FS.
//
// The entities exist at once, unless the document places prefab instances:
// then it spawns in the assets stage of the tick in which those prefabs are
// Ready, before any game system runs. Errors found then (a prefab that
// failed, an invalid override) go to [Room.Err] and Config.OnAssetError, and
// nothing spawns.
//
// It returns an error for invalid JSON or an invalid object; nothing is
// spawned then. Call it from a Start hook or a system.
func (e *Engine) LoadDocument(name string, data []byte) (*Room, error) {
	r := &Room{path: name, name: god.DocumentName(data), scope: e.assets.NewScope(name)}
	if err := e.startDocument(r, data); err != nil {
		r.scope.Release()
		return nil, fmt.Errorf("game: LoadDocument %q: %w", name, err)
	}
	e.rooms = append(e.rooms, r)
	return r, nil
}

// startDocument spawns the GOD document data into r. A document without
// prefab instances spawns at once; otherwise its prefabs are loaded into r's
// scope and [Engine.spawnPendingRooms] spawns it once they are Ready.
func (e *Engine) startDocument(r *Room, data []byte) error {
	keys, err := god.PrefabKeys(data)
	if err != nil || len(keys) == 0 {
		// Invalid JSON is reported by Deserialize, with its usual message.
		return e.spawnDocument(r, data)
	}
	d := &pendingDoc{data: data}
	if d.prefabs, err = loadPrefabs(r.scope, keys); err != nil {
		return err
	}
	r.doc = d
	e.pending = append(e.pending, r)
	return nil
}

// spawnDocument spawns the objects of the document data into r.
func (e *Engine) spawnDocument(r *Room, data []byte) error {
	objs, err := e.spawnObjects(r.scope, data)
	if err != nil {
		return err
	}
	r.objects, r.doc, r.spawned = objs, nil, true
	e.ownObjects(r, objs)
	return nil
}

// spawnWhenReady spawns the document of r once its prefabs are Ready and
// returns the load state.
func (e *Engine) spawnWhenReady(r *Room) asset.State {
	st, err := e.prefabState(r.doc.prefabs)
	if st == asset.Ready {
		if err = e.spawnDocument(r, r.doc.data); err == nil {
			return asset.Ready
		}
	}
	if err == nil {
		return st
	}
	return e.failRoom(r, fmt.Errorf("game: LoadDocument %q: objects not spawned: %w", r.path, err))
}

// loadPrefabs loads the prefabs keys into sc.
func loadPrefabs(sc *asset.Scope, keys []string) ([]prefab.Handle, error) {
	out := make([]prefab.Handle, len(keys))
	for i, k := range keys {
		h, err := loadPrefab(sc, k)
		if err != nil {
			return nil, fmt.Errorf("prefab %q: %w", k, err)
		}
		out[i] = h
	}
	return out, nil
}

// loadPrefab is prefab.Load with a bad key as an error: keys in documents
// are data.
func loadPrefab(sc *asset.Scope, key string) (h prefab.Handle, err error) {
	defer func() {
		if r := recover(); r != nil {
			msg, ok := r.(string)
			if !ok {
				panic(r)
			}
			err = errors.New(msg)
		}
	}()
	return prefab.Load(sc, key), nil
}

// prefabState returns Ready when every prefab is, and Failed with an error
// that names the first failed one.
func (e *Engine) prefabState(hs []prefab.Handle) (asset.State, error) {
	store := e.Stores().Prefabs()
	state := asset.Ready
	for _, h := range hs {
		switch _, st := store.Lookup(h); st {
		case asset.Ready:
		case asset.Failed:
			return asset.Failed, fmt.Errorf("prefab %s failed to load", store.Key(h))
		default:
			state = st
		}
	}
	return state, nil
}

// spawnObjects deserializes the GOD document data into the World, with
// its asset references loaded into scope.
func (e *Engine) spawnObjects(scope *asset.Scope, data []byte) ([]god.Object, error) {
	d, err := god.NewDecoder(e.world, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return e.spawnDecoded(scope, d, nil, nil)
}

// spawnDecoded spawns the objects of d (see [god.Decoder.Spawn]), with the
// asset references that are left loaded into scope.
func (e *Engine) spawnDecoded(scope *asset.Scope, d *god.Decoder, skip func(int) bool, existing map[string]ecs.Entity) ([]god.Object, error) {
	defer e.resolveInto(scope)()
	objs, err := d.Spawn(skip, existing)
	if err != nil {
		return nil, err
	}
	ents := make([]ecs.Entity, len(objs))
	ids := make(map[ecs.Entity]string, len(objs))
	for i, o := range objs {
		ents[i] = o.Entity
		ids[o.Entity] = o.ID
	}
	err = hierarchy.CheckCycles(e.world, ents, func(en ecs.Entity) string {
		if id := ids[en]; id != "" {
			return strconv.Quote(id)
		}
		return fmt.Sprint(en)
	})
	if err != nil {
		for _, en := range ents {
			e.world.DeleteEntity(en)
		}
		return nil, err
	}
	e.hierarchyDirty = true
	return objs, nil
}

// Rooms returns the rooms that are loaded and not unloaded yet, in load
// order. The slice is a copy.
func (e *Engine) Rooms() []*Room { return slices.Clone(e.rooms) }

// ActiveRoom returns the room of a world that the camera uses (see
// [Engine.ApplyRoomCamera]), or nil: the current room of a game without
// package room (whose Rooms.Current also is right during a transition).
// With [Config.NoRoomCamera] it is the room that was loaded last and has
// spawned, rooms loaded with tilemap.SpawnOptions.KeepCamera aside. It
// allocates nothing.
func (e *Engine) ActiveRoom() *Room {
	if e.cam.owner != nil {
		return e.cam.owner
	}
	for _, r := range slices.Backward(e.rooms) {
		if r.world != nil && r.spawned && !r.opts.KeepCamera {
			return r
		}
	}
	return nil
}

// spawnPendingRooms spawns the rooms whose assets became Ready and drops
// those that failed. It runs in the assets stage, right after the asset
// server's Update; with nothing pending it is a length check.
func (e *Engine) spawnPendingRooms() {
	if len(e.pending) == 0 {
		return
	}
	// A copy, because game code that runs before a room spawns
	// (SpawnOptions.BeforeSpawn) may load and unload rooms.
	for _, r := range slices.Clone(e.pending) {
		if r.Unloaded() {
			continue
		}
		switch e.spawnRoom(r) {
		case asset.Ready, asset.Failed:
			// Settled: spawned, or failed with Err set.
			e.pending = without(e.pending, r)
			e.unloadReplaced(r)
		}
	}
}

// failRoom records why room r did not spawn and settles it.
func (e *Engine) failRoom(r *Room, err error) asset.State {
	r.err = errors.Join(r.err, err)
	e.reportAssetError(err)
	return asset.Failed
}

// UnloadRoom deletes the room's entities that are still alive (Game Objects
// and map layers) and releases its assets (and the packs it holds, which are
// unmounted unless another scope holds them). A room that has not spawned
// yet never will. The room must not be used afterwards, except Path.
// Unloading twice is a no-op.
func (e *Engine) UnloadRoom(r *Room) {
	if r == nil || r.scope == nil {
		return
	}
	e.forgetRoom(r)
	e.unloadReplaced(r)
	for _, o := range r.objects {
		if e.world.IsAlive(o.Entity) {
			e.world.DeleteEntity(o.Entity)
		}
	}
	for _, en := range r.tiles.Layers {
		if e.world.IsAlive(en) {
			e.world.DeleteEntity(en)
		}
	}
	e.pending = without(e.pending, r)
	e.packagePending = without(e.packagePending, r)
	e.rooms = without(e.rooms, r)
	// A scene forgets a room unloaded before its pop (a room change in a
	// scene), so its list does not grow by one dead room per change.
	for _, s := range e.stack {
		s.rooms = without(s.rooms, r)
	}
	r.scope.Release()
	if r.world != nil {
		r.world.collision.Remove()
		e.leaveRoomCamera(r)
		e.leaveRoomEffects(r)
		e.releaseWorld(r.world.ref)
	}
	r.scope, r.name, r.objects, r.doc, r.spawned = nil, "", nil, nil, false
	r.tiles, r.bounds = RoomMap{}, gfx.Rect{}
}

// unloadReplaced unloads the room that r takes the place of, if any.
func (e *Engine) unloadReplaced(r *Room) {
	old := r.replaces
	r.replaces = nil
	e.UnloadRoom(old)
}

// without removes r from the list.
func without(list []*Room, r *Room) []*Room {
	return slices.DeleteFunc(list, func(o *Room) bool { return o == r })
}
