// Package bridge connects an editor.Session to a host over JSON messages:
// an editor host such as Weakpixel Studio (through its web view, see transport_js.go) or, in
// tests, a fake. The protocol is transport-agnostic; doc/design/editor.md
// lists every message.
//
// Game → host: ready, applied, objects, selection, edit, mode, create,
// createAll, copied, roomsCopy, contextMenu, choose, camera, rooms, layers, roomMove, roomsMove, roomOpen, roomSelection, roomCreate,
// roomResize, roomCamera, roomTool, transitions, collisionCategories, brush, tileSelection, tiles, tileLayerResize, screenshot, entities, status, scriptParams, error. Host → game: document, open, assetsChanged, select, drop, create, copy, paste, duplicate, pasteRooms, duplicateRooms,
// assetField, play, stop, step, pause, frame, camera, settings, visible,
// worldLayerHidden, previewTransition, tileSelection, screenshot, inspect, status, input, scriptParams.
package bridge

import (
	"encoding/json"

	"github.com/weakpixel/engine/editor"
	"github.com/weakpixel/engine/editor/hostlink"
	"github.com/weakpixel/engine/formats/fileformat"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/tilemap"
)

// Version is the protocol version, sent in "ready". A host refuses a game
// with a version it does not know. It is [hostlink.Version], which the tool
// shell sends too.
const Version = hostlink.Version

