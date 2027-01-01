// Package editor is the core of the Weakpixel level editor: a [game.Tool] that
// edits one GOD document of a running game. It owns the document's objects by
// document id, applies new versions of the document by id, picks,
// selects and drags objects with the mouse, moves an editor camera while the
// game is paused, and runs Play/Stop.
//
// It has no widgets and no undo history. A shell drives it: an editor host
// such as Weakpixel Studio sends every change of the document's text through
// [Session.Apply] and turns the session's [Event]s into text edits, so the
// host owns undo and save. See doc/guide/engine/editor.md.
//
// A Session is used from the game goroutine only.
package editor

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"sync/atomic"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/formats/fileformat"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/prefab"
	"github.com/weakpixel/engine/runtime/script"
	"github.com/weakpixel/engine/support/worldedit"
)

// Config configures a [Session].
type Config struct {
	// Path names the document: its asset scope and game.Room.Path. Nothing
	// is read from it; the document comes from [Session.Open].
	Path string
	// Events receives what the user did in the viewport, synchronously on
	// the game goroutine. Nil drops them.
	Events func(Event)
	// OnReset is called by [Session.Stop] after the document objects are
	// restored, for game state outside the document (a hero a system spawned,
	// a score). Nil does nothing.
	OnReset func(e *game.Engine)
	// Stage makes the session a prefab stage: see [Stage]. Nil, the
	// default, is the level editor.
	Stage *Stage
	// Screen is the logical size of the game's screen, because the engine of
	// an editor may run with the size of its view: the frame and the screen
	// layers of a room view show it, and Play runs the game at it (a [Stage]
	// keeps the size of the view). The zero Point is the engine's own size.
	Screen image.Point
	// IntegerScale is the game's game.Config.IntegerScale, for Play at the
	// size of Screen.
	IntegerScale bool
	// FixedRate turns pacing off: the session never changes the tick rate
	// and every frame is drawn. A headless run sets it, since it ticks on
	// its own clock. See [Session.SetRates].
	FixedRate bool
}

// Stage configures a session as a prefab stage: an empty scene to edit one
// document in. The viewport draws a grid and the origin. Play, Pause, Step
// and Stop work as in a document, except that the editor camera stays (a
// stage has no game camera) and its view can still be panned and zoomed in
// Play. The grid shows by default ([Session.SetGridShown]). Pick the
// stage's background with game.Config.Background.
type Stage struct{}

// Event is something the session reports to its shell: an [Edit], a
// [Selection], a [Mode], a [Camera] or [Applied].
type Event interface{ event() }

// Edit reports that the user changed one component of one object in the
// viewport (a finished drag). JSON is the whole component as the document
// holds it (asset keys, entity ids), ready to replace the old value.
//
// For an instance of a prefab Override is set and JSON is the component's
// override instead: only the fields that differ from the prefab, ready to
// replace the instance's "components" entry, or {} when nothing differs
// (the shell then drops the entry).
//
// Edit has the fields of [worldedit.ObjectEdit] (convert with
// worldedit.ObjectEdit(e)): the text change it asks for is
// [worldedit.SetObjectComponent], so a host writes it with one call.
type Edit worldedit.ObjectEdit

// TransformKey is the component key of gfx.Transform, the component the
// viewport moves objects with and the drop places them by.
const TransformKey = "Transform"

// Applied reports the outcome of applying the document later than
// [Session.Open] or [Session.Apply] returned: once the prefabs it waited
// for are loaded (see [Session.Pending]), or again after a prefab it uses
// changed. Err is nil when the document was applied; otherwise the document
// keeps its previous state.
type Applied struct{ Err error }

// Selection reports the selected object ids after a change, in selection
// order. Empty means nothing is selected.
type Selection struct{ IDs []string }

// Mode reports a switch between editing (Play false) and playing, and
// between a running and a paused Play ([Session.Pause]). Paused is never
// set in edit mode.
type Mode struct{ Play, Paused bool }

// Camera reports the editor camera after it stopped moving (a pan or zoom
// ended, or the view was framed), so a shell can restore it with
// [Session.SetCamera] after it rebuilds the game. Zoom is never 0.
type Camera struct{ X, Y, Zoom float32 }

func (Edit) event()      {}
func (Applied) event()   {}
func (Camera) event()    {}
func (Selection) event() {}
func (Mode) event()      {}

// camState is the part of the camera the shell restores.
type camState struct {
	pos  gfx.Vec2
	zoom float32
}

