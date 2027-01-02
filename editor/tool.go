package editor

import (
	"errors"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/editor/camzoom"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/script"
	"github.com/weakpixel/engine/support/worldchange"
)

// Init implements [game.Tool]: it attaches the session to e.
func (s *Session) Init(e *game.Engine) {
	s.e = e
	e.AddExtract(screenPreviewExtract{s})
	s.showPost()
	s.showLayerEffects()
}

// Input implements [game.Tool]. The game reads the device through the
// returned source. The session polls the device itself in edit mode (the
// paused engine skips its input stage), and hands the pad connects and
// disconnects it saw then to the game's next poll, so none is lost.
func (s *Session) Input(src input.Source) input.Source {
	s.src = src
	return &sharedSource{Source: src, s: s}
}

// sharedSource is the source the game reads: the device, plus the device
// changes the session consumed while it polled in edit mode.
type sharedSource struct {
	input.Source
	s *Session
}

func (p *sharedSource) Poll(f *input.Frame, ch *input.DeviceChanges) {
	p.Source.Poll(f, ch)
	held := &p.s.devs
	ch.Connected = append(ch.Connected, held.Connected...)
	ch.Disconnected = append(ch.Disconnected, held.Disconnected...)
	held.Connected, held.Disconnected = held.Connected[:0], held.Disconnected[:0]
	if p.s.play && p.s.cfg.Stage != nil {
		// A stage's Play keeps the editor's view navigation; the game sees
		// the device as it is.
		p.s.navigatePlay(f)
	}
	p.s.mergeInjected(f, ch)
}

// Tick implements [game.Tool]: in Play it runs the game (unless
// [Session.Pause] paused it); in edit mode it handles the mouse and pauses
// the game. A paused game runs one tick after [Session.Step].
func (s *Session) Tick(e *game.Engine) game.TickMode {
	if s.pace != nil {
		s.pace.begin()
	}
	s.syncScripts()
	s.watchPerTile()
	// The tool clock stops what moves on its own: in edit mode with
	// Animate off, and while Play is paused.
	e.ToolTime().Paused = s.still && !s.play || s.play && s.paused
	if s.play {
		if s.waitToPlay() {
			s.paceTick(false)
			return game.TickPause
		}
		s.enterRooms()
		s.paceTick(false)
		if s.cfg.Stage != nil && s.paused && s.src != nil {
			// A paused Play skips the engine's input stage: poll the device
			// here, as in edit mode, so the view still pans and zooms.
			s.src.Poll(&s.frame, &s.devs)
			s.navigatePlay(&s.frame)
		}
		if !s.paused {
			return game.TickRun
		}
		return s.stepOrPause(e)
	}
	if s.transition != nil {
		return s.tickTransition(e)
	}
	prevMouse, prevCam := s.mouse, s.camState()
	if !s.editCamSet {
		// The first edit tick: keep the game's camera for Play.
		s.gameCamera, s.editCamSet = *e.Camera(), true
	}
	s.updatePrefabs()
	s.updatePreview()
	if s.frameDocument {
		// A document was opened (games often open it from a system's Init,
		// after this tick's Tick): start the editor camera on it.
		s.frameDocument = false
		s.Frame()
	}
	if s.src != nil {
		s.src.Poll(&s.frame, &s.devs)
		keys := &s.frame.Keys
		s.alt = keys.Has(input.KeyAltLeft) || keys.Has(input.KeyAltRight)
		s.ctrl = keys.Has(input.KeyControlLeft) || keys.Has(input.KeyControlRight) ||
			keys.Has(input.KeyMetaLeft) || keys.Has(input.KeyMetaRight)
		s.space = keys.Has(input.KeySpace)
		s.shift = keys.Has(input.KeyShiftLeft) || keys.Has(input.KeyShiftRight)
		s.mod = s.shift || keys.Has(input.KeyControlLeft) || keys.Has(input.KeyControlRight) ||
			keys.Has(input.KeyMetaLeft) || keys.Has(input.KeyMetaRight)
		s.handlePaintKeys(keys, &s.prevKeys)
		s.prevKeys = *keys
		s.handleMouse(&s.frame.Mouse)
	}
	cam := e.Camera()
	cam.Jump() // the editor camera jumps; no blending between ticks
	s.reportCamera()
	s.paceTick(s.src != nil && s.editActivity(prevMouse, prevCam))
	return s.stepOrPause(e)
}

