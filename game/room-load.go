package game

import (
	"errors"
	"fmt"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/formats/fileformat"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/internal/worlddocs"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/prefab"
	"github.com/weakpixel/engine/runtime/tilemap"
	"github.com/weakpixel/engine/runtime/worldmap"
)

// This file loads rooms of native worlds (*.world.json, see
// doc/guide/engine/worlds.md). A room's map is the asset
// "<world>#<room>" and its objects are a GOD document. Rooms of
// one world share a world scope (worldRef) that holds the World asset (and
// through it the tilesets and effect shaders) and the library packs, so
// moving between rooms of a world reloads and remounts nothing.

// worldRef is the world scope shared by the loaded rooms of one world.
type worldRef struct {
	key   string
	scope *asset.Scope
	// load holds the world's library packs in scope; nil without a library
	// package.
	load *library.Load
	// world is loaded into scope once the packs are mounted (zero until
	// then).
	world worldmap.WorldHandle
	// rooms counts the rooms of the world that are not unloaded.
	rooms int
}

// worldRoom is the world part of a Room.
type worldRoom struct {
	// e is the engine, for Room.Camera.
	e   *Engine
	ref *worldRef
	// id is the room id; "" until the world is Ready for a default-room load.
	id string
	// tiles is the room's map, set with room.
	tiles tilemap.MapHandle
	// room is the decoded room, nil until the world is Ready.
	room *worldfile.Room
	// file is the decoded world the room came from, set with room.
	file *worldfile.File
	// table is the world's layer table, set with room.
	table worldmap.LayerTable
	// doc is the room's GOD document and prefabs the prefabs it names.
	doc     []byte
	prefabs []prefab.Handle
	// collision is the room's collision grids in the Space (nil for none).
	collision *worldmap.RoomCollision
	// records are the spawned records of the room, by the entity of their
	// root, for [Room.TakeObjects].
	records map[ecs.Entity]spawnedRecord
	// saved is what the room remembers of its objects, by id
	// (tilemap.SpawnOptions.Saved).
	saved map[string]tilemap.SavedObject
	// decoder reads the objects of doc ahead of the spawn, nil before the
	// room's prefabs are Ready and after the spawn (see
	// Engine.decodeObjects).
	decoder *god.Decoder
	// data is set for a room of LoadRoomData: it is decoded from the
	// world text of SetWorldData, not from the World asset, and spawns
	// only once its map was built from that text.
	data bool
	// latest is the room and world as of the world's latest version, for the
	// camera and the custom properties (see Engine.currentRoom): room and
	// file stay the ones the room spawned from.
	latest roomVersion
	// screen are the spawned objects on the world's screen layers, which only
	// show while this is the active room (see Engine.syncScreenObjects).
	screen []ecs.Entity
}

// roomVersion is a room decoded from one version of its world.
type roomVersion struct {
	version uint32
	room    *worldfile.Room
	file    *worldfile.File
	// props are the world's custom properties with the room's over them.
	props worldfile.Props
}

// newRoomVersion merges the properties once, so reading them does not
// allocate.
func newRoomVersion(version uint32, room *worldfile.Room, file *worldfile.File) roomVersion {
	return roomVersion{version: version, room: room, file: file, props: file.Props.Merge(room.Props)}
}

// installedWorld is the world whose layers are in Engine.Layers and
// Engine.Groups.
type installedWorld struct {
	world *worldRef
	// version is the version of the loaded world the layers were installed
	// from: a reload (new text) installs again.
	version uint32
	// synced is the last version syncWorldLayers looked at, so one it could
	// not install (another layer order, an effect that does not fit) is not
	// tried, or reported, in every tick.
	synced uint32
	in     *worldmap.Installed
}

