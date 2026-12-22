package game

import (
	"errors"
	"fmt"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/asset/library"
	"github.com/weakpixel/engine/fileformat"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/god"
	"github.com/weakpixel/engine/hierarchy"
	"github.com/weakpixel/engine/prefab"
	"github.com/weakpixel/engine/tilemap"
	"github.com/weakpixel/engine/worldmap"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// This file loads rooms of native worlds (*.world.json, see
// doc/guide/engine/worlds.md). A room is a Level whose map is the asset
// "<world>#<room>" and whose objects are the room's GOD document. Rooms of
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
	// rooms counts the room levels of the world that are not unloaded.
	rooms int
}

// roomLevel is the room part of a Level.
type roomLevel struct {
	// e is the engine, for Level.RoomCamera.
	e     *Engine
	world *worldRef
	// id is the room id; "" until the world is Ready for a default-room load.
	id string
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
	// data is set for a room of LoadRoomData: it is decoded from the
	// world text of SetWorldData, not from the World asset, and spawns
	// only once its map was built from that text.
	data bool
	// cam is the room and world as of the world's latest version, for the
	// camera (see Engine.currentRoom): room and file stay the ones the
	// room spawned from.
	cam roomVersion
}

// roomVersion is a room decoded from one version of its world.
type roomVersion struct {
	version uint32
	room    *worldfile.Room
	file    *worldfile.File
}

// installedWorld is the world whose layers are in Engine.Layers and
// Engine.Groups.
type installedWorld struct {
	world *worldRef
	// version is the version of the loaded world the layers were installed
	// from: a reload (new text) installs again.
	version uint32
	in      *worldmap.Installed
}

