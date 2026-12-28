package editor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/formats/fileformat"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/hierarchy"
	"github.com/weakpixel/engine/runtime/tilemap"
	"github.com/weakpixel/engine/runtime/worldmap"
)

// This file is the world stage: a session whose path is a native world
// document (*.world.json, doc/guide/engine/worlds.md). The path alone opens
// the overview, every room's map at its position and no objects; with a
// room fragment ("forest.world.json#start") the room view edits that room's
// objects like a document's. Room maps are spawned by the engine from the
// session's text (game.Engine.LoadRoomData), so the view always shows the
// text the host holds, not the saved file.
//
// Objects live in world coordinates (the room's position added to every
// root's Transform, as LoadRoom places them) and their drawn layers are
// resolved into their record's band; edits convert back to the document's
// room-local, band-relative form.

// WorldPath splits path into a world key and a room id when it names a
// native world: "forest.world.json" (room "") or "forest.world.json#start".
// ok is false for any other path.
func WorldPath(path string) (key, room string, ok bool) {
	key, room, _ = strings.Cut(path, "#")
	return key, room, fileformat.HasSuffix(key, worldfile.Suffix)
}

// Room is one room of the open world, as [Session.Rooms] lists it.
type Room struct {
	ID, Name string
	// Position is the room's top-left corner and Size its extent, in world
	// pixels.
	Position, Size gfx.Vec2
	// Open is whether the hero walks across the room's borders, by its own
	// setting or the world's (worldfile.File.BordersOf), and Slides whether
	// the view slides when it does.
	Open, Slides bool
}

// Rect returns the room's rectangle in world pixels.
func (r Room) Rect() gfx.Rect { return gfx.Rect{Min: r.Position, Max: r.Position.Add(r.Size)} }

// worldView is the state of the world stage.
type worldView struct {
	key string
	// room is the id of the open room, "" for the overview.
	room string
	// selectedRoom is the room selected in the overview.
	selectedRoom string
	// roomTool is what the left button does in the overview (room-edit.go).
	roomTool RoomTool
	// file is the last applied world text, decoded: a resize reads the
	// room it shifts from it (room-shift.go).
	file *worldfile.File
	// text is what file was decoded from.
	text []byte
	// resizing are the resizes that wait for a prefab to load.
	resizing []pendingResize
	// created are the rooms the session reported with RoomToolCreate that the
	// host's text does not have yet: they are drawn until the next text is
	// applied (room-edit.go).
	created []Room
	// camera is the open room's camera block merged over the world's, from
	// the last applied text (camera-frame.go).
	camera worldfile.Camera
	// rooms are the rooms of the last applied text, in document order.
	rooms []Room
	// table is the layer table of the last applied text, and layers its
	// layers.
	table      worldmap.LayerTable
	layerInfos []WorldLayer
	// perTile is why layers of the open room draw tile by tile.
	perTile roomPerTile
	// pos is the open room's position.
	pos gfx.Vec2
	// layers maps the id of each record of the open room to its "layer";
	// prevLayers is the map of the text before (nil after an open), so that
	// apply places an object again whose record changed layer.
	layers, prevLayers map[string]string
	// maps are the spawned room maps by room id: every room, in the
	// overview and in the room view (where the neighbors draw dimmed).
	maps map[string]*roomMap
	// layerSig is the layerSignature of the text the maps were last synced
	// with: a change spawns every map again, since a map keeps the bands and
	// effects it was spawned with.
	layerSig string
	// content is the open room's content of the world's tile and image
	// layers, and tilesets the world's tileset ids, for tile painting
	// (tile-paint.go).
	content map[string]worldfile.RoomLayer
	// contentVersion counts the changes of content.
	contentVersion uint32
	tilesets       []string
	// tileSize is the world's cell size, and the editor block's grids and
	// default layer (zero when absent).
	tileSize     gfx.Vec2
	worldGrid    Grid
	layerGrids   map[string]Grid
	defaultLayer string
	// warnings are the problems of the last applied text that did not stop
	// it (the editor block); placed are those the last apply found in
	// placing the open room's objects (a drawn object without a layer, an
	// offset out of its band), which are applied anyway.
	warnings, placed []error
}

// roomMap is one spawned room map: the room LoadRoomData returned and
// what it was spawned from. raw is the room's JSON it last saw and shape
// what a change of needs a new spawn (everything but the tiles, which
// reload in place).
type roomMap struct {
	room  *game.Room
	raw   []byte
	shape string
	// pos is where the map's layers are now: the room position, or where a
	// drag of the overview put them.
	pos gfx.Vec2
}

// RoomMove reports that a room of a world's overview was dragged to a new
// position (a finished drag): X and Y are the room's new "position". The
// session takes it as applied, so the document coming back with the new
// position moves nothing.
type RoomMove struct {
	Room string
	X, Y float32
}

func (RoomMove) event() {}