// LoadRoom loads the room roomID of the native world document worldKey
// ("forest.world.json"; roomID "" is the world's defaultRoom) into a new
// Room and returns at once. The engine spawns it in the assets stage of the
// tick in which the world, the room's map and the room's prefabs are Ready,
// before any game system runs:
//
//   - the room's map ("<worldKey>#<roomID>", a tilemap.Map) at the room's
//     position, each drawn map layer in its world layer's band at base +
//     sublayer (opts.Pos, BaseLayer and LayerFor are
//     ignored; opts.NoObjects leaves out the next point);
//   - the room's objects as one GOD document, with every drawn component of
//     a root or LayerAbsolute object moved into its record's band and every
//     world-space root moved by the room's position;
//   - the world's layer table installed into Engine.Layers and
//     Engine.Groups, replacing the previous world's.
//
// The world and its tilesets live in a world scope shared by the loaded
// rooms of that world and released with the last of them; the room's own
// assets live in the Room's scope. With a library, the world's package and
// the packages it uses are mounted first and held by the world scope.
//
// It returns an error when Config.FS is nil, for a key without the
// .world.json suffix and for a key in a package the library does not have.
// Problems found later (a bad document, an unknown room, a drawing object
// without a layer, a layer offset out of range, an effect that overlaps a
// game group) go to [Room.Err] and Config.OnAssetError; the room then
// spawns nothing. Call it from a Start hook or a system.
func (e *Engine) LoadRoom(worldKey, roomID string, opts tilemap.SpawnOptions) (*Room, error) {
	if e.cfg.FS == nil {
		return nil, fmt.Errorf("game: LoadRoom %q: Config.FS is nil", worldKey)
	}
	if !fileformat.HasSuffix(worldKey, worldfile.Suffix) {
		return nil, fmt.Errorf("game: LoadRoom %q: want a %s world", worldKey, worldfile.Suffix)
	}
	var pkg string
	if lib := e.cfg.Library; lib != nil {
		if p := library.PackageOf(worldKey); p != "" {
			if !lib.HasPackage(p) {
				return nil, fmt.Errorf("game: LoadRoom %q: the library has no package %s", worldKey, p)
			}
			pkg = p
		}
	}
	wr := e.acquireWorld(worldKey, pkg)
	path := worldKey
	if roomID != "" {
		path += "#" + roomID
	}
	rm := &Room{path: path, scope: e.assets.NewScope(path), opts: opts, load: wr.load, world: &worldRoom{e: e, ref: wr, id: roomID}}
	if wr.load == nil || wr.load.Mounted() {
		e.startRoom(rm)
	} else {
		e.packagePending = append(e.packagePending, rm)
	}
	e.rooms = append(e.rooms, rm)
	return rm, nil
}

// acquireWorld returns the world scope of key, created on first use, and
// counts one more room in it. pkg is the key's library package, "" for none.
func (e *Engine) acquireWorld(key, pkg string) *worldRef {
	if wr, ok := e.worlds[key]; ok {
		wr.rooms++
		return wr
	}
	wr := &worldRef{key: key, scope: e.assets.NewScope(key), rooms: 1}
	if pkg != "" {
		wr.load = e.cfg.Library.HoldPackage(wr.scope, pkg)
	}
	if e.worlds == nil {
		e.worlds = map[string]*worldRef{}
	}
	e.worlds[key] = wr
	return wr
}

// releaseWorld counts one room less in wr and releases the world scope
// (uninstalling the world's layers) after the last one.
func (e *Engine) releaseWorld(wr *worldRef) {
	wr.rooms--
	if wr.rooms > 0 {
		return
	}
	if e.installed != nil && e.installed.world == wr {
		e.installed.in.Uninstall()
		e.installed = nil
	}
	delete(e.worlds, wr.key)
	wr.scope.Release()
}

// startRoom loads the world (once per world scope) and queues the room for
// spawning; the world's packs are mounted.
func (e *Engine) startRoom(rm *Room) {
	rm.started = true
	wr := rm.world.ref
	if wr.world.IsZero() {
		wr.world = worldmap.LoadWorld(wr.scope, wr.key)
	}
	e.pending = append(e.pending, rm)
}