// stepOrPause is the mode of a paused tick: one step after [Session.Step],
// which also runs the stopped tool clock for that tick.
func (s *Session) stepOrPause(e *game.Engine) game.TickMode {
	if s.stepping {
		s.stepping = false
		if tt := e.ToolTime(); tt.Paused {
			tt.Step++
		}
		return game.TickStep
	}
	return game.TickPause
}

// Playing reports whether the session is in Play mode.
func (s *Session) Playing() bool { return s.play }

// Paused reports whether Play is paused by [Session.Pause]. It is false in
// edit mode.
func (s *Session) Paused() bool { return s.paused }

// Step makes the next tick run the game once while it is paused: in edit
// mode, or in Play paused by [Session.Pause]. In Play that runs it does
// nothing.
func (s *Session) Step() {
	if !s.play || s.paused {
		s.stepping = true
	}
}

// Pause pauses (on) or resumes Play: a paused game keeps drawing, its
// systems do not run, the tool clock stands still (animations, particles
// and tweens stop), and [Session.Step] advances it one tick. The document
// is not reset; [Session.Stop] ends Play as usual. A change emits [Mode].
// It does nothing in edit mode, where the game is always paused.
func (s *Session) Pause(on bool) {
	if !s.play || s.paused == on {
		return
	}
	s.paused, s.stepping = on, false
	s.emit(Mode{Play: true, Paused: on})
}

// Play runs the game from the edited state: the game camera comes back, the
// screen gets the game's resolution (Config.Screen), with bars where the view
// has another shape, and the game gets the input. [Session.Stop] returns to the state before Play.
// It emits [Mode]. Playing twice is a no-op.
//
// While the document waits for its prefabs ([Session.Pending]), the game
// stands still: its first tick is the one that applies the document.
//
// A [Stage] has no game camera: Play keeps the editor camera, and the
// middle button, Space with the left button and the wheel still pan and
// zoom it (selection, gizmos and drags stay off, as in a document's Play).
func (s *Session) Play() {
	if s.play || s.e == nil {
		return
	}
	s.endTransition()
	s.endDrag()
	s.setSelectedCells(cellSet{})
	s.playScenes = s.e.Scenes()
	if s.scripts != nil {
		s.playResources = s.scripts.ResourceValues()
	}
	s.playClock = clockOf(s.e)
	if s.cfg.Stage == nil {
		s.editCamera = *s.e.Camera()
		if s.editCamSet {
			*s.e.Camera() = s.gameCamera
		}
	}
	// Before the camera and the rooms start, which read the screen's size.
	s.setPlayLayout()
	s.playWaits = s.pending != nil
	s.startDocument()
	// The view navigation of a stage's Play starts from the buttons up.
	s.mouse.buttons = 0
	s.play, s.paused, s.stepping = true, false, false
	s.showPost()
	s.showLayerEffects()
	s.emit(Mode{Play: true})
}

// startDocument starts Play in the open document: everything there is now was
// there before Play, and the room director enters the open room.
func (s *Session) startDocument() {
	s.playEntities = map[ecs.Entity]bool{}
	for en := range s.e.World().Query().Each() {
		s.playEntities[en] = true
	}
	// The overview loads every room, so the camera blocks on the rig are the
	// last room's: the game plays the open room's.
	if rm := s.spawnedOpenRoom(); rm != nil {
		s.e.ApplyRoomCamera(rm)
	}
	s.startRooms()
}

// waitToPlay runs at the start of a tick of Play and reports whether the game
// has to stand still because the document still waits for its prefabs.
func (s *Session) waitToPlay() bool {
	if !s.playWaits {
		return false
	}
	s.updatePrefabs()
	if s.pending != nil {
		return true
	}
	s.playWaits = false
	s.startDocument()
	return false
}