// The capabilities a bridge advertises in "ready" (see
// doc/design/editor-protocol.md#capabilities): a host enables what needs
// a feature only when the game lists it, and ignores names it does not
// know.
const (
	// CapStagePlay: the build plays its prefab stage (Play, Pause, Step
	// and Stop work there).
	CapStagePlay = "stage.play"
	// CapScreenshot: the host may send "screenshot". The name and meaning
	// are the tool protocol's.
	CapScreenshot = "screenshot.capture"
	// CapClipboard: the host may send "copy", "paste" and "duplicate" for the
	// objects of a room or a prefab, and the build sends "copied" and
	// "createAll".
	CapClipboard = "edit.clipboard"
	// CapLayerEffectsToggle: "settings" takes "layerEffects" to turn the
	// effects of all layers off and on in edit mode.
	CapLayerEffectsToggle = "layer-effects.toggle"
	// CapScriptsToggle: "settings" takes "scripts" to turn script
	// behaviors off and on.
	CapScriptsToggle = "scripts.toggle"
	// CapScriptParams: the host may send "scriptParams".
	CapScriptParams = "scripts.params"
	// CapGameScript: the build is the level editor of a script game and
	// builds its game from the page's game.gs text. Not in [Capabilities]:
	// the script runtime adds it with [Bridge.AddCapability].
	CapGameScript = "game.script"
	// CapGameConfig: the build reads the page's game.json text too. The
	// script runtime adds it, like CapGameScript.
	CapGameConfig = "game.config"
	// CapGameRunWorld: the wpix-runtime of the same release takes --world,
	// --room and --spawn. The script runtime adds it, like CapGameScript.
	CapGameRunWorld = "game.run-world"
	// CapWorldRooms: the build opens native worlds (*.world.json, the
	// overview, and a room with "#<room>"), sends "rooms", "layers",
	// "roomMove", "roomOpen", "roomCreate", "roomResize", "roomTool",
	// "tiles" and "tileLayerResize", takes "settings.roomTool", and puts
	// "room" on "edit", "create" and "field" in a world.
	CapWorldRooms = "world.rooms"
	// CapWorldLayerHidden: the host may send "worldLayerHidden", and
	// "layers" carries "visible" and "hidden".
	CapWorldLayerHidden = "world.layer-hidden"
	// CapWorldRoomEffects: the build reads the "effects" of a world's rooms,
	// so a host may write them.
	CapWorldRoomEffects = "world.room-effects"
	// CapWorldRoomOwnEffects: those effects may set every option, also of a
	// layer without an effect in the world, and turn one off. An older build
	// refuses such a world.
	CapWorldRoomOwnEffects = "world.room-own-effects"
	// CapWorldRoomMultiSelect: "settings" takes "roomMultiSelect", with which
	// the build sends "roomsMove" and more than one of "rooms" in
	// "roomSelection".
	CapWorldRoomMultiSelect = "world.room-multi-select"
	// CapWorldRoomCopy: the host may send "pasteRooms" and "duplicateRooms", and
	// the build answers with "roomsCopy".
	CapWorldRoomCopy = "world.room-copy"
	// CapWorldRoomCamera: the build reads "camera.anchor" of a world's rooms, so
	// a host may write it, and "settings" takes "roomCamera", with which the
	// build sends "roomCamera". An older build refuses such a world.
	CapWorldRoomCamera = "world.room-camera"
	// CapContextMenu: the build sends "contextMenu", and "create", "paste" and
	// "pasteRooms" take "at".
	CapContextMenu = "edit.context-menu"
	// CapWorldTransitions: the build sends "transitions", the names of the
	// game's room transitions, and takes "previewTransition".
	CapWorldTransitions = "world.transitions"
	// CapCollisionCategories: colliders and tile layers ("collisionCategory")
	// name their collision categories, any name is allowed, and the build
	// sends "collisionCategories", the names in use. An older build has
	// numbers in colliders and "collisionLayer".
	CapCollisionCategories = "collision.categories"
	// CapWorldLayerChunks: the build reads "chunked" of a world's tile
	// layers, so a host may write it, and "layers" carries "perTile".
	CapWorldLayerChunks = "world.layer-chunks"
	// CapWorldImageScroll: the build reads "scroll" of a world's image
	// layers, so a host may write it. An older build refuses such a world.
	CapWorldImageScroll = "world.image-scroll"
	// CapWorldEffectFrom: the build reads "effectFrom" of a world's layers,
	// an effect over several of them. An older build refuses such a world.
	CapWorldEffectFrom = "world.effect-from"
	// CapPostEffects: the build reads "post" of game.json, and "settings"
	// takes "post" to show the effects in edit mode. An older build refuses
	// such a game.json.
	CapPostEffects = "game.post"
	// CapPostLive: the host may send "postEffects", so a change of "post" in
	// game.json needs no new page. Not in [Capabilities]: only a build that
	// reads game.json has it ([Bridge.OnPostEffects]).
	CapPostLive = "game.post-live"
	// CapWorldLayerGlow: the build reads "glow" of a layer's effect, in a
	// world and in a room. An older build ignores it.
	CapWorldLayerGlow = "world.layer-glow"
	// CapWorldScreenLayers: the build reads "screen" of a world's objects layers,
	// so a host may write it, and "layers" tells it. An older build refuses
	// such a world and has its screen layers in game.json.
	CapWorldScreenLayers = "world.screen-layers"
	// CapWorldOneWayTiles: the build reads "oneWay" of a world's tile
	// layers, so a host may write it. An older build refuses such a world.
	CapWorldOneWayTiles = "world.one-way-tiles"
	// CapWorldTileTools: "settings.brush" takes "stamp" and the tools "fill",
	// "rect" and "ellipse", and the build sends "brush".
	CapWorldTileTools = "world.tile-tools"
	// CapWorldTileSelection: "settings.brush" takes "random" and the tools
	// "select", "wand" and "same", the host may send "tileSelection", and the
	// build sends it.
	CapWorldTileSelection = "world.tile-selection"
	// CapObjectParallaxPanel: the build has the component ParallaxPanel, so a
	// host may offer it.
	CapObjectParallaxPanel = "object.parallax-panel"
)

// Capabilities are what every bridge advertises, sorted. A build adds its own
// with [Bridge.AddCapability].
var Capabilities = []string{CapCollisionCategories, CapClipboard, CapContextMenu, CapPostEffects, CapLayerEffectsToggle, CapObjectParallaxPanel, CapScreenshot, CapScriptParams, CapScriptsToggle, CapStagePlay, CapWorldEffectFrom, CapWorldImageScroll, CapWorldLayerChunks, CapWorldLayerGlow, CapWorldLayerHidden, CapWorldOneWayTiles, CapWorldRoomCamera, CapWorldRoomCopy, CapWorldRoomEffects, CapWorldRoomMultiSelect, CapWorldRoomOwnEffects, CapWorldRooms, CapWorldScreenLayers, CapWorldTileSelection, CapWorldTileTools, CapWorldTransitions}