// spawnRoom advances the pending room rm: a document waits for its prefabs
// only. For a room of a world, once the world is Ready it decodes the room
// and starts its map and prefabs; once those are Ready it spawns the room. It returns Ready or Failed when rm is settled.
func (e *Engine) spawnRoom(rm *Room) asset.State {
	r := rm.world
	if r == nil {
		return e.spawnWhenReady(rm)
	}
	if r.room == nil {
		w, st := e.Stores().Worlds().Lookup(r.ref.world)
		switch st {
		case asset.Failed:
			return e.failWorldRoom(rm, e.Stores().Worlds().Err(r.ref.world))
		case asset.Ready:
		default:
			return st
		}
		room, file, table, err := e.decodeRoom(r, w)
		if err != nil {
			return e.failWorldRoom(rm, err)
		}
		r.id, r.room, r.file, r.table = room.ID, room, file, table
		if rm.opts.Saved != nil {
			r.saved = rm.opts.Saved(room.ID)
		}
		if r.doc, err = savedDocument(room, r.saved); err != nil {
			return e.failWorldRoom(rm, err)
		}
		if !r.data {
			// The room is of this version of the world, so currentRoom need
			// not decode it again.
			r.latest = newRoomVersion(e.Stores().Worlds().Version(r.ref.world), room, file)
		}
		rm.path, rm.name = r.ref.key+"#"+room.ID, room.Name
		r.tiles = tilemap.LoadMap(rm.scope, rm.path)
		if rm.opts.NoObjects {
			r.doc = nil
		}
		keys, err := god.PrefabKeys(r.doc)
		if err != nil && r.doc != nil {
			return e.failWorldRoom(rm, err)
		}
		if r.prefabs, err = loadPrefabs(rm.scope, keys); err != nil {
			return e.failWorldRoom(rm, err)
		}
	}

	maps := e.Stores().Maps()
	m, st := maps.Lookup(r.tiles)
	switch st {
	case asset.Failed:
		return e.failWorldRoom(rm, maps.Err(r.tiles))
	case asset.Ready:
	default:
		return st
	}
	if r.data {
		// The text may have changed since the room was decoded, and the map
		// and the world may still be the ones of an older text, which keep
		// serving while they reload: decode again and wait until both were
		// built from the room's text. What spawns copies settings of both
		// (tint, bands, Y-sort), so older ones would stick.
		w := e.Stores().Worlds().Get(r.ref.world)
		room, file, table, err := e.decodeRoom(r, w)
		if err != nil {
			return e.failWorldRoom(rm, err)
		}
		if m.WorldDigest() != file.Digest() || w.File.Digest() != file.Digest() {
			return asset.Waiting
		}
		r.room, r.file, r.table = room, file, table
		if !rm.opts.NoObjects {
			r.decoder = nil
			if r.doc, err = savedDocument(room, r.saved); err != nil {
				return e.failWorldRoom(rm, err)
			}
		}
	}
	if st, err := e.prefabState(r.prefabs); err != nil {
		return e.failWorldRoom(rm, err)
	} else if st != asset.Ready {
		return st
	}
	if done, err := e.decodeObjects(rm); err != nil {
		return e.failWorldRoom(rm, err)
	} else if !done {
		return asset.Waiting
	}
	if rm.opts.Complete && !rm.scope.Done() {
		return asset.Waiting
	}
	if rm.opts.BeforeSpawn != nil && !rm.opts.BeforeSpawn(r.file) {
		return asset.Waiting
	}
	if err := e.spawnRoomNow(rm); err != nil {
		return e.failWorldRoom(rm, err)
	}
	return asset.Ready
}

// failWorldRoom settles room rm of a world with the reason it did not spawn.
func (e *Engine) failWorldRoom(rm *Room, err error) asset.State {
	return e.failRoom(rm, fmt.Errorf("game: LoadRoom %q: %w", rm.path, err))
}

// spawnRoomNow spawns a room whose world, map and prefabs are Ready. On an
// error it deletes what it spawned.
func (e *Engine) spawnRoomNow(rm *Room) error {
	r := rm.world
	w := e.Stores().Worlds().Get(r.ref.world)
	table := r.table
	pos := gfx.Vec2{X: float32(r.room.Position.X), Y: float32(r.room.Position.Y)}

	// Collision first: an unknown collision category fails the room before
	// anything is installed or spawned.
	col, err := worldmap.AddCollision(e.world, e.Stores().Maps().Get(r.tiles), r.file, pos)
	if err != nil {
		return err
	}
	if err := e.installWorld(r.ref, w); err != nil {
		col.Remove()
		return err
	}

	opts := rm.opts
	opts.Pos = pos
	opts.LayerFor = func(_ *tilemap.Map, ml *tilemap.Layer, _ int) (int16, bool) {
		// A room map's layers are named by their world layer id and draw
		// at the base of its band.
		return table.Base(ml.Name), true
	}
	layers, err := tilemap.Spawn(e.world, e.Stores().Maps(), r.tiles, opts)
	if err != nil {
		col.Remove()
		return err // the map is Ready, so this does not happen
	}

	bounds := gfx.Rect{Min: pos, Max: pos.Add(gfx.Vec2{X: float32(r.room.Size.X), Y: float32(r.room.Size.Y)})}
	var records []spawnedRecord
	var objs []god.Object
	if r.decoder != nil {
		var out map[int]bool
		var existing map[string]ecs.Entity
		records, out, existing = e.recordsToSpawn(rm)
		objs, err = e.spawnDecoded(rm.scope, r.decoder, func(i int) bool { return out[i] }, existing)
		r.decoder = nil
	}
	if err == nil {
		err = e.placeRoomObjects(r, table, records, objs, bounds)
	}
	if err != nil {
		col.Remove()
		for _, en := range layers {
			e.world.DeleteEntity(en)
		}
		for _, o := range objs {
			if e.world.IsAlive(o.Entity) {
				e.world.DeleteEntity(o.Entity)
			}
		}
		return err
	}

	r.collision = col
	rm.tiles = RoomMap{Handle: r.tiles, Pos: pos, Layers: layers}
	rm.bounds = bounds
	if rm.owner != nil {
		e.own(rm.owner, layers...)
	}
	rm.objects = objs
	e.ownObjects(rm, objs)
	rm.spawned = true
	e.effects.screenChanged = true
	if !rm.opts.KeepCamera {
		e.enterRoomCamera(rm)
	}
	if rm.opts.KeepEffects {
		// The room may have installed another world: the active room's values
		// belong to its own.
		e.showRoomEffects(false, 0)
	} else {
		e.useRoomEffects(rm, 0)
	}
	return nil
}