// Stop ends Play (paused or not): scenes the game pushed during Play are
// closed and those it popped open again (game.Engine.ResetScenes), entities
// created during Play are deleted, the document's
// objects are restored from the document (every component, and objects the
// game deleted come back), the selection is kept by id, every tween is
// cleared, the resources of script libraries, the time scale and the
// gravity get their values from before Play, a freeze ends, Config.OnReset is called and the editor camera returns (a
// [Stage] kept it). It emits [Mode]. Stopping in edit mode is a no-op.
func (s *Session) Stop() {
	if !s.play {
		return
	}
	w := s.e.World()
	// Scenes first: closing one runs its hooks and deletes its entities, and
	// a scene left open would freeze and may cover the room.
	s.e.ResetScenes(s.playScenes)
	s.playScenes = nil
	entered := s.rooms.entered
	keep := s.stopRooms()
	var spawned []ecs.Entity
	for en := range w.Query().Each() {
		if !s.playEntities[en] && !keep[en] {
			spawned = append(spawned, en)
		}
	}
	for _, en := range spawned {
		w.DeleteEntity(en)
	}
	s.playEntities = nil
	if entered {
		if err := s.world.syncMaps(s, s.world.file, s.world.text, worldchange.Set{}); err != nil {
			panic("editor: restoring the rooms after Play: " + err.Error())
		}
	}
	// Objects the game deleted are recreated: drop them from the session
	// first so apply sees them as new.
	for id, o := range s.objs {
		if !w.IsAlive(o.entity) {
			delete(s.objs, id)
		}
	}
	if s.document != nil && s.doc != nil {
		if err := s.apply(s.doc, true); err != nil && !errors.Is(err, errPending) {
			// The document was valid when it was applied; only a changed
			// schema registry could make it fail now.
			panic("editor: restoring the document after Play: " + err.Error())
		}
	}
	// No tween or shake started during Play may keep animating the
	// restored document.
	s.e.Tweens().Clear()
	s.e.CameraRig().StopShake()
	// Nor may a layer keep the visibility or the effect the game gave it, or
	// the values of another room that Play went to.
	if rm := s.spawnedOpenRoom(); rm != nil {
		s.e.ApplyRoomEffects(rm)
	}
	s.e.ResetWorldLayers()
	s.e.ResetPost()
	// The next Play starts from the same script resources as this one.
	if s.scripts != nil {
		s.scripts.SetResourceValues(s.playResources)
	}
	s.playClock.restore(s.e)
	if s.cfg.OnReset != nil {
		s.cfg.OnReset(s.e)
	}
	s.endPlayLayout()
	if s.cfg.Stage == nil {
		s.gameCamera = *s.e.Camera()
		*s.e.Camera() = s.editCamera
	}
	s.mouse.buttons = 0
	s.play, s.paused, s.stepping, s.playWaits = false, false, false, false
	s.showPost()
	s.showLayerEffects()
	s.injected = injection{}
	s.emit(Mode{Play: false})
}

// setPlayLayout gives the engine the game's resolution for Play. Shaders of
// layer effects and post passes count in logical pixels, and so do screen
// layers and a camera without a zoom policy, so at the size of the view the
// game would look different than on its own.
func (s *Session) setPlayLayout() {
	if size := s.cfg.Screen; s.cfg.Stage == nil && size.X > 0 && size.Y > 0 {
		s.editLayout = s.e.SetLayout(render.Layout{Width: size.X, Height: size.Y, Integer: s.cfg.IntegerScale})
	}
}

// endPlayLayout gives the editor back the layout that setPlayLayout
// replaced, if it did.
func (s *Session) endPlayLayout() {
	if s.editLayout != (render.Layout{}) {
		s.e.SetLayout(s.editLayout)
		s.editLayout = render.Layout{}
	}
}

// Frame centers the camera on the document's objects (on the selection when
// there is one) and zooms so that their bounds fill 90% of the view, at
// most [frameMaxZoom] (bounds without width or height keep the zoom). It
// does nothing when there is nothing to frame. Opening a document frames it.
// In a world without a selection it frames the rooms (the overview) or the
// open room instead.
func (s *Session) Frame() {
	s.endTransition()
	ids := s.selection
	if len(ids) == 0 {
		ids = s.order
	}
	all, ok := s.unionBounds(ids)
	if s.world != nil && len(s.selection) == 0 {
		// A world frames its rooms (the overview) or the open room.
		all, ok = s.worldBounds()
	}
	if ok {
		s.fitCamera(all)
		s.centerCamera(all)
	}
}

const (
	// frameFill is the share of the view the framed bounds fill.
	frameFill = 0.9
	// frameMaxZoom caps the zoom of [Session.Frame], so a lone small sprite
	// (a prefab of one 16-pixel tile) is shown large, not filling the view
	// at the wheel's maximum of 64.
	frameMaxZoom = 8
)