// AssetKinds maps file suffixes to the asset kind (x-asset) of the field a
// file of that type usually goes into, which a file dropped on the canvas
// fills ([fileformat.MainField]). No suffix ends in another one. It is sent
// in "ready"; an older host picks a field's files by it.
var AssetKinds = assetKinds()

func assetKinds() map[string]string {
	out := map[string]string{}
	for _, k := range fileformat.Kinds() {
		if field := fileformat.MainField(k); field != "" {
			for _, s := range k.Suffixes() {
				out[s] = field
			}
		}
	}
	return out
}

// FieldFiles maps the asset kind of a field (x-asset) to the suffixes of
// every file the field takes: an audio file fits a sound and a music field,
// a sprite sheet a sprite field. It is sent in "ready" for the host's asset
// pickers.
var FieldFiles = fieldFiles()

func fieldFiles() map[string][]string {
	out := map[string][]string{}
	for _, field := range fileformat.Fields() {
		for _, k := range fileformat.FieldFiles(field) {
			out[field] = append(out[field], k.Suffixes()...)
		}
	}
	return out
}

// kindOf returns the asset kind of the field a file dropped on the canvas
// goes into, or "".
func kindOf(p string) string { return fileformat.MainField(fileformat.KindOf(p)) }

// inbound is any message from the host; Type selects which fields are set.
type inbound struct {
	Type string `json:"type"`
	// postEffects: the list as "post" of game.json has it.
	Effects json.RawMessage `json:"effects"`
	// document, open
	Text string `json:"text"`
	// assetsChanged
	Paths []string `json:"paths"`
	// select: IDs (also of "copy" and "duplicate"), and Reveal to pan the camera to them when they are off
	// screen.
	IDs    []string `json:"ids"`
	Reveal bool     `json:"reveal"`
	// worldLayerHidden: Layer (the world layer's id) and Hidden. The
	// editor hides the layer in its view only; the world file is unchanged.
	Layer  string `json:"layer"`
	Hidden bool   `json:"hidden"`
	// open: Path is the file's asset key (relative to the asset root).
	// drop: the file (relative to the asset root), where it landed in
	// window (device) pixels on the canvas, and the chosen Option (a
	// feature or component key) after a "choose".
	Path   string  `json:"path"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Option string  `json:"option"`
	// create: Preset (a preset key), or Prefab (a prefab key) for an
	// instance of it; neither for an object with only a Transform.
	Preset string `json:"preset"`
	// assetField: the object, the field (component key
	// first, then property names) and Path, the dropped file.
	Prefab string `json:"prefab"`
	// paste: Clip is what "copied" had.
	Clip *editor.Clip `json:"clip"`
	// create, paste, pasteRooms: At is where, in window (device) pixels as X
	// and Y of drop. Without it create uses the view center and the others the
	// mouse.
	At *vec `json:"at"`
	// pasteRooms, duplicateRooms: the ids of the rooms.
	Rooms []string `json:"rooms"`
	ID    string   `json:"id"`
	Field []string `json:"field"`
	// camera: the editor camera's world position (X, Y, shared with drop's
	// window position) and Zoom.
	Zoom float32 `json:"zoom"`
	// settings: the drag snap mode ("pixel", "grid" or "free", see
	// editor.SnapMode), the grid step in world units (greater than 0) and
	// whether its lines show, the collider outlines of edit mode, the
	// world stage's background in edit mode and the prefab stage's background.
	// Each part is applied only when present.
	Snap *string `json:"snap"`
	// Grid is a number (square cells at the origin) or
	// {"cellSize": {x, y}, "origin": {x, y}}.
	Grid json.RawMessage `json:"grid"`
	// Brush is the tile brush of a world's room view (Session.SetBrush).
	Brush *brushSetting `json:"brush"`
	// RoomTool is what the left button does in a world's overview:
	// "select" or "create" (Session.SetRoomTool).
	RoomTool *string `json:"roomTool"`
	// RoomMultiSelect lets the user select several rooms of the overview
	// (Session.SetRoomMultiSelect).
	RoomMultiSelect *bool `json:"roomMultiSelect"`
	// RoomCamera lets the user drag the static camera of a room
	// (Session.SetRoomCameraDrag).
	RoomCamera *bool `json:"roomCamera"`
	// Band is the current world layer (Session.SetBand), "" for none.
	Band      *string `json:"band"`
	ShowGrid  *bool   `json:"showGrid"`
	Colliders *bool   `json:"colliders"`
	// Animate lets the document animate in edit mode (default) or freezes it
	// (Session.SetAnimate).
	Animate *bool `json:"animate"`
	// Scripts turns script execution on (default) or off, in a document and
	// in the prefab stage (Session.SetScripts).
	Scripts *bool `json:"scripts"`
	// Post shows the post effects of game.json in edit mode too (default
	// off, Session.SetPostShown).
	Post *bool `json:"post"`
	// LayerEffects shows (default) or hides the effects of all layers in edit
	// mode (Session.SetLayerEffects).
	LayerEffects *bool         `json:"layerEffects"`
	Stage        *stageSetting `json:"stage"`
	// Background is the world stage's background in edit mode ("#rrggbb",
	// "" for the game's own).
	Background *string `json:"background"`
	// Rate is the tick rates of pacing (editor.Rates); missing parts keep
	// their value.
	Rate *rateSetting `json:"rate"`
	// GizmoScale is the size of the selection's gizmos, 1 to 3
	// (Session.SetGizmoScale).
	GizmoScale *float32 `json:"gizmoScale"`
	// previewTransition: Name of the transition ("" for the default) and
	// Target, the room it goes to.
	Name   string `json:"name"`
	Target string `json:"target"`
	// tileSelection: what to do with the selected tiles (Session.TileSelection):
	// "copy", "cut", "delete", "all" or "none".
	Command string `json:"command"`
	// visible: whether the host shows the view.
	Visible *bool `json:"visible"`
	// pause: Paused.
	Paused bool `json:"paused"`
	// inspect: IDs (none: every object of the document), Components (keys;
	// none: all), All for the entities without a document id too, and
	// Limit (0: 100).
	Components []string `json:"components"`
	All        bool     `json:"all"`
	Limit      int      `json:"limit"`
	// input: Keys held (input.Key names), Mouse, Pad and Ticks (0: 1).
	Keys  []string    `json:"keys"`
	Mouse *inputMouse `json:"mouse"`
	Pad   *inputPad   `json:"pad"`
	Ticks int         `json:"ticks"`
}

// rateSetting is the "rate" part of a settings message, in ticks per
// second; nil keeps a rate.
type rateSetting struct {
	Idle   *int `json:"idle"`
	Active *int `json:"active"`
	Hidden *int `json:"hidden"`
}

// brushSetting is the "brush" part of a settings message: Tool (a name of
// editor.PaintTool), the world's tile layer and the stamp to paint. Without
// Stamp, the stamp is the single tile Tile of the layer's tileset Set ("" for
// its first) with the flips by name ("horizontal", "vertical", "diagonal").
type brushSetting struct {
	Tool  string        `json:"tool"`
	Layer string        `json:"layer"`
	Stamp *editor.Stamp `json:"stamp"`
	Set   string        `json:"set"`
	Tile  int           `json:"tile"`
	Flip  []string      `json:"flip"`
	// Random paints random tiles of the stamp.
	Random bool `json:"random"`
}

// stageSetting is the "stage" part of a settings message: the prefab
// stage's background ("#rrggbb", "" keeps it).
type stageSetting struct {
	Background string `json:"background"`
}

// Outbound messages. Each has its own type so empty lists are sent as [].

type readyMsg struct {
	Type    string `json:"type"` // "ready"
	Version int    `json:"version"`
	// Components is every registered component type: an object may hold
	// any of them.
	Components []god.ComponentSchema `json:"components"`
	AssetKinds map[string]string     `json:"assetKinds"`
	FieldFiles map[string][]string   `json:"fieldFiles"`
	// Features and Presets are the registered editor features and presets
	// (see god.Feature), sorted by key; empty when the build declares none.
	Features []god.Feature `json:"features"`
	Presets  []god.Preset  `json:"presets"`
	// Capabilities are the features the game supports, sorted
	// ([Capabilities]).
	Capabilities []string `json:"capabilities"`
}

// appliedMsg answers every "document" and "open": Error is "" when it was applied. A
// document that waits for prefabs is answered once they loaded, and a
// prefab change that re-applied the document sends one unasked.
type appliedMsg struct {
	Type  string `json:"type"` // "applied"
	Error string `json:"error"`
}

// ObjectInfo is one object of the document, for the host's outline. Prefab is
// the prefab key of an instance.
type ObjectInfo struct {
	ID     string `json:"id"`
	Prefab string `json:"prefab,omitempty"`
	// Part is the id within the prefab of an object of a multi-object
	// instance that is not its root ("sword"); its ID is "<root id>/<part>".
	Part string `json:"part,omitempty"`
	// Layer is the "layer" of the object's record in the open room of a
	// world (a part has its root's); "" outside a world.
	Layer string `json:"layer,omitempty"`
	// Parent is the id of the object the object's Parent points at; "" for
	// none or a parent that is not an object of the document.
	Parent string `json:"parent,omitempty"`
	// Components are the keys of the object's components as applied
	// (prefab instances expanded), sorted.
	Components []string `json:"components,omitempty"`
}

type objectsMsg struct {
	Type    string       `json:"type"` // "objects"
	Objects []ObjectInfo `json:"objects"`
}

type selectionMsg struct {
	Type string   `json:"type"` // "selection"
	IDs  []string `json:"ids"`
}

// editMsg is editor.Edit: with Override, JSON is the component's override
// of a prefab instance ({} for none). Room is the open room of a world: the
// object is rooms[Room].objects[ID].
type editMsg struct {
	Type      string          `json:"type"` // "edit"
	Room      string          `json:"room,omitempty"`
	ID        string          `json:"id"`
	Part      string          `json:"part,omitempty"` // with ID of the instance root
	Component string          `json:"component"`
	JSON      json.RawMessage `json:"json"`
	Override  bool            `json:"override,omitempty"`
}

// modeMsg reports Play and edit mode; Paused is set while Play is paused
// ("pause").
type modeMsg struct {
	Type   string `json:"type"` // "mode"
	Play   bool   `json:"play"`
	Paused bool   `json:"paused,omitempty"`
}

// createMsg asks the host to append Object to the document (it already has
// a fresh id); the document change then creates it in the game.
// In a world Room is the open room: the host appends Object to
// rooms[Room].objects.
type createMsg struct {
	Type   string          `json:"type"` // "create"
	Room   string          `json:"room,omitempty"`
	Object json.RawMessage `json:"object"`
}

// createAllMsg is createMsg for several objects, which the host appends as one
// change.
type createAllMsg struct {
	Type    string            `json:"type"` // "createAll"
	Room    string            `json:"room,omitempty"`
	Objects []json.RawMessage `json:"objects"`
}

// copiedMsg answers "copy". The host keeps Clip and sends it back with
// "paste"; IDs are the copied objects of the document, for a cut.
type copiedMsg struct {
	Type string      `json:"type"` // "copied"
	IDs  []string    `json:"ids"`
	Clip editor.Clip `json:"clip"`
}

// roomsCopyMsg answers "pasteRooms" and "duplicateRooms": the host adds a copy
// of each room, as one change (worldedit.DuplicateRooms).
type roomsCopyMsg struct {
	Type   string     `json:"type"` // "roomsCopy"
	Copies []roomCopy `json:"copies"`
}

// roomCopy is an editor.RoomCopy.
type roomCopy struct {
	Room     string `json:"room"`
	ID       string `json:"id"`
	Position vec    `json:"position"`
}

// contextMenuMsg is editor.ContextMenu, a right click at a position in window
// (device) pixels, which the host may send back as "at".
type contextMenuMsg struct {
	Type string  `json:"type"` // "contextMenu"
	X    float32 `json:"x"`
	Y    float32 `json:"y"`
}

// chooseMsg asks the host which feature (or component) a drop creates an
// object with; the host sends the drop again with Option set to one of
// Options.
type chooseMsg struct {
	Type    string   `json:"type"` // "choose"
	Path    string   `json:"path"`
	X       float64  `json:"x"`
	Y       float64  `json:"y"`
	Options []string `json:"options"`
}

// fieldMsg answers "assetField": the host writes Value at Field of object ID.
type fieldMsg struct {
	Type  string   `json:"type"` // "field"
	Room  string   `json:"room,omitempty"`
	ID    string   `json:"id"`
	Field []string `json:"field"`
	Value string   `json:"value"`
}

// cameraMsg reports the editor camera once it stopped moving; the host
// sends the same message back after a rebuild to restore it.
type cameraMsg struct {
	Type string  `json:"type"` // "camera"
	X    float32 `json:"x"`
	Y    float32 `json:"y"`
	Zoom float32 `json:"zoom"`
}

type errorMsg struct {
	Type    string `json:"type"` // "error"
	Message string `json:"message"`
}

// transitionsMsg lists the room transitions of the game, after "ready" and
// when a world opens after the game registered others.
type transitionsMsg struct {
	Type string `json:"type"` // "transitions"
	// Names are in the order of their registration, none in a game without a
	// room director; Default is the one of exits without a name.
	Names   []string `json:"names"`
	Default string   `json:"default"`
}

// collisionCategoriesMsg lists the names of the game's collision categories, when
// transitionsMsg is sent.
type collisionCategoriesMsg struct {
	Type string `json:"type"` // "collisionCategories"
	// Names are in the order of their layers, none in a game that names none.
	Names []string `json:"names"`
}

// roomsMsg lists the rooms of the open world, in document order, after
// every "open" and "document" of a world that was applied.
type roomsMsg struct {
	Type string `json:"type"` // "rooms"
	// Room is the open room, "" for the overview.
	Room  string     `json:"room"`
	Rooms []roomInfo `json:"rooms"`
}

type roomInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name,omitempty"`
	Position vec    `json:"position"`
	Size     vec    `json:"size"`
}