// LoadRoom loads the room roomID of the native world document worldKey
// ("forest.world.json"; roomID "" is the world's defaultRoom) into a new
// Level and returns at once. The engine spawns it in the assets stage of the
// tick in which the world, the room's map and the room's prefabs are Ready,
// before any game system runs:
//
//   - the room's map ("<worldKey>#<roomID>", a tilemap.Map) at the room's
//     position, each drawn map layer in its world layer's band at base +
//     sublayer (opts.Chunked applies; opts.Pos, BaseLayer and LayerFor are
//     ignored);
//   - the room's objects as one GOD document, with every drawn component of
//     a root or LayerAbsolute object moved into its record's band and every
//     root moved by the room's position;
//   - the world's layer table installed into Engine.Layers and
//     Engine.Groups, replacing the previous world's.
//
// The world and its tilesets live in a world scope shared by the loaded
// rooms of that world and released with the last of them; the room's own
// assets live in the Level's scope. With a library, the world's package and
// the packages it uses are mounted first and held by the world scope.
//
// It returns an error when Config.FS is nil, for a key without the
// .world.json suffix and for a key in a package the library does not have.
// Problems found later (a bad document, an unknown room, a drawing object
// without a layer, a layer offset out of range, an effect that overlaps a
// game group) go to [Level.Err] and Config.OnAssetError; the room then
// spawns nothing. Call it from a Start hook or a system.
func (e *Engine) LoadRoom(worldKey, roomID string, opts tilemap.SpawnOptions) (*Level, error) {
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
	l := &Level{path: path, scope: e.assets.NewScope(path), opts: opts, room: &roomLevel{e: e, world: wr, id: roomID}}
	l.load = wr.load
	if wr.load == nil || wr.load.Mounted() {
		l.started = true
		e.startRoom(l)
	} else {
		l.start = func() error { e.startRoom(l); return nil }
		e.packagePending = append(e.packagePending, l)
	}
	e.levels = append(e.levels, l)
	return l, nil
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
func (e *Engine) startRoom(l *Level) {
	wr := l.room.world
	if wr.world.IsZero() {
		wr.world = worldmap.LoadWorld(wr.scope, wr.key)
	}
	e.pending = append(e.pending, l)
}

// spawnRoom advances the room level l: once the world is Ready it decodes
// the room and starts its map and prefabs; once those are Ready it spawns
// the room. It returns Ready or Failed when l is settled.
func (l *Level) spawnRoom(e *Engine) asset.State {
	r := l.room
	if r.room == nil {
		w, st := e.Stores().Worlds().Lookup(r.world.world)
		switch st {
		case asset.Failed:
			return e.failRoom(l, e.Stores().Worlds().Err(r.world.world))
		case asset.Ready:
		default:
			return st
		}
		room, file, table, err := e.decodeRoom(r, w)
		if err != nil {
			return e.failRoom(l, err)
		}
		r.id, r.room, r.file, r.doc, r.table = room.ID, room, file, room.Document(), table
		l.path = r.world.key + "#" + room.ID
		l.mapH = tilemap.LoadMap(l.scope, l.path)
		if l.opts.NoDocuments {
			r.doc = nil
		}
		keys, err := god.PrefabKeys(r.doc)
		if err != nil && r.doc != nil {
			return e.failRoom(l, err)
		}
		for _, k := range keys {
			h, err := loadPrefab(l.scope, k)
			if err != nil {
				return e.failRoom(l, fmt.Errorf("prefab %q: %w", k, err))
			}
			r.prefabs = append(r.prefabs, h)
		}
	}

	maps := e.Stores().Maps()
	m, st := maps.Lookup(l.mapH)
	switch st {
	case asset.Failed:
		return e.failRoom(l, maps.Err(l.mapH))
	case asset.Ready:
	default:
		return st
	}
	if r.data {
		// The text may have changed since the room was decoded, and the map
		// may still be the one of an older text: decode again and wait until
		// the map has the room's layers.
		room, file, table, err := e.decodeRoom(r, e.Stores().Worlds().Get(r.world.world))
		if err != nil {
			return e.failRoom(l, err)
		}
		if !sameLayers(m, file) {
			return asset.Waiting
		}
		r.room, r.file, r.table = room, file, table
		if !l.opts.NoDocuments {
			r.doc = room.Document()
		}
	}
	prefabs := e.Stores().Prefabs()
	for _, h := range r.prefabs {
		switch _, st := prefabs.Lookup(h); st {
		case asset.Failed:
			return e.failRoom(l, fmt.Errorf("prefab %s failed to load", prefabs.Key(h)))
		case asset.Ready:
		default:
			return st
		}
	}
	if err := e.spawnRoomNow(l); err != nil {
		return e.failRoom(l, err)
	}
	return asset.Ready
}

// spawnRoomNow spawns a room whose world, map and prefabs are Ready. On an
// error it deletes what it spawned.
func (e *Engine) spawnRoomNow(l *Level) error {
	r := l.room
	w := e.Stores().Worlds().Get(r.world.world)
	table := r.table
	pos := gfx.Vec2{X: float32(r.room.Position.X), Y: float32(r.room.Position.Y)}

	// Collision first: an unknown collision layer fails the room before
	// anything is installed or spawned.
	col, err := worldmap.AddCollision(e.world, e.Stores().Maps().Get(l.mapH), r.file, pos)
	if err != nil {
		return err
	}
	if err := e.installWorld(r.world, w); err != nil {
		col.Remove()
		return err
	}

	opts := l.opts
	opts.Pos = pos
	opts.LayerFor = func(_ *tilemap.Map, ml *tilemap.Layer, _ int) (int16, bool) {
		// A room map's layers are named by their world layer id and draw
		// at the base of its band.
		return table.Base(ml.Name), true
	}
	layers, err := tilemap.Spawn(e.world, e.Stores().Maps(), l.mapH, opts)
	if err != nil {
		col.Remove()
		return err // the map is Ready, so this does not happen
	}

	var objs []god.Object
	if r.doc != nil {
		objs, err = e.spawnObjects(l.scope, r.doc)
	}
	if err == nil {
		err = e.placeRoomObjects(r, table, objs, pos)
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
	l.maps = append(l.maps, LoadedMap{Map: l.mapH, Pos: pos, Layers: layers})
	l.bounds = gfx.Rect{Min: pos, Max: pos.Add(gfx.Vec2{X: float32(r.room.Size.X), Y: float32(r.room.Size.Y)})}
	if l.owner != nil {
		e.own(l.owner, layers...)
	}
	l.objects = append(l.objects, objs...)
	e.ownObjects(l, objs)
	l.spawned = true
	e.enterRoomCamera(l)
	return nil
}

// decodeRoom decodes room r.id from the world text of SetWorldData for a
// LoadRoomData room, else from the World asset w.
func (e *Engine) decodeRoom(r *roomLevel, w *worldmap.World) (*worldfile.Room, *worldfile.File, worldmap.LayerTable, error) {
	if !r.data {
		room, err := w.File.Room(r.id)
		return room, w.File, w.Layers, err
	}
	text := e.worldText(r.world.key)
	if text == nil {
		// SetWorldData(key, nil) went back to the file.
		room, err := w.File.Room(r.id)
		return room, w.File, w.Layers, err
	}
	f, room, err := worldfile.DecodeRoom(text, r.id)
	if err != nil {
		return nil, nil, worldmap.LayerTable{}, err
	}
	ids := make([]string, len(f.Layers))
	for i, ly := range f.Layers {
		ids[i] = ly.ID
	}
	return room, f, worldmap.NewLayerTable(ids...), nil
}

// sameLayers reports whether map m was built from the world f: the same
// tile and image layers, by id, in the same order.
func sameLayers(m *tilemap.Map, f *worldfile.File) bool {
	want := f.MapLayers()
	if len(m.Layers) != len(want) {
		return false
	}
	for i := range m.Layers {
		if m.Layers[i].Name != want[i].ID {
			return false
		}
	}
	return true
}

// placeRoomObjects resolves the draw layers of the room's objects and moves
// the roots by the room's position. objs are in document order with the
// parts of each prefab instance right after its root, so record i of the
// room is the i-th object without a Part. All problems are collected.
func (e *Engine) placeRoomObjects(r *roomLevel, table worldmap.LayerTable, objs []god.Object, pos gfx.Vec2) error {
	var errs []error
	rec := -1
	for _, o := range objs {
		if o.Part == "" {
			rec++
		}
		src := &r.room.Objects[rec]
		path := fmt.Sprintf("rooms[%s].objects[%s]", r.id, objectName(src, rec))
		if o.Part != "" {
			path += ".children[" + o.Part + "]"
		}
		if err := worldmap.ResolveLayers(e.world, o.Entity, table, src.Layer); err != nil {
			errs = append(errs, prefixEach(path, err))
		}
		if !ecs.HasComp[hierarchy.Parent](e.world, o.Entity) && ecs.HasComp[gfx.Transform](e.world, o.Entity) {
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
// this loaded world, uninstalling the previous install first (also when the
// same world reloaded with other layers). If the new world does not fit (an
// effect band overlaps a game group), the previous world is put back.
func (e *Engine) installWorld(wr *worldRef, w *worldmap.World) error {
	if e.installed != nil && e.installed.world == wr && e.installed.version == e.Stores().Worlds().Version(wr.world) {
		return nil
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
	e.installed = &installedWorld{world: wr, version: e.Stores().Worlds().Version(wr.world), in: in}
	return nil
}

// failRoom records why room level l did not spawn and settles it.
func (e *Engine) failRoom(l *Level, err error) asset.State {
	err = fmt.Errorf("game: LoadRoom %q: %w", l.path, err)
	l.partErr = errors.Join(l.partErr, err)
	e.reportAssetError(err)
	return asset.Failed
}

// WorldLayers returns the layer table of the world whose layers are
// installed (the world of the last room that spawned), or the zero table
// when no world room is loaded.
func (e *Engine) WorldLayers() worldmap.LayerTable {
	if e.installed == nil {
		return worldmap.LayerTable{}
	}
	return e.installed.in.Table()
}

// SetWorldLayerVisible shows or hides the layer id of the installed world
// (the world of the last room that spawned) while the game runs: its whole
// band, tiles and objects alike, by the renderer's game flag
// (render.HideGame), which a level editor's own toggle does not touch. The
// world file's "visible" is the start value: the state lasts while the
// world stays installed, so the next room of the same world keeps it, and
// another world, or a new version of this one (a hot reload), starts from
// its file again. Cost: 100 bit writes.
//
// It panics with `game: SetWorldLayerVisible: unknown layer "<id>"` when
// no world is installed or the world has no layer id.
func (e *Engine) SetWorldLayerVisible(id string, on bool) {
	if e.installed == nil || !e.installed.in.SetVisible(id, on) {
		panic(fmt.Sprintf("game: SetWorldLayerVisible: unknown layer %q", id))
	}
}

// WorldLayerVisible reports whether the game shows the layer id of the
// installed world ([Engine.SetWorldLayerVisible]); false when no world is
// installed or it has no layer id.
func (e *Engine) WorldLayerVisible(id string) bool {
	return e.installed != nil && e.installed.in.Visible(id)
}

// Room returns the world key and room id of a level loaded with
// [Engine.LoadRoom], and "", "" for other levels. The room id is "" until
// the world is Ready for a load of the default room.
func (l *Level) Room() (world, room string) {
	if l.room == nil {
		return "", ""
	}
	return l.room.world.key, l.room.id
}

// LayerTable returns the layer table of a room level's world, or the zero
// table for other levels and before the world is Ready.
func (l *Level) LayerTable() worldmap.LayerTable {
	if l.room == nil || l.room.room == nil {
		return worldmap.LayerTable{}
	}
	return l.room.table
}