// RoomOpen is a double click on the room Room in a world's overview with
// the Select room tool, or on empty space of a room view outside the open
// room: the host opens the room view, the path "<world>#<Room>", or the
// overview, the path "<world>", when Room is "" (a double click on no room
// in a room view). The session changes nothing itself, since the host owns
// the path and its tabs.
type RoomOpen struct {
	Room string
}

func (RoomOpen) event() {}

// RoomSelection reports the room selected in the overview after a change:
// a click on a room or on empty space, a text without the room, a room
// view or another file opened. Room is "" for none. The host offers
// commands on it, such as deleting it; nothing in the text changes.
type RoomSelection struct {
	Room string
}

func (RoomSelection) event() {}

// syncRoomSelection reports the overview's selected room when it is not
// the one reported last: "" outside the overview.
func (s *Session) syncRoomSelection() {
	room := ""
	if s.world != nil && s.world.room == "" {
		room = s.world.selectedRoom
	}
	if room == s.roomSelection {
		return
	}
	s.roomSelection = room
	s.emit(RoomSelection{Room: room})
}

// DoubleClick is the longest time from the first click on a room of the
// overview (or on empty space of a room view) to the second for the two to
// open it ([RoomOpen]).
const DoubleClick = 400 * time.Millisecond

// roomClick is the last click (a press and release without a drag) on a
// room of the overview, or on empty space of a room view outside the open
// room (room "" for no room). The zero value is no click.
type roomClick struct {
	room string
	at   time.Time
}

// InWorld reports whether the session edits a native world (its path is a
// *.world.json, with or without a room).
func (s *Session) InWorld() bool { return s.world != nil }

// OpenRoom returns the id of the open room of a world, "" for the overview
// or when no world is open.
func (s *Session) OpenRoom() string {
	if s.world == nil {
		return ""
	}
	return s.world.room
}

// Rooms returns the rooms of the open world, in document order, or nil
// when no world is open.
func (s *Session) Rooms() []Room {
	if s.world == nil {
		return nil
	}
	return append([]Room(nil), s.world.rooms...)
}

// WorldLayer is one draw layer of the open world, as
// [Session.WorldLayerList] lists it.
type WorldLayer struct {
	ID, Name string
	// Kind is the layer's kind (worldfile.KindTiles, KindImage or
	// KindObjects) and Tilesets a tile layer's tilesets, the first being
	// what a cell without a set uses.
	Kind     string
	Tilesets []string
	// YSort and Effect say whether the layer's band is Y-sorted and has a
	// group effect.
	YSort, Effect bool
	// Visible is the world file's "visible": whether the game draws the
	// layer. Hidden is the editor's own toggle
	// ([Session.SetWorldLayerHidden]).
	Visible, Hidden bool
	// PerTile is why the open room draws the tile layer tile by tile
	// although chunks are on or could be, tilemap.PerTileNone for no reason,
	// in the overview and while the room's map has not spawned. It depends on
	// the room's tiles; [WorldLayersChanged] reports a change.
	PerTile tilemap.PerTile
}

// WorldLayerList returns the draw layers of the open world, back to front,
// or nil when no world is open.
func (s *Session) WorldLayerList() []WorldLayer {
	if s.world == nil {
		return nil
	}
	out := append([]WorldLayer(nil), s.world.layerInfos...)
	for i := range out {
		out[i].Hidden = s.worldHidden.ids[out[i].ID]
		out[i].PerTile = s.world.perTile.of(s.world.room, out[i].ID)
	}
	return out
}

// DocumentPos converts the world position p into the position a new
// object's Transform holds in the document: room-local in a world's room
// view, p itself elsewhere.
func (s *Session) DocumentPos(p gfx.Vec2) gfx.Vec2 {
	if s.world == nil || s.world.room == "" {
		return p
	}
	return p.Sub(s.world.pos)
}

// WorldLayers returns the layer table of the open world (the zero table when
// none is open).
func (s *Session) WorldLayers() worldmap.LayerTable {
	if s.world == nil {
		return worldmap.LayerTable{}
	}
	return s.world.table
}

// decodeWorld decodes the world text and, for a room view, the room.
func decodeWorld(text []byte, room string) (*worldfile.File, *worldfile.Room, error) {
	f, err := worldfile.Decode(text)
	if err != nil {
		return nil, nil, fmt.Errorf("editor: %w", err)
	}
	if room == "" {
		return f, nil, nil
	}
	r, err := f.Room(room)
	if err != nil {
		return nil, nil, fmt.Errorf("editor: %w", err)
	}
	return f, r, nil
}