type vec struct {
	X float32 `json:"x"`
	Y float32 `json:"y"`
}

// layersMsg lists the world's layers, back to front, with the rooms.
type layersMsg struct {
	Type   string      `json:"type"` // "layers"
	Layers []layerInfo `json:"layers"`
}

type layerInfo struct {
	ID       string   `json:"id"`
	Name     string   `json:"name,omitempty"`
	Kind     string   `json:"kind"`
	Tilesets []string `json:"tilesets"`
	YSort    bool     `json:"ySort"`
	// Screen says that the layer is fixed to the screen ("screen" of the
	// world file).
	Screen bool `json:"screen,omitempty"`
	Effect bool `json:"effect"`
	// Visible is the world file's "visible"; Hidden the editor's own
	// toggle ("worldLayerHidden").
	Visible bool `json:"visible"`
	Hidden  bool `json:"hidden"`
	// PerTile is why the open room draws the tile layer tile by tile, a
	// tilemap.PerTile; left out for no reason.
	PerTile tilemap.PerTile `json:"perTile,omitempty"`
}

// roomMoveMsg is editor.RoomMove: the host writes rooms[Room].position.
type roomMoveMsg struct {
	Type string  `json:"type"` // "roomMove"
	Room string  `json:"room"`
	X    float32 `json:"x"`
	Y    float32 `json:"y"`
}