// fitCamera zooms the camera so that r fills frameFill of its viewport,
// within camzoom.Min and frameMaxZoom. It keeps the zoom when r has no
// width or height, or the screen has no size yet.
func (s *Session) fitCamera(r gfx.Rect) {
	view := s.e.Camera().ViewportRect(s.screenSize())
	w, h := r.Max.X-r.Min.X, r.Max.Y-r.Min.Y
	if w <= 0 || h <= 0 || view.Dx() <= 0 || view.Dy() <= 0 {
		return
	}
	z := min(float32(view.Dx())/w, float32(view.Dy())/h) * frameFill
	s.e.Camera().Zoom = min(max(z, camzoom.Min), frameMaxZoom)
}

// revealMargin is the part of each side of the view that does not count as
// visible for [Session.Reveal]: an object at the very edge is panned in.
const revealMargin = 0.1

// Reveal pans the editor camera to the selection when it is not in view:
// the union of the selected objects' bounds must lie inside the visible
// world rectangle shrunk by 10% per side, else the camera centers on it.
// The zoom never changes. It does nothing when nothing is selected, none of
// the selection has bounds, or in Play. The pan is reported as a [Camera]
// event like any other.
func (s *Session) Reveal() {
	if s.play || s.e == nil {
		return
	}
	s.endTransition()
	all, ok := s.unionBounds(s.selection)
	if !ok {
		return
	}
	view := s.e.Camera().WorldBounds(s.screenSize())
	dx, dy := (view.Max.X-view.Min.X)*revealMargin, (view.Max.Y-view.Min.Y)*revealMargin
	if all.Min.X >= view.Min.X+dx && all.Max.X <= view.Max.X-dx &&
		all.Min.Y >= view.Min.Y+dy && all.Max.Y <= view.Max.Y-dy {
		return
	}
	s.centerCamera(all)
}

// unionBounds is the union of the bounds of the objects ids that have any.
func (s *Session) unionBounds(ids []string) (all gfx.Rect, found bool) {
	for _, id := range ids {
		r, ok := s.Bounds(id)
		if !ok {
			continue
		}
		if area, zone := s.zoneArea(s.objs[id].entity); zone {
			r = area
		}
		if !found {
			all, found = r, true
			continue
		}
		all = normRect(gfx.Vec2{X: min(all.Min.X, r.Min.X), Y: min(all.Min.Y, r.Min.Y)},
			gfx.Vec2{X: max(all.Max.X, r.Max.X), Y: max(all.Max.Y, r.Max.Y)})
	}
	return all, found
}

// centerCamera moves the camera to the center of r without blending.
func (s *Session) centerCamera(r gfx.Rect) {
	cam := s.e.Camera()
	cam.Pos = r.Min.Add(r.Max).Mul(0.5)
	cam.Jump()
}

// camSettleTicks is how many edit ticks the camera must stay put before it
// is reported: a wheel burst or a pan is one Camera event, not one per tick.
const camSettleTicks = 15

// reportCamera emits a [Camera] event once the camera differs from the last
// reported one and has not moved for camSettleTicks edit ticks.
func (s *Session) reportCamera() {
	cur := s.camState()
	if cur == s.reported {
		s.settled = 0
		return
	}
	if cur != s.seen {
		s.seen, s.settled = cur, 0
		return
	}
	if s.settled++; s.settled >= camSettleTicks {
		s.reported, s.settled = cur, 0
		s.emit(Camera{X: cur.pos.X, Y: cur.pos.Y, Zoom: cur.zoom})
	}
}

// camState is the camera as reported (a zero zoom means 1).
func (s *Session) camState() camState {
	cam := s.e.Camera()
	z := cam.Zoom
	if z == 0 {
		z = 1
	}
	return camState{cam.Pos, z}
}

// SetCamera puts the editor camera at pos with zoom, for a shell restoring
// the view it saved from a [Camera] event after a rebuild. The document is not
// framed when it opens afterwards, and nothing is reported back for it. A
// zoom of 0 or less means 1. In a document's Play it takes effect when Play
// stops; a [Stage] keeps its camera in Play, so it takes effect at once.
func (s *Session) SetCamera(pos gfx.Vec2, zoom float32) {
	if s.e == nil {
		return
	}
	if zoom <= 0 {
		zoom = 1
	}
	s.endTransition()
	s.camPinned, s.frameDocument = true, false
	if s.play && s.cfg.Stage == nil {
		s.editCamera.Pos, s.editCamera.Zoom = pos, zoom
		s.editCamera.Jump()
		return
	}
	if !s.editCamSet {
		// Keep the game's own camera for Play, as the first edit tick would.
		s.gameCamera, s.editCamSet = *s.e.Camera(), true
	}
	cam := s.e.Camera()
	cam.Pos, cam.Zoom = pos, zoom
	cam.Jump()
	s.reported = s.camState()
}