// openWorld opens text, a world document, as the world key: the overview
// for room "", else the room view of room. A game without asset files, such
// as the empty one that stands in for a game.gs that does not load, opens no
// world: that is an error, not the engine's panic.
func (s *Session) openWorld(key, room string, text []byte) error {
	f, r, err := decodeWorld(text, room)
	if err != nil {
		return err
	}
	if s.e.FS() == nil {
		return fmt.Errorf("editor: cannot open world %s: the game has no asset files (did it fail to start?)", key)
	}
	s.closeDocument()
	// No stroke, preview or selection of the old room.
	s.setSelectedCells(cellSet{})
	s.paint = paintState{brush: s.paint.brush, seed: s.paint.seed}
	s.world = &worldView{key: key, room: room, maps: map[string]*roomMap{}}
	s.e.SetWorldData(key, text)
	s.world.update(f, r)
	s.world.text = slices.Clone(text)
	s.keepBrush()
	s.syncWorldHidden()
	s.syncRoomSelection()
	if err := s.world.syncMaps(s, f, text); err != nil {
		s.closeDocument()
		return err
	}
	if r == nil {
		// The overview has no objects: an empty document keeps Apply, the
		// selection and Play working as for a document.
		if err := s.openDocument([]byte(`{"objects":[]}`), f.Name); err != nil {
			s.closeDocument()
			return err
		}
		return nil
	}
	if err := s.openDocument(r.Document(), f.Name); err != nil {
		s.closeDocument()
		return err
	}
	return nil
}

// slices0 copies b.
func slices0(b []byte) []byte { return append([]byte(nil), b...) }

// applyWorld applies a new version of the world text: the room maps
// follow (a changed room's tiles reload in place, a room whose layers or
// position changed is spawned again), and in the room view the open room's
// objects are applied by id like a document. Other rooms' objects
// are never decoded.
func (s *Session) applyWorld(text []byte) error {
	w := s.world
	f, r, err := decodeWorld(text, w.room)
	if err != nil {
		return err
	}
	s.e.SetWorldData(w.key, text)
	prevPos, prevTable, prevLayers := w.pos, w.table, w.layers
	w.update(f, r)
	w.text = slices.Clone(text)
	s.syncWorldHidden()
	s.syncRoomSelection()
	// During a Play that left the room the maps are the director's, which
	// follow the text by themselves; Stop makes the session's own again.
	if !s.rooms.entered {
		if err := w.syncMaps(s, f, text); err != nil {
			return err
		}
	}
	if r == nil {
		s.applied(nil)
		return nil
	}
	// A moved room or a reordered layer list moves every object: set every
	// component again so that they are placed from the document.
	force := w.pos != prevPos || !sameTable(w.table, prevTable)
	err = s.apply(r.Document(), force)
	if errors.Is(err, errPending) {
		s.pending = r.Document()
		return nil
	}
	if err != nil {
		w.pos, w.table, w.layers = prevPos, prevTable, prevLayers
	}
	s.applied(err)
	return err
}

// update takes the rooms, the layer table, the editor block and the open
// room's placement from a decoded text.
func (w *worldView) update(f *worldfile.File, r *worldfile.Room) {
	w.tileSize = gfx.Vec2{X: float32(f.TileSize.X), Y: float32(f.TileSize.Y)}
	w.warnings = nil
	for _, err := range f.OffTiles() {
		w.warn(fmt.Errorf("world: %w", err))
	}
	w.tilesets = w.tilesets[:0]
	for _, ts := range f.Tilesets {
		w.tilesets = append(w.tilesets, ts.ID)
	}
	w.file = f
	w.created = w.created[:0]
	w.rooms = w.rooms[:0]
	for _, ref := range f.Rooms {
		w.rooms = append(w.rooms, Room{ID: ref.ID, Name: ref.Name, Position: vec(ref.Position), Size: vec(ref.Size), Open: f.BordersOf(&ref) != worldfile.BordersClosed, Slides: f.BordersOf(&ref) == worldfile.BordersSlide})
	}
	if !slices.ContainsFunc(w.rooms, func(r Room) bool { return r.ID == w.selectedRoom }) {
		w.selectedRoom = ""
	}
	ids := make([]string, len(f.Layers))
	for i, l := range f.Layers {
		ids[i] = l.ID
	}
	w.table = worldmap.NewLayerTable(ids...)
	w.readEditor(f.Editor)
	w.layerInfos = w.layerInfos[:0]
	for _, l := range f.Layers {
		w.layerInfos = append(w.layerInfos, WorldLayer{ID: l.ID, Name: l.Name, Kind: l.Kind, Tilesets: l.Tilesets, YSort: l.YSort, Effect: l.Effect != nil, Visible: l.IsVisible()})
	}
	if r == nil {
		return
	}
	w.content = r.Layers
	w.contentVersion++
	w.camera = f.Camera.Merge(r.Camera)
	w.pos = vec(r.Position)
	w.prevLayers = w.layers
	w.layers = make(map[string]string, len(r.Objects))
	for _, o := range r.Objects {
		w.layers[o.ID] = o.Layer
	}
}

// gridOf converts a grid of the document's editor block.
func gridOf(g worldfile.Grid) Grid {
	return Grid{CellSize: vec(g.CellSize), Origin: vec(g.Origin)}
}