// roomsMoveMsg is editor.RoomsMove: the host writes the position of each room
// of Moves, as one change.
type roomsMoveMsg struct {
	Type  string         `json:"type"` // "roomsMove"
	Moves []roomPosition `json:"moves"`
}

// roomPosition is a room of a roomsMoveMsg and its new position.
type roomPosition struct {
	Room string  `json:"room"`
	X    float32 `json:"x"`
	Y    float32 `json:"y"`
}

// roomOpenMsg is editor.RoomOpen: a double click on a room of the
// overview, or on empty space outside the open room of a room view. The
// host opens the room view, "<world>#<Room>", or the overview, "<world>",
// for Room "" (always sent); it is not an edit.
type roomOpenMsg struct {
	Type string `json:"type"` // "roomOpen"
	Room string `json:"room"`
}

// roomSelectionMsg is editor.RoomSelection: Rooms are the overview's selected
// rooms, and Room the only one, "" for none and for several, so that a host
// that knows only Room never acts on one of several.
type roomSelectionMsg struct {
	Type  string   `json:"type"` // "roomSelection"
	Room  string   `json:"room"`
	Rooms []string `json:"rooms"`
}

// roomToolMsg is editor.RoomToolChange: the session put the room tool
// back (after a create drag), so the host shows it.
type roomToolMsg struct {
	Type string `json:"type"` // "roomTool"
	Tool string `json:"tool"`
}