// object is one object of the edited document.
type object struct {
	id string
	// prefab is the key of the prefab of an instance, else "". part is the
	// id within the prefab of an object that is not the root of its
	// instance, else ""; root is the id of the instance root (id itself
	// for a root).
	prefab string
	part   string
	root   string
	entity ecs.Entity
	// comps holds the compact JSON of each present component as last
	// applied, to find what a new document version changed.
	comps map[string]string
	// onScreen is set for an object on a world layer that is fixed to the
	// screen, which gives its entity gfx.ScreenSpace.
	onScreen bool
}

// Session is the editor core; it implements [game.Tool]. Create it with
// [New], set it as game.Config.Tool, and call [Session.Open] once the
// engine exists (for example in a Start hook).
type Session struct {
	cfg Config
	e   *game.Engine
	// world is set in the world stage (world.go).
	world    *worldView
	src      input.Source
	document *game.Room
	// name is the "name" of the last document Open accepted.
	name string
	// objs maps ids to objects; order is the document order.
	objs  map[string]*object
	order []string
	// reserved are the ids of pasted objects that the text does not have yet, so
	// that a second paste before the host's answer takes others.
	reserved map[string]bool
	// doc is the text of the last applied document, for Stop and for copies.
	doc []byte
	// prefabs are the prefabs of the document's instances, held in the
	// document's scope; prefabSeen is what the last apply saw of each.
	prefabs    map[string]prefab.Handle
	prefabSeen map[string]prefabStamp
	// pending is a document that waits for its prefabs to load;
	// pendingOpen makes the first document applied after Open frame the
	// view.
	pending     []byte
	pendingOpen bool
	// playWaits holds the game still at the start of Play until pending is
	// applied.
	playWaits bool

	selection []string
	// roomSelection are the overview's selected rooms as last reported
	// (RoomSelection), and roomMulti lets there be several
	// (SetRoomMultiSelect).
	roomSelection []string
	roomMulti     bool
	// roomCameraDrag lets the cross of a static camera be dragged
	// (SetRoomCameraDrag).
	roomCameraDrag bool
	play           bool
	// paused holds Play still (Session.Pause); stepping runs one tick of a
	// paused game.
	paused   bool
	stepping bool
	// injected is input a shell adds in Play (Session.Inject); injectPad
	// is set once its virtual gamepad was announced as connected.
	injected  injection
	injectPad bool
	// playEntities are the entities alive when Play started; Stop deletes
	// the others.
	playEntities map[ecs.Entity]bool
	// playScenes is the scene stack when Play started; Stop goes back to it.
	playScenes []*game.Scene
	// editLayout is the engine's layout before Play, which runs at the
	// game's (setPlayLayout).
	editLayout render.Layout
	// playResources are the values of the script resources at Play.
	playResources script.ResourceValues
	// playClock is the time scale and the gravity at Play.
	playClock playClock
	// rooms is what the game's room director does of Play (play-rooms.go).
	rooms playRooms
	// transition is the room transition being previewed, nil for none
	// (preview-transition.go).
	transition *transitionPreview
	// gameCamera is the game's camera, saved while the editor camera is in
	// use (edit mode); editCamera is the editor's, saved during Play.
	gameCamera, editCamera render.Camera
	editCamSet             bool
	// frameDocument makes the next edit tick frame the document (set by Open
	// unless the shell restored the camera with SetCamera).
	frameDocument bool
	camPinned     bool
	// reported is the camera last sent as a Camera event; seen is the one
	// of the previous edit tick and settled counts ticks it stayed put.
	reported, seen camState
	settled        int

	// worldHidden are the world layers the host hid in the editor's view
	// (world-hidden.go).
	worldHidden worldHidden

	mouse mouseState
	// paint is the tile brush and stroke of a world's room view.
	paint paintState
	// snap is the mode drags start in; alt and ctrl (Ctrl or Meta) are
	// whether those keys are held this tick, which change it ([snapMode]).
	snap      SnapMode
	alt, ctrl bool
	// grid is the host's grid (zero: DefaultGrid); gridShown is whether its
	// lines are drawn once gridShownSet says the host chose. band is the
	// current world layer (SetBand).
	grid                    Grid
	band                    string
	gridShown, gridShownSet bool
	// cursorShape is the cursor shape the session last set (room-edit.go),
	// the default until it sets one.
	cursorShape ebiten.CursorShapeType
	// space is whether Space is held this tick, which turns the left button
	// into a pan.
	space bool
	// shift snaps the rotate and scale gizmos; mod (Shift, Ctrl or Meta)
	// toggles objects in the selection and adds a box to it.
	shift, mod bool
	// hideColliders turns the collider outlines of edit mode off.
	hideColliders bool
	// still freezes the game's animations outside Play (SetAnimate).
	still bool
	// postShown keeps the post effects on in edit mode (SetPostShown).
	postShown bool
	// noLayerEffects draws the layers plain in edit mode (SetLayerEffects).
	noLayerEffects bool
	// noScripts turns script execution off (SetScripts); scripts is the
	// runtime it was last applied to.
	noScripts bool
	scripts   *script.Runtime
	// gizmoScale is the size of the gizmos (SetGizmoScale); 0 is 1.
	gizmoScale float32
	// texts are the rendered texts of the room labels (room-label.go).
	texts textImages
	// alpha caches the visible bounds of sprite frames for picking.
	alpha *alphaCache
	// pixel is a white 1x1 image for drawing outlines, made on first use.
	pixel *ebiten.Image
	frame input.Frame
	devs  input.DeviceChanges
	// pointerOut is set while the pointer is outside the view
	// ([Session.SetPointerInView]); atomic, since a page's pointer events
	// may arrive off the game goroutine.
	pointerOut atomic.Bool
	// prevKeys is the keyboard of the last edit tick, so that a key press
	// (the brush's flip keys) acts once.
	prevKeys input.KeySet
	// pace picks the tick rate and the drawn frames (pace.go); nil with
	// Config.FixedRate.
	pace *pacer
	// now is the clock of double clicks (time.Now; tests set their own).
	now func() time.Time
	// lastRoomClick is the last click on a room of the overview (world.go).
	lastRoomClick roomClick
}