// readEditor takes the grids and the default layer of the editor block.
// A block that does not decode, a grid whose cell is not positive and a
// layer the world does not have are warnings, and the part is ignored: the
// runtime never reads the block, so it must not stop the editor either.
func (w *worldView) readEditor(raw json.RawMessage) {
	w.worldGrid, w.layerGrids, w.defaultLayer = Grid{}, map[string]Grid{}, ""
	if len(raw) == 0 {
		return
	}
	b, err := worldfile.DecodeEditor(raw)
	if err != nil {
		w.warn(fmt.Errorf("world: %w", err))
		return
	}
	if b.WorldGrid != nil {
		if g := gridOf(*b.WorldGrid); g.Valid() {
			w.worldGrid = g
		} else {
			w.warn(fmt.Errorf("world: editor.worldGrid: cellSize %v is not positive", g.CellSize))
		}
	}
	if l, ok := w.file.Layer(b.DefaultLayer); ok && l.Kind == worldfile.KindObjects {
		w.defaultLayer = b.DefaultLayer
	} else if ok {
		w.warn(fmt.Errorf("world: editor.defaultLayer: %q is a %s layer, not an objects layer", b.DefaultLayer, l.Kind))
	} else if b.DefaultLayer != "" {
		w.warn(fmt.Errorf("world: editor.defaultLayer: unknown layer %q", b.DefaultLayer))
	}
	for id, lg := range b.LayerGrids {
		if _, ok := w.table.Index(id); !ok {
			w.warn(fmt.Errorf("world: editor.layerGrids[%s]: unknown layer", id))
		} else if g := gridOf(lg); g.Valid() {
			w.layerGrids[id] = g
		} else {
			w.warn(fmt.Errorf("world: editor.layerGrids[%s]: cellSize %v is not positive", id, g.CellSize))
		}
	}
}

// warn records a problem of the text that does not stop it from applying.
func (w *worldView) warn(err error) { w.warnings = append(w.warnings, err) }

// grid is the active grid of the world for band (a layer id, "" for none):
// the overview's world grid, else band's layer grid placed at the room,
// else the tile grid from the room's corner. A world without its grids
// falls back to its tile size.
func (w *worldView) grid(band string) Grid {
	if w.room == "" {
		if w.worldGrid.Valid() {
			return w.worldGrid
		}
		return Grid{CellSize: w.tileSize}
	}
	if g, ok := w.layerGrids[band]; ok {
		g.Origin = g.Origin.Add(w.pos)
		return g
	}
	return Grid{CellSize: w.tileSize, Origin: w.pos}
}

// SetBand makes the objects layer id the current band of a world: new
// objects go into it, and its grid (editor.layerGrids) is the one drawn. A
// dragged object snaps to the grid of its own band.
// Selecting an objects layer turns tile painting off.
// "" clears it: new objects then go to editor.defaultLayer. A layer the open world
// does not have as an objects layer is an error, and so is a session
// outside a world.
func (s *Session) SetBand(id string) error {
	if s.world == nil {
		return fmt.Errorf("editor: SetBand: no world is open")
	}
	if id != "" {
		l, ok := s.world.file.Layer(id)
		if !ok {
			return fmt.Errorf("editor: SetBand: the world has no layer %q", id)
		}
		if l.Kind != worldfile.KindObjects {
			return fmt.Errorf("editor: SetBand: layer %q is a %s layer; objects go on objects layers", id, l.Kind)
		}
	}
	s.band = id
	if id != "" && s.paint.brush.Tool != PaintOff {
		b := s.paint.brush
		b.Tool = PaintOff
		s.useBrush(b)
	}
	return nil
}

// Band returns the current band of a world ([Session.SetBand]), "" for
// none or when the band left the world's layers.
func (s *Session) Band() string {
	if s.world == nil {
		return ""
	}
	if _, ok := s.world.table.Index(s.band); !ok {
		return ""
	}
	return s.band
}

// band is the band whose grid a drag snaps to: that of the grabbed object's
// record, else (nothing is dragged, or the object has no layer) sel.
func (w *worldView) band(sel string, s *Session) string {
	if s.mouse.mode == dragNone || len(s.mouse.items) == 0 {
		return sel
	}
	if o := s.objs[s.mouse.items[0].id]; o != nil {
		if l := w.layers[o.root]; l != "" {
			return l
		}
	}
	return sel
}

func vec(v worldfile.Vec) gfx.Vec2 { return gfx.Vec2{X: float32(v.X), Y: float32(v.Y)} }

func sameTable(a, b worldmap.LayerTable) bool {
	if a.Len() != b.Len() {
		return false
	}
	for i := range a.Len() {
		if a.ID(i) != b.ID(i) {
			return false
		}
	}
	return true
}