// decodeRoom decodes room r.id from the world text of SetWorldData for a
// LoadRoomData room, else from the World asset w.
func (e *Engine) decodeRoom(r *worldRoom, w *worldmap.World) (*worldfile.Room, *worldfile.File, worldmap.LayerTable, error) {
	if !r.data {
		room, err := worlddocs.Room(w.File, r.id)
		return room, w.File, w.Layers, err
	}
	text := e.worldText(r.ref.key)
	if text == nil {
		// SetWorldData(key, nil) went back to the file.
		room, err := worlddocs.Room(w.File, r.id)
		return room, w.File, w.Layers, err
	}
	f, room, err := worlddocs.DecodeRoom(text, r.id)
	if err != nil {
		return nil, nil, worldmap.LayerTable{}, err
	}
	return room, f, worldmap.TableOf(f), nil
}

// placeRoomObjects resolves the draw layers of the room's objects and moves
// world-space roots by the room's position, the corner of bounds, which also crops
// what draws only inside its room. objs are in document order with the
// parts of each prefab instance right after its root, so records[i] is the
// record of the i-th object without a Part. It notes which record each root
// came from. All problems are collected.
func (e *Engine) placeRoomObjects(r *worldRoom, table worldmap.LayerTable, records []spawnedRecord, objs []god.Object, bounds gfx.Rect) error {
	pos := bounds.Min
	var errs []error
	r.records = make(map[ecs.Entity]spawnedRecord, len(records))
	rec := -1
	for _, o := range objs {
		if o.Part == "" {
			rec++
			r.records[o.Entity] = records[rec]
		}
		src := records[rec].object
		path := fmt.Sprintf("rooms[%s].objects[%s]", r.id, objectName(src, records[rec].index))
		if o.Part != "" {
			path += ".children[" + o.Part + "]"
		}
		if err := worldmap.ResolveLayers(e.world, o.Entity, table, src.Layer); err != nil {
			errs = append(errs, prefixEach(path, err))
		}
		if table.Screen(src.Layer) {
			r.screen = append(r.screen, o.Entity)
		}
		worldmap.CropToRoom(e.world, o.Entity, bounds)
		if worldmap.InRoomSpace(e.world, o.Entity) && ecs.HasComp[gfx.Transform](e.world, o.Entity) {
			t := ecs.GetComp[gfx.Transform](e.world, o.Entity)
			t.Pos = t.Pos.Add(pos)
		}
	}
	return errors.Join(errs...)
}

// prefixEach puts path in front of err, or of each error err joins, so
// every line of a joined error names its JSON path.
func prefixEach(path string, err error) error {
	j, ok := err.(interface{ Unwrap() []error })
	if !ok {
		return fmt.Errorf("%s: %w", path, err)
	}
	var out []error
	for _, e := range j.Unwrap() {
		out = append(out, prefixEach(path, e))
	}
	return errors.Join(out...)
}

// objectName names a record in error paths: its id, or its index.
func objectName(o *worldfile.Object, i int) string {
	if o.ID != "" {
		return o.ID
	}
	return fmt.Sprint(i)
}

// installWorld installs wr's layers unless they are installed already from
// this loaded world. A new version of the installed world with the same
// layers updates them in place; else the previous install is undone first. If
// the new world does not fit (an effect band overlaps a game group), the
// previous world stays or is put back.
func (e *Engine) installWorld(wr *worldRef, w *worldmap.World) error {
	version := e.Stores().Worlds().Version(wr.world)
	if e.installed != nil && e.installed.world == wr {
		if e.installed.version == version {
			return nil
		}
		if ok, err := e.installed.in.Update(w); ok || err != nil {
			if ok {
				e.installed.version = version
			}
			return err
		}
	}
	prev := e.installed
	if prev != nil {
		prev.in.Uninstall()
		e.installed = nil
	}
	in, err := worldmap.Install(w, e.Layers(), e.Groups())
	if err != nil {
		if prev != nil {
			if back, perr := worldmap.Install(e.Stores().Worlds().Get(prev.world.world), e.Layers(), e.Groups()); perr == nil {
				e.installed = &installedWorld{world: prev.world, version: e.Stores().Worlds().Version(prev.world.world), in: back}
			}
		}
		return err
	}
	e.installed = &installedWorld{world: wr, version: version, in: in}
	return nil
}