// brushMsg is editor.BrushChange: a key or the right button in the viewport
// changed the tile brush; the host shows it and sends its next
// "settings.brush" from it.
type brushMsg struct {
	Type   string       `json:"type"` // "brush"
	Tool   string       `json:"tool"`
	Layer  string       `json:"layer"`
	Stamp  editor.Stamp `json:"stamp"`
	Random bool         `json:"random"`
	// Copied: the stamp is a copy of the selected tiles, for the host's
	// paste.
	Copied bool `json:"copied,omitempty"`
}

// tileSelectionMsg is editor.TileSelectionChange: how many cells are
// selected.
type tileSelectionMsg struct {
	Type  string `json:"type"` // "tileSelection"
	Cells int    `json:"cells"`
}

// roomCreateMsg is editor.RoomCreate: the host appends a room with this id,
// position and size, and no map layers or objects, to "rooms".
type roomCreateMsg struct {
	Type     string `json:"type"` // "roomCreate"
	Room     string `json:"room"`
	Position vec    `json:"position"`
	Size     vec    `json:"size"`
}

// roomCameraMsg is editor.RoomCamera: the host writes camera.anchor of the
// room (worldedit.SetRoomCameraAnchor).
type roomCameraMsg struct {
	Type string  `json:"type"` // "roomCamera"
	Room string  `json:"room"`
	X    float32 `json:"x"`
	Y    float32 `json:"y"`
}