// syncMaps makes the spawned room maps match f: every room, so that the
// room view shows the open room's neighbors too (drawRooms dims them). A
// room whose JSON did not change is left alone, one
// whose shape (anything but its tiles) changed is spawned again, and one
// whose tiles changed reloads in place through SetWorldData.
func (w *worldView) syncMaps(s *Session, f *worldfile.File, text []byte) error {
	sig, err := layerSignature(f.Layers)
	if err != nil {
		return fmt.Errorf("editor: layers: %w", err)
	}
	layersChanged := sig != w.layerSig
	want := map[string]bool{}
	for _, ref := range f.Rooms {
		want[ref.ID] = true
		m := w.maps[ref.ID]
		if m != nil && !layersChanged && bytes.Equal(m.raw, ref.Raw) {
			continue
		}
		shape, err := roomShape(ref.Raw)
		if err != nil {
			return fmt.Errorf("editor: rooms[%s]: %w", ref.ID, err)
		}
		pos := vec(ref.Position)
		// The overview moves a map whose room only moved; the room view
		// spawns it again, so that its collision moves too.
		if m != nil && !layersChanged && m.shape == shape && (m.pos == pos || w.room == "") {
			m.raw = slices0(ref.Raw)
			s.moveMap(m, pos)
			continue
		}
		// The old map shows until the new one takes its place: unloading it
		// here would leave the room blank for a frame or more.
		var old *game.Room
		if m != nil {
			old = m.room
		}
		// Only the open room shows its own effect values; the overview shows
		// the world's.
		opts := tilemap.SpawnOptions{NoObjects: true, KeepEffects: ref.ID != w.room}
		l, err := s.e.ReplaceRoomData(old, w.key, ref.ID, text, opts)
		if err != nil {
			s.e.UnloadRoom(old)
			delete(w.maps, ref.ID)
			return err
		}
		w.maps[ref.ID] = &roomMap{room: l, raw: slices0(ref.Raw), shape: shape, pos: pos}
	}
	for id, m := range w.maps {
		if !want[id] {
			s.e.UnloadRoom(m.room)
			delete(w.maps, id)
		}
	}
	w.layerSig = sig
	return nil
}

// spawnedOpenRoom returns the room of the open room's map, nil in the
// overview, outside a world and while the map has not spawned.
func (s *Session) spawnedOpenRoom() *game.Room {
	if s.world == nil || s.world.room == "" {
		return nil
	}
	if m := s.world.maps[s.world.room]; m != nil && m.room.Spawned() {
		return m.room
	}
	return nil
}

// layerSignature is the world's layers as text, without what no spawned map
// depends on: their names and custom properties.
func layerSignature(layers []worldfile.Layer) (string, error) {
	layers = slices.Clone(layers)
	for i := range layers {
		layers[i].Name, layers[i].Props = "", nil
	}
	b, err := json.Marshal(layers)
	return string(b), err
}

// roomShape is the room's JSON without its objects, position, size, name,
// custom properties, borders, effect values (the engine follows those by
// itself) and its layers' tiles: what the spawned map entities
// depend on (the rectangles of its cells and its pictures), compacted. The
// world's layer settings are in syncMaps' layer signature.
func roomShape(raw []byte) (string, error) {
	var room map[string]json.RawMessage
	if err := json.Unmarshal(raw, &room); err != nil {
		return "", err
	}
	delete(room, "objects")
	delete(room, "position") // a moved room's map moves (syncMaps)
	delete(room, "size")     // the spawned layers do not depend on it
	delete(room, "name")
	delete(room, "props")
	delete(room, "borders")
	delete(room, "effects")
	var layers map[string]map[string]json.RawMessage
	if ml, ok := room["layers"]; ok {
		if err := json.Unmarshal(ml, &layers); err != nil {
			return "", err
		}
	}
	for _, l := range layers {
		delete(l, "tiles")
	}
	delete(room, "layers")
	b, err := json.Marshal(struct {
		Room   map[string]json.RawMessage
		Layers map[string]map[string]json.RawMessage
	}{room, layers})
	return string(b), err
}

// moveMap moves the spawned layers of m to pos. A map that has not spawned
// yet spawns at its room's position from the text, which is pos.
func (s *Session) moveMap(m *roomMap, pos gfx.Vec2) {
	d := pos.Sub(m.pos)
	m.pos = pos
	if d == (gfx.Vec2{}) {
		return
	}
	w := s.e.World()
	for _, en := range m.room.Map().Layers {
		if t := ecs.GetCompOrNil[gfx.Transform](w, en); t != nil {
			t.Pos, t.Prev.Pos = t.Pos.Add(d), t.Prev.Pos.Add(d)
		}
	}
}

// roomAt returns the index of the room of the overview under the world
// position p: the last in document order, which draws on top.
func (w *worldView) roomAt(p gfx.Vec2) (int, bool) {
	for i := len(w.rooms) - 1; i >= 0; i-- {
		r := w.rooms[i].Rect()
		if p.X >= r.Min.X && p.X <= r.Max.X && p.Y >= r.Min.Y && p.Y <= r.Max.Y {
			return i, true
		}
	}
	return 0, false
}

// pressRoom selects the room under world position world, or starts dragging
// it when it is already selected. Rooms are only selected in the overview:
// it has no objects.
func (s *Session) pressRoom(cur, world gfx.Vec2) bool {
	v := s.world
	if v == nil || v.room != "" || v.roomTool != RoomToolSelect {
		return false
	}
	i, ok := v.roomAt(world)
	if !ok {
		v.selectedRoom = ""
		s.syncRoomSelection()
		return false
	}
	ms := &s.mouse
	r := v.rooms[i]
	if v.selectedRoom != r.ID {
		v.selectedRoom = r.ID
		s.syncRoomSelection()
		ms.mode, ms.boxFrom, ms.moved = dragRoomSelect, cur, false
		ms.room = r.ID
		return true
	}
	ms.mode, ms.grab, ms.moved = dragRoom, world, false
	ms.room, ms.roomStart = r.ID, r.Position
	return true
}