// syncWorldLayers updates the installed layers when their world was
// reloaded. A version that cannot be installed under the spawned rooms, whose
// entities are in the bands of the old layers, waits for the next room that
// spawns. Without a reload it is a version compare.
func (e *Engine) syncWorldLayers() {
	in := e.installed
	if in == nil {
		return
	}
	worlds := e.Stores().Worlds()
	version := worlds.Version(in.world.world)
	if version == in.version || version == in.synced {
		return
	}
	w, st := worlds.Lookup(in.world.world)
	if st != asset.Ready {
		return
	}
	in.synced = version
	ok, err := in.in.Update(w)
	if err != nil {
		e.reportAssetError(fmt.Errorf("game: reload of world %q: %w", in.world.key, err))
	}
	if ok {
		in.version = version
	}
}

// WorldLayers returns the layer table of the world whose layers are
// installed (the world of the last room that spawned), or the zero table
// when no room is loaded.
func (e *Engine) WorldLayers() worldmap.LayerTable {
	if e.installed == nil {
		return worldmap.LayerTable{}
	}
	return e.installed.in.Table()
}

// SetWorldLayerVisible shows or hides the layer id of the installed world
// (the world of the last room that spawned) while the game runs: its whole
// band, tiles and objects alike, by the renderer's game flag
// (render.HideGame), which an editor's own toggle does not touch. The
// world file's "visible" is the start value: the state lasts while the
// world stays installed, so the next room of the same world keeps it, and
// another world starts from its file again. So does a hot reload that
// changes the layer's "visible". Cost: 100 bit writes.
//
// It panics with `game: SetWorldLayerVisible: unknown layer "<id>"` when
// no world is installed or the world has no layer id.
func (e *Engine) SetWorldLayerVisible(id string, on bool) {
	if e.installed == nil || !e.installed.in.SetVisible(id, on) {
		panic(fmt.Sprintf("game: SetWorldLayerVisible: unknown layer %q", id))
	}
}

// WorldLayerGroup returns the layer group of the effect of the installed
// world's layer id, to change what no other method does, such as its blend:
//
//	if g, ok := e.WorldLayerGroup("water"); ok {
//		o := e.Groups().Options(g)
//		o.Blend = render.BlendAdditive
//		e.Groups().Set(g, o) // 0 allocs
//	}
//
// It reports false when no world is installed, or the world has no layer id
// or no effect on it (one that only rooms have does not count). A change lasts while the world stays installed, or
// until a hot reload changes the layer's "effect", and so does the group:
// look it up again after a room was loaded, do not keep it. Leave From, To and
// the group itself alone: they belong to the world. Set Params and Clear with
// [Engine.SetWorldLayerParam] and [Engine.SetWorldLayerClear]: those the group
// gets here are replaced when a room with values of its own becomes active, and
// any other option when a room with its own of that option does.
func (e *Engine) WorldLayerGroup(id string) (render.GroupID, bool) {
	if e.installed == nil {
		return 0, false
	}
	return e.installed.in.Group(id)
}

// ResetWorldLayers takes back what the game changed on the installed
// world's layers ([Engine.SetWorldLayerVisible], [Engine.SetWorldLayerParam],
// [Engine.SetWorldLayerClear], [Engine.SetRoomLayerParam],
// [Engine.SetRoomLayerClear], [Engine.WorldLayerGroup]): they draw as the
// world file and the active room say. The level editor calls it when Play
// stops. Without an installed world it does nothing.
func (e *Engine) ResetWorldLayers() {
	if e.installed != nil {
		e.installed.in.Reset()
	}
}

// WorldLayerVisible reports whether the game shows the layer id of the
// installed world ([Engine.SetWorldLayerVisible]); false when no world is
// installed or it has no layer id.
func (e *Engine) WorldLayerVisible(id string) bool {
	return e.installed != nil && e.installed.in.Visible(id)
}

// placeInLayer is prefab.Options.Place: it moves the drawn components of en
// into the band that starts at base and fixes en to the screen when that is a
// screen layer of the installed world.
func (e *Engine) placeInLayer(w *ecs.World, en ecs.Entity, base int16) {
	worldmap.PlaceInBand(w, en, base)
	if e.WorldLayers().ScreenBand(base) {
		worldmap.FixToScreen(w, en)
	}
}