// roomResizeMsg is editor.RoomResize: the host writes the room's position
// and size, each of Layers over the map layer of that id, and each of Edits
// as an "edit" of the object of that id in this room, as one change.
type roomResizeMsg struct {
	Type     string       `json:"type"` // "roomResize"
	Room     string       `json:"room"`
	Position vec          `json:"position"`
	Size     vec          `json:"size"`
	Layers   []layerShift `json:"layers"`
	Edits    []resizeEdit `json:"edits"`
}

// layerShift is editor.LayerShift: the new cellOrigin of the room's cells
// of a tile layer.
type layerShift struct {
	Layer      string `json:"layer"`
	CellOrigin vecInt `json:"cellOrigin"`
}

// resizeEdit is an editor.Edit of roomResizeMsg, as "edit" has it without
// the room.
type resizeEdit struct {
	ID        string          `json:"id"`
	Component string          `json:"component"`
	JSON      json.RawMessage `json:"json"`
	Override  bool            `json:"override,omitempty"`
}

// tilesMsg is editor.Tiles: Cells are [index, value] pairs, value in the
// document's cell form (null, an id, or {"id", "flip"}).
type tilesMsg struct {
	Type  string   `json:"type"` // "tiles"
	Room  string   `json:"room"`
	Layer string   `json:"layer"`
	Cells [][2]any `json:"cells"`
}

// tileLayerResizeMsg is editor.TileLayerResize: the host replaces the
// layer's cellOrigin, width, height and tiles.
type tileLayerResizeMsg struct {
	Type       string           `json:"type"` // "tileLayerResize"
	Room       string           `json:"room"`
	Layer      string           `json:"layer"`
	CellOrigin vecInt           `json:"cellOrigin"`
	Width      int              `json:"width"`
	Height     int              `json:"height"`
	Tiles      []worldfile.Tile `json:"tiles"`
}

type vecInt struct {
	X int `json:"x"`
	Y int `json:"y"`
}