// roomGrid is the grid every room edit of the overview is rounded to: the
// overview grid whatever the snap mode is, or whole pixels while Alt is held.
// Rooms are laid out on the world grid, so the snap mode (made for objects)
// and the Ctrl toggle do not apply to them. In a world with a tile layer it
// is also whole tiles, so that no edit puts tiles between two cells: the
// common multiple of both grids, and the tile grid while Alt is held.
func (s *Session) roomGrid() Grid {
	g := s.ActiveGrid()
	if s.alt {
		g = pixelGrid
	}
	if tile, ok := s.world.tileGrid(); ok {
		g = Grid{CellSize: commonCell(g.CellSize, tile.CellSize), Origin: tile.Snap(g.Origin, bothAxes)}
	}
	return g
}

// roomSnap rounds p to [Session.roomGrid] on the axes in axes (see
// [Grid.Snap]).
func (s *Session) roomSnap(p, axes gfx.Vec2) gfx.Vec2 { return s.roomGrid().Snap(p, axes) }

// tileGrid is the grid the tiles of every room sit on, the tile size counted
// from the world's origin; ok is false for a world without a tile layer,
// whose rooms are free.
func (w *worldView) tileGrid() (g Grid, ok bool) {
	if w.file == nil || !w.file.HasTiles() {
		return Grid{}, false
	}
	return Grid{CellSize: w.tileSize}, true
}

// clickRoom takes a click on the room id ("" for no room, in a room view):
// a second click on it within [DoubleClick] of the first reports a
// [RoomOpen].
func (s *Session) clickRoom(id string) {
	now := s.now()
	if last := s.lastRoomClick; !last.at.IsZero() && last.room == id && now.Sub(last.at) <= DoubleClick {
		s.lastRoomClick = roomClick{}
		s.emit(RoomOpen{Room: id})
		return
	}
	s.lastRoomClick = roomClick{room: id, at: now}
}

// clickAway takes a click on empty space (no object) at world position p.
// In a room view, outside the open room, it is a click on the room under p,
// or on no room (the overview): a second one within [DoubleClick] reports a
// [RoomOpen] (see [Session.clickRoom]). Anywhere else it breaks a double
// click.
func (s *Session) clickAway(p gfx.Vec2) {
	v := s.world
	if v == nil || v.room == "" || v.inOpenRoom(p) {
		s.lastRoomClick = roomClick{}
		return
	}
	target := ""
	if i, ok := v.roomAt(p); ok {
		target = v.rooms[i].ID
	}
	s.clickRoom(target)
}

// inOpenRoom reports whether the world position p is inside the open room.
// It wins over a neighbor overlapping it, since the room view draws the
// open room in front.
func (w *worldView) inOpenRoom(p gfx.Vec2) bool {
	i := slices.IndexFunc(w.rooms, func(r Room) bool { return r.ID == w.room })
	if i < 0 {
		return false
	}
	r := w.rooms[i].Rect()
	return p.X >= r.Min.X && p.X <= r.Max.X && p.Y >= r.Min.Y && p.Y <= r.Max.Y
}

// emitRoomMove reports the dragged room's position as a RoomMove, unless the
// drag ended where it began. (ms.roomStart outlives the drag, which only
// resets the mode.)
func (s *Session) emitRoomMove(id string) {
	for _, r := range s.world.rooms {
		if r.ID == id {
			if r.Position != s.mouse.roomStart {
				s.emit(RoomMove{Room: id, X: r.Position.X, Y: r.Position.Y})
			}
			return
		}
	}
}

// closeWorld unloads the room maps and leaves the world stage.
func (s *Session) closeWorld() {
	if s.world == nil {
		return
	}
	s.stopRooms()
	for _, m := range s.world.maps {
		s.e.UnloadRoom(m.room)
	}
	s.world = nil
	s.syncRoomSelection()
}

// placeWorld places what apply just set on an object of the room view:
// a root's Transform moves by the room position, and the drawn components'
// sublayer offsets move into the band of the record's layer. set are the
// keys of the components apply set.
func (s *Session) placeWorld(w *ecs.World, en ecs.Entity, root string, set []string) {
	v := s.world
	if v == nil || v.room == "" {
		return
	}
	if i := slices.IndexFunc(v.rooms, func(r Room) bool { return r.ID == v.room }); i >= 0 {
		worldmap.CropToRoom(w, en, v.rooms[i].Rect())
	}
	var drawn bool
	for _, k := range set {
		if k == TransformKey && !ecs.HasComp[hierarchy.Parent](w, en) {
			t := ecs.GetComp[gfx.Transform](w, en)
			t.Pos = t.Pos.Add(v.pos)
		}
		drawn = drawn || worldDrawnKeys[k]
	}
	if !drawn {
		return
	}
	if err := worldmap.ResolveLayers(w, en, v.table, v.layers[root]); err != nil {
		v.placed = append(v.placed, fmt.Errorf("world: rooms[%s].objects[%s]: %w", v.room, root, err))
	}
}