// New returns a session in edit mode with no document. It does nothing until
// it is attached to an engine (game.Config.Tool) and [Session.Open] is
// called.
func New(cfg Config) *Session {
	s := &Session{cfg: cfg, objs: map[string]*object{}, reserved: map[string]bool{}, alpha: newAlphaCache(), now: time.Now}
	if !cfg.FixedRate {
		s.pace = newPacer(ebiten.TPS, ebiten.SetTPS, time.Now)
	}
	return s
}

// Name returns the top-level "name" of the last document [Session.Open]
// accepted, or "" if it had none or nothing was opened. A document Open
// rejects for its own problems leaves the name unchanged.
func (s *Session) Name() string { return s.name }

// Open loads text, a document, as the edited document: every object must
// have a unique "id". It returns the document's problems, joined; nothing
// is spawned then. Open replaces a document opened before.
//
// Objects may be prefab instances ("prefab" and overrides): the session
// loads their prefabs into the document's scope. If one is still loading, Open
// returns nil with the document empty and [Session.Pending] true; the document
// is applied in a later tick and the outcome reported as [Applied].
func (s *Session) Open(text []byte) error {
	if s.e == nil {
		return fmt.Errorf("editor: Open before the session is attached to an engine")
	}
	if key, room, ok := WorldPath(s.cfg.Path); ok {
		return s.openWorld(key, room, text)
	}
	_, name, err := parseDocument(text)
	if err != nil {
		return err
	}
	s.closeDocument()
	s.syncWorldHidden() // another file: the editor hides no world layer
	return s.openDocument(text, name)
}

// closeDocument unloads the open document and, in a world, its room maps.
func (s *Session) closeDocument() {
	s.endTransition()
	if s.document != nil {
		s.e.UnloadRoom(s.document)
		s.document, s.objs, s.order, s.doc = nil, map[string]*object{}, nil, nil
		clear(s.reserved)
	}
	s.closeWorld()
}

// openDocument opens text, a parsed GOD document named name, as the document
// at Config.Path (see Open).
func (s *Session) openDocument(text []byte, name string) error {
	s.prefabs, s.prefabSeen = map[string]prefab.Handle{}, map[string]prefabStamp{}
	s.pending, s.pendingOpen = nil, false
	l, err := s.e.LoadDocument(s.cfg.Path, []byte(`{"objects":[]}`))
	if err != nil {
		return err
	}
	s.document = l
	switch err := s.apply(text, false); {
	case errors.Is(err, errPending):
		s.pending, s.pendingOpen = slices.Clone(text), true
		s.name = name
		return nil
	case err != nil:
		s.e.UnloadRoom(l)
		s.document = nil
		return err
	}
	s.name = name
	s.frameDocument = !s.camPinned
	return nil
}