// Camera returns the camera the viewport shows: the editor camera in edit
// mode and in a [Stage], the game's in a document's Play.
func (s *Session) Camera() *render.Camera { return s.e.Camera() }

// SetColliders turns the collider outlines drawn in edit mode on (the
// default) or off.
func (s *Session) SetColliders(show bool) { s.hideColliders = !show }

// Colliders reports whether the collider outlines of edit mode are on.
func (s *Session) Colliders() bool { return !s.hideColliders }

// SetAnimate lets the document move on its own in edit mode and in a [Stage]
// (on, the default), or freezes it there: with it off, the session pauses
// the tool clock (game.Engine.ToolTime) while not in Play, so sprite clips,
// animated tiles, particles, tweens and the shader Time stand still and an
// idle view draws no frames (see [game.DrawGate]). Play always animates,
// except while it is paused ([Session.Pause] pauses the tool clock too). It
// takes effect at the next tick.
func (s *Session) SetAnimate(on bool) { s.still = !on }

// Animate reports what [Session.SetAnimate] set last.
func (s *Session) Animate() bool { return !s.still }

// SetScripts turns script execution on (the default) or off, in Play and
// Step, in a document and in a [Stage]: the session passes it to the world's
// script runtime ([script.Runtime.SetEnabled]) now and to a runtime
// installed later, at its next tick. Without a runtime it does nothing. It
// may change during Play: scripts stop or resume at the next tick.
func (s *Session) SetScripts(on bool) {
	s.noScripts = !on
	if s.scripts != nil {
		s.scripts.SetEnabled(on)
	}
}

// SetPostShown shows the game's post effects ([game.Config].Post) in edit
// mode too, to tune them. By default they are off there, since a CRT look or
// a vignette is in the way of editing; Play always has them.
func (s *Session) SetPostShown(on bool) {
	s.postShown = on
	s.showPost()
}

// PostShown reports what [Session.SetPostShown] set last.
func (s *Session) PostShown() bool { return s.postShown }

func (s *Session) showPost() { s.e.ShowPost(s.play || s.postShown) }

// SetLayerEffects shows (the default) or hides the effects of all layers in
// edit mode, since a darkness, a fog or a heat haze can be in the way of
// editing: the effects of world layers, and of rooms, and
// the shaders of tile and image layers ([render.LayerConfig.SetPlain]). It
// changes no document. Play always has them.
func (s *Session) SetLayerEffects(show bool) {
	s.noLayerEffects = !show
	s.showLayerEffects()
}

// LayerEffects reports what [Session.SetLayerEffects] set last.
func (s *Session) LayerEffects() bool { return !s.noLayerEffects }

func (s *Session) showLayerEffects() { s.e.Layers().SetPlain(s.noLayerEffects && !s.play) }

// Scripts reports what [Session.SetScripts] set last.
func (s *Session) Scripts() bool { return !s.noScripts }

// syncScripts applies the script switch to a runtime installed since the
// last tick.
func (s *Session) syncScripts() {
	if rt := script.Of(s.e.World()); rt != s.scripts {
		s.scripts = rt
		if rt != nil {
			rt.SetEnabled(!s.noScripts)
		}
	}
}

// DrawFinal implements [game.Tool]: it draws the grid (a document's in edit
// mode only), a [Stage]'s axes and, in edit mode, the collider outlines, the
// markers of objects without art, the selection box, the selection's
// outlines and the gizmos. It draws nothing while a transition previews.
func (s *Session) DrawFinal(e *game.Engine, screen ebiten.FinalScreen) {
	refreshDeviceScale()
	if s.transition != nil {
		return // the preview shows the game's picture alone
	}
	if s.gridDrawn() {
		s.drawGrid(screen)
	}
	if s.cfg.Stage != nil {
		s.drawAxes(screen)
	}
	s.applyRoomCursor()
	if s.play {
		return
	}
	s.drawRooms(screen)
	s.drawPaint(screen)
	s.drawBrushHover(screen)
	if !s.hideColliders {
		s.drawColliders(screen)
	}
	s.drawCameraZones(screen)
	s.drawMarkers(screen)
	s.drawBox(screen)
	if len(s.selection) == 0 {
		return
	}
	s.drawSelection(screen)
	s.drawParentLinks(screen)
	s.drawMotion(screen)
	s.drawHandle(screen)
	s.drawNineSliceKnobs(screen)
}