// documentValue returns component v (a pointer to the component key of o's
// entity) as the document holds it: in a room view a root's Transform is
// local to the room, and a panel keeps the Layer of the document, because
// the live one is moved into the band of its world layer or follows its
// parent. Other components return v: the viewport edits only Transform,
// Parent, Motion and the size of a panel.
func (s *Session) documentValue(o *object, key string, v any) any {
	switch c := v.(type) {
	case *gfx.NineSlice:
		panel := *c
		panel.Layer = o.documentLayer(key)
		return &panel
	case *gfx.ParallaxPanel:
		panel := *c
		panel.Layer = o.documentLayer(key)
		return &panel
	case *gfx.Transform:
		vw := s.world
		if vw == nil || vw.room == "" || ecs.HasComp[hierarchy.Parent](s.e.World(), o.entity) {
			return v
		}
		local := *c
		local.Pos = local.Pos.Sub(vw.pos)
		return &local
	}
	return v
}

// documentLayer is the Layer of the drawn component key as the last applied
// document has it.
func (o *object) documentLayer(key string) int16 {
	var drawn struct{ Layer int16 }
	// The document was decoded before, so its JSON is valid; a component
	// without a Layer is on layer 0.
	_ = json.Unmarshal([]byte(o.comps[key]), &drawn)
	return drawn.Layer
}

// layerChanged reports whether the record id changed its "layer" in the
// last applied text.
func (w *worldView) layerChanged(id string) bool {
	return w != nil && w.prevLayers != nil && w.prevLayers[id] != w.layers[id]
}

// worldDrawnKeys are the components whose Layer a world band resolves
// (worldmap.ResolveLayers) and Parent, which decides whether it does. In
// the room view apply sets them all whenever it sets one, because
// resolving adds the band base to every drawn layer of the entity at once.
var worldDrawnKeys = map[string]bool{"Sprite": true, "NineSlice": true, "ParallaxPanel": true, "Label": true, "ParticleEmitter": true, "Parent": true}

// roomColor is the outline of the rooms in the overview, and of the open
// room in the room view.
var roomColor = color.RGBA{R: 90, G: 160, B: 220, A: 220}

// roomSelectedColor highlights the selected room and its resize handles.
var roomSelectedColor = color.RGBA{R: 255, G: 220, B: 80, A: 255}

// neighborDim darkens the rooms around the open room in the room view, so
// that the open room stands out while its surroundings stay readable.
var neighborDim = color.RGBA{A: 150}

// openRoomBorder is the width, in gizmo pixels, of the border drawn just
// outside the open room in the room view.
const openRoomBorder = 2

// drawRooms outlines the rooms of the overview; in the room view it dims
// the other rooms and borders the open one.
func (s *Session) drawRooms(screen ebiten.FinalScreen) {
	if s.world == nil {
		return
	}
	if s.world.room != "" {
		s.drawRoomView(screen)
		return
	}
	for _, r := range s.world.rooms {
		c := roomColor
		if s.world.room == "" && r.ID == s.world.selectedRoom {
			c = roomSelectedColor
			s.strokeRoomOutline(screen, s.windowRect(r.Rect()), c, roomOutlineWidth)
			continue
		}
		s.strokeRect(screen, s.windowRect(r.Rect()), c)
	}
	s.drawOpenBorders(screen)
	s.drawNewRooms(screen)
}

// drawRoomView dims every room but the open one and draws a border just
// outside the open room, so that it does not cover the room's edge tiles.
func (s *Session) drawRoomView(screen ebiten.FinalScreen) {
	for _, r := range s.world.rooms {
		if r.ID == s.world.room {
			continue
		}
		wr := s.windowRect(r.Rect())
		s.fillRect(screen, wr.Min.X, wr.Min.Y, wr.Max.X-wr.Min.X, wr.Max.Y-wr.Min.Y, neighborDim)
	}
	for _, r := range s.world.rooms {
		if r.ID == s.world.room {
			s.strokeRoomOutline(screen, s.windowRect(r.Rect()).Grow(openRoomBorder*s.gizmoPx()), roomColor, openRoomBorder)
			s.drawCameraFrame(screen, r.Rect())
		}
	}
}

// worldBounds is what Frame fits without objects: every room in the
// overview, the open room in the room view.
func (s *Session) worldBounds() (gfx.Rect, bool) {
	var all gfx.Rect
	found := false
	for _, r := range s.world.rooms {
		if s.world.room != "" && r.ID != s.world.room {
			continue
		}
		rr := r.Rect()
		if !found {
			all, found = rr, true
			continue
		}
		all = normRect(gfx.Vec2{X: min(all.Min.X, rr.Min.X), Y: min(all.Min.Y, rr.Min.Y)},
			gfx.Vec2{X: max(all.Max.X, rr.Max.X), Y: max(all.Max.Y, rr.Max.Y)})
	}
	return all, found
}