// OpenAt switches the session to another file: text, a document, is
// opened like [Session.Open] as the document at path (its asset scope and
// game.Room.Path, replacing Config.Path). Before that it stops Play (as
// [Session.Stop] does), clears the selection (emitting [Selection]) and
// forgets a camera restored with [Session.SetCamera], so the new document is
// framed unless the shell calls SetCamera after OpenAt.
//
// A document that does not parse is returned as an error with nothing
// changed. One that parses but fails to apply leaves no document open, as
// Open does.
//
// A *.level.json is refused: a level is a room of a world.
func (s *Session) OpenAt(path string, text []byte) error {
	if s.e == nil {
		return fmt.Errorf("editor: OpenAt before the session is attached to an engine")
	}
	if fileformat.HasSuffix(path, fileformat.LevelSuffix) {
		return fmt.Errorf("editor: %s is %w", path, fileformat.ErrLevelDocument)
	}
	if _, room, ok := WorldPath(path); ok {
		if _, _, err := decodeWorld(text, room); err != nil {
			return err
		}
	} else if _, _, err := parseDocument(text); err != nil {
		return err
	}
	s.Stop()
	// A drag of the old document is dropped, not reported as an Edit.
	s.cancelDrag()
	s.mouse.lastClick = clickSpot{}
	s.setSelection()
	s.cfg.Path = path
	s.camPinned = false
	return s.Open(text)
}

// Apply applies a new version of the document by object id: objects
// with a new id are created, those whose id is gone are deleted, and only
// the components whose JSON changed are set. It is all or nothing: on any
// problem (bad JSON, missing ids, a component the schema rejects) the document
// is left as it was and the problems are returned, joined.
//
// Prefab instances are expanded first (overrides merged over the prefab),
// so the comparison sees merged components. If a prefab is still loading,
// Apply returns nil and the document waits ([Session.Pending]); it replaces
// any document that waited before, and its outcome is reported as
// [Applied].
func (s *Session) Apply(text []byte) error {
	if s.document == nil {
		return fmt.Errorf("editor: Apply before Open")
	}
	s.endTransition()
	if s.world != nil {
		return s.applyWorld(text)
	}
	err := s.apply(text, false)
	if errors.Is(err, errPending) {
		s.pending = slices.Clone(text)
		return nil
	}
	s.applied(err)
	return err
}

// Pending reports whether a document given to Open or Apply waits for its
// prefabs to load.
func (s *Session) Pending() bool { return s.pending != nil }

// Document returns the objects of the open file as the engine holds them (see
// game.Engine.LoadDocument), or nil before [Session.Open]. In a world they are
// the open room's; the room maps are not part of it.
func (s *Session) Document() *game.Room { return s.document }

// IDs returns the ids of the document's objects in document order.
func (s *Session) IDs() []string { return slices.Clone(s.order) }

// Entity returns the entity of the object with id.
func (s *Session) Entity(id string) (ecs.Entity, bool) {
	o, ok := s.objs[id]
	if !ok {
		return ecs.Entity{}, false
	}
	return o.entity, true
}

// Selected returns the selected ids in selection order.
func (s *Session) Selected() []string { return slices.Clone(s.selection) }

// Select replaces the selection with the ids that name objects of the document
// (others are ignored). It does not emit a [Selection] event: the caller
// knows what it selected.
func (s *Session) Select(ids ...string) {
	s.selection = s.selection[:0]
	for _, id := range ids {
		if _, ok := s.objs[id]; ok && !slices.Contains(s.selection, id) {
			s.selection = append(s.selection, id)
		}
	}
}

// emit sends ev to Config.Events.
func (s *Session) emit(ev Event) {
	if s.cfg.Events != nil {
		s.cfg.Events(ev)
	}
}

// setSelection changes the selection and emits a Selection event if it
// changed.
func (s *Session) setSelection(ids ...string) {
	if slices.Equal(ids, s.selection) {
		return
	}
	s.selection = append(s.selection[:0], ids...)
	s.emit(Selection{IDs: slices.Clone(s.selection)})
}

// Engine returns the engine the session is attached to (nil before Init).
func (s *Session) Engine() *game.Engine { return s.e }

// WindowToWorld converts a position in window pixels (where a shell's drop
// or click lands on the game's canvas, in device pixels) to world units
// through the final-screen transform and the current camera.
func (s *Session) WindowToWorld(p image.Point) gfx.Vec2 {
	return s.e.Camera().ScreenToWorld(s.e.WindowToLogical(p), s.screenSize())
}