// DefaultBand returns the world layer a new object of the open room goes
// into: the current band ([Session.SetBand]), else the document's
// editor.defaultLayer, else "" (the object gets no "layer"). Outside a
// room view it returns "".
func (s *Session) DefaultBand() string {
	if s.world == nil || s.world.room == "" {
		return ""
	}
	if b := s.Band(); b != "" {
		return b
	}
	return s.world.defaultLayer
}

// Warnings returns the problems of the open world that do not stop it from
// opening or applying, each an error whose text starts with "world: ":
//
//   - a part of the editor block that is ignored;
//   - a drawn object of the open room without a "layer", or with a
//     sublayer offset outside its band (it draws at its authored Layer);
//   - an object whose LayerOffset chain puts its layer outside the band of
//     the ancestor it is based on.
//
// It is nil outside a world. The chain check reads the live components, so
// call it after the document was applied.
func (s *Session) Warnings() []error {
	v := s.world
	if v == nil {
		return nil
	}
	out := append(append([]error(nil), v.warnings...), v.placed...)
	if v.room == "" {
		return out
	}
	w := s.e.World()
	for _, id := range s.order {
		o := s.objs[id]
		if o == nil || !w.IsAlive(o.entity) {
			continue
		}
		layer, base, ok := relativeLayer(w, o.entity)
		if !ok || bandOf(layer) == bandOf(base) {
			continue
		}
		band := "outside the world's layers"
		if i := bandOf(base); i >= 0 && i < v.table.Len() {
			band = fmt.Sprintf("of layer %q", v.table.ID(i))
		}
		out = append(out, fmt.Errorf("world: rooms[%s].objects[%s]: its LayerOffset chain puts it on render layer %d, outside the band %s", v.room, id, layer, band))
	}
	return out
}

// bandOf is the index of the world layer whose band holds render layer l
// (negative below the first).
func bandOf(l int16) int {
	b := int(l) / worldmap.Stride
	if l < 0 && int(l)%worldmap.Stride != 0 {
		b--
	}
	return b
}

// relativeLayer returns the render layer the hierarchy gives the drawn
// components of en, a LayerRelative child, and the layer of the ancestor
// that layer is based on, as hierarchy.System does it: en's LayerOffset
// plus those of its relative ancestors, on top of the nearest ancestor
// that draws. ok is false for an entity that does not draw, is not a
// relative child or has no drawing ancestor.
func relativeLayer(w *ecs.World, en ecs.Entity) (layer, base int16, ok bool) {
	p := ecs.GetCompOrNil[hierarchy.Parent](w, en)
	if p == nil || p.Local.LayerMode != hierarchy.LayerRelative {
		return 0, 0, false
	}
	if _, draws := drawnLayer(w, en); !draws {
		return 0, 0, false
	}
	acc := int32(p.Local.LayerOffset)
	for depth := 0; depth < hierarchy.MaxDepth; depth++ {
		anc := p.Entity
		if !w.IsAlive(anc) {
			return 0, 0, false
		}
		pp := ecs.GetCompOrNil[hierarchy.Parent](w, anc)
		if pp != nil && pp.Local.LayerMode == hierarchy.LayerRelative {
			acc += int32(pp.Local.LayerOffset)
			p = pp
			continue
		}
		if l, draws := drawnLayer(w, anc); draws {
			return int16(max(-32768, min(32767, acc+int32(l)))), l, true
		}
		if pp == nil {
			return 0, 0, false
		}
		p = pp
	}
	return 0, 0, false
}

// drawnLayer returns the Layer of en's first drawn component, as the
// hierarchy reads it.
func drawnLayer(w *ecs.World, en ecs.Entity) (int16, bool) {
	if c := ecs.GetCompOrNil[gfx.Sprite](w, en); c != nil {
		return c.Layer, true
	}
	if c := ecs.GetCompOrNil[gfx.NineSlice](w, en); c != nil {
		return c.Layer, true
	}
	if c := ecs.GetCompOrNil[gfx.ParallaxPanel](w, en); c != nil {
		return c.Layer, true
	}
	if c := ecs.GetCompOrNil[gfx.Label](w, en); c != nil {
		return c.Layer, true
	}
	if c := ecs.GetCompOrNil[gfx.ParticleEmitter](w, en); c != nil {
		return c.Layer, true
	}
	return 0, false
}

// tilesetIndex returns the index of the world's tileset id.
func (w *worldView) tilesetIndex(id string) (int, bool) {
	i := slices.Index(w.tilesets, id)
	return i, i >= 0
}

// mapAsset is h as the generic asset handle, for Version.
func mapAsset(h tilemap.MapHandle) asset.Handle[tilemap.Map] {
	return asset.HandleOf[tilemap.Map](h.Ref)
}
