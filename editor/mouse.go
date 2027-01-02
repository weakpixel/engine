package editor

import (
	"image"
	"math"
	"slices"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/editor/camzoom"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/render/extract"
	"github.com/weakpixel/engine/runtime/god"
)

// dragMode is what the left button is doing.
type dragMode uint8

const (
	dragNone       dragMode = iota
	dragMove                // the objects of items follow the cursor
	dragRotate              // the one object of items turns around its position
	dragScale               // the one object of items scales around its position
	dragMotion              // the end point of the TweenMotion of the one object of items
	dragResize              // the grabbed edges of the resizable component of the one object follow the cursor (nine-slice-handle.go)
	dragBox                 // a rubber band over empty space selects what it touches
	dragRoomSelect          // a room is selected without moving it (world.go)
	dragRoom                // the selected rooms of a world's overview follow the cursor (room-move.go)
	dragRoomCreate          // the corner of a new room follows the cursor (room-edit.go)
	dragRoomResize          // the grabbed edges of a room follow the cursor (room-edit.go)
	dragCamera              // the static camera of a room follows the cursor (camera-frame.go)
)

// dragItem is an object being moved, with its Pos when the drag began.
type dragItem struct {
	id    string
	start gfx.Vec2
}

// roomItem is a room being moved, with its position when the drag began.
type roomItem struct {
	id    string
	start gfx.Vec2
}

// mouseState is what the session remembers about the mouse between ticks.
type mouseState struct {
	buttons uint8    // last tick's buttons
	pos     gfx.Vec2 // last tick's cursor, logical pixels
	mode    dragMode
	// items are the dragged objects; items[0] is the one that was grabbed,
	// the one the snap grid rounds. A move puts each at its start plus the
	// cursor's movement since grab (a world position), limited to the axes
	// in axes; moved is set once it left start.
	items []dragItem
	grab  gfx.Vec2
	axes  gfx.Vec2
	moved bool
	// clickTo is the object to select when the press is released without a
	// drag, "" for none; lastClick is where that last happened
	// (click-through.go).
	clickTo   string
	lastClick clickSpot
	pressed   gfx.Vec2 // world position of the last press on an object or gizmo
	// startRot and startScale are the Transform's Rot and effective Scale
	// when a rotate or scale drag began; grabAngle and grabDist are the
	// cursor's angle and distance from the object then (window pixels).
	startRot, grabAngle float32
	startScale          gfx.Vec2
	grabDist            float32
	boxFrom, boxTo      gfx.Vec2 // the rubber band's corners, world units
	boxAdd              bool     // the band adds to the selection
	// A room create drag reuses boxFrom and boxTo for its corners.
	// room and roomStart are the dragged room of a world's overview and its
	// position when the drag began. roomItems are all rooms of a move, the
	// grabbed one first: the others keep their distance to it.
	room      string
	roomStart gfx.Vec2
	roomItems []roomItem
	// roomEdges are the grabbed edges of a room resize and roomSize its
	// size when the drag began (room-edit.go).
	roomEdges roomEdges
	roomSize  gfx.Vec2
	// knobEdges are the edges a resize drag grabbed and startBox the component
	// rectangle when it began (nine-slice-handle.go).
	knobEdges roomEdges
	startBox  nineSliceBox
	circle    bool
	// cameraStart and cameraAt are the world positions of a dragged static
	// camera, when the drag began and now.
	cameraStart, cameraAt gfx.Vec2
	zoom                  camzoom.Zoom // eases the wheel zoom
}

// bothAxes is the drag mask of a free drag.
var bothAxes = gfx.Vec2{X: 1, Y: 1}

// screenSize is the logical screen size the camera maps to.
func (s *Session) screenSize() image.Point {
	if sc := ecs.GetResourceOrNil[extract.Screen](s.e.World()); sc != nil {
		return sc.Size
	}
	return image.Point{}
}

// handleMouse applies one tick of mouse input in edit mode: left button
// picks, selects, drags, uses the gizmos and draws a selection box, or paints
// with a tile brush, which also takes the right button; the middle button, or
// the left button with Space held, pans; the wheel zooms around the cursor.
func (s *Session) handleMouse(m *input.MouseFrame) {
	ms := &s.mouse
	cam := s.e.Camera()
	size := s.screenSize()
	cur := gfx.Vec2{X: m.X, Y: m.Y}
	world := cam.ScreenToWorld(cur, size)
	pressed := func(b input.MouseButton) bool { return m.Down(b) && ms.buttons&(1<<b) == 0 }

	// A left press with Space held starts a pan, not a pick or a drag; a drag
	// that began before Space went down is not interrupted.
	spacePan := s.space && m.Down(input.MouseLeft) && ms.mode == dragNone
	switch {
	case spacePan:
	case s.painting():
		s.handlePaint(m, world, pressed)
	case pressed(input.MouseLeft):
		s.press(cur, world)
	case m.Down(input.MouseLeft) && ms.mode != dragNone:
		s.dragTo(cur, world)
	case !m.Down(input.MouseLeft) && ms.mode != dragNone:
		s.endDrag()
	case ms.mode == dragNone && ms.buttons&(1<<input.MouseRight) != 0 && !m.Down(input.MouseRight):
		// On release: a menu that opens under a held button takes its release
		// as a choice.
		s.rightClick(cur, world)
	}

	s.navigate(m, spacePan)
}

// navigate pans and zooms the editor camera with one tick of mouse input:
// the middle button, or the left button with spacePan, drags the view, and
// the wheel zooms around the cursor. It remembers the buttons and the
// cursor for the next tick.
func (s *Session) navigate(m *input.MouseFrame, spacePan bool) {
	ms := &s.mouse
	cam := s.e.Camera()
	size := s.screenSize()
	cur := gfx.Vec2{X: m.X, Y: m.Y}
	if (m.Down(input.MouseMiddle) && ms.buttons&(1<<input.MouseMiddle) != 0) ||
		(spacePan && ms.buttons&(1<<input.MouseLeft) != 0) {
		// The world point under the previous cursor moves to the current one.
		cam.Pos = cam.Pos.Add(cam.ScreenToWorld(ms.pos, size).Sub(cam.ScreenToWorld(cur, size)))
	}
	ms.zoom.Wheel(cam, m.WheelY)
	ms.zoom.Update(cam, cur, size)
	ms.buttons, ms.pos = m.Buttons, cur
}

// navigatePlay is the view navigation of a [Stage]'s Play: f is the
// tick's device frame, which the game reads too. Only the view moves;
// nothing is picked or dragged.
func (s *Session) navigatePlay(f *input.Frame) {
	keys := &f.Keys
	s.space = keys.Has(input.KeySpace)
	s.navigate(&f.Mouse, s.space && f.Mouse.Down(input.MouseLeft))
	s.e.Camera().Jump() // the editor camera jumps; no blending between ticks
}

// transformOf returns the Transform of the object with id, or nil. For an
// attached object it is the derived world Transform; a drag sets it and
// [Session.syncLocal] converts the result into its Local.
func (s *Session) transformOf(id string) *gfx.Transform {
	o := s.objs[id]
	if o == nil || !s.e.World().IsAlive(o.entity) {
		return nil
	}
	return ecs.GetCompOrNil[gfx.Transform](s.e.World(), o.entity)
}

// press handles a left press at the logical position cur (world position
// world): a gizmo of the single selected object, a room of a world's
// overview, an object (selected, toggled with a modifier, and dragged), or
// empty space (a selection box).
func (s *Session) press(cur, world gfx.Vec2) {
	ms := &s.mouse
	again := ms.lastClick.near(world, s.windowPxPerUnit())
	ms.lastClick, ms.clickTo = clickSpot{}, ""
	if s.pressRoomCreate(world) {
		return
	}
	if s.pressRoomResize(cur, world) {
		return
	}
	// The gizmos are in front of every object.
	if g, ok := s.pickGizmo(s.e.LogicalToWindow(cur)); ok {
		s.beginGizmo(g, cur, world)
		s.clickThroughGizmo(world, again)
		ms.pressed = world
		return
	}
	if s.pressRoom(cur, world) || s.pressCamera(cur, world) {
		return
	}
	ms.pressed = world
	if !s.pressObject(world, again) {
		ms.mode, ms.boxFrom, ms.boxTo, ms.boxAdd = dragBox, world, world, s.mod
	}
}

// beginMove starts moving the objects ids (that have a Transform), grabbed
// at the world position grab by the object first, along the axes of the
// mask (1 moves, 0 holds that axis). The root of a prefab stage is never
// moved; with nothing else to move the drag does nothing.
func (s *Session) beginMove(grab, axes gfx.Vec2, first string, ids []string) {
	ms := &s.mouse
	ms.mode, ms.grab, ms.axes, ms.moved = dragMove, grab, axes, false
	ms.items = ms.items[:0]
	// The anchored root of a stage stays where it is. It is also left out of
	// the ancestor test below, so the objects attached to it move
	// themselves and report their Local; with the root grabbed, the first
	// object left leads the drag.
	all := slices.DeleteFunc(append([]string{first}, ids...), s.anchored)
	for _, id := range all {
		// An object whose ancestor moves too follows it.
		if s.hasAncestorIn(id, all) {
			continue
		}
		if t := s.transformOf(id); t != nil && !slices.ContainsFunc(ms.items, func(it dragItem) bool { return it.id == id }) {
			ms.items = append(ms.items, dragItem{id, t.Pos})
		}
	}
}

// beginGizmo starts the drag of gizmo g of the selected object, pressed at
// the logical position cur (world position world).
func (s *Session) beginGizmo(g gizmo, cur, world gfx.Vec2) {
	ms := &s.mouse
	id := s.selection[0]
	switch g {
	case gizmoMoveX:
		s.beginMove(world, gfx.Vec2{X: 1}, id, []string{id})
	case gizmoMoveY:
		s.beginMove(world, gfx.Vec2{Y: 1}, id, []string{id})
	case gizmoMoveXY:
		s.beginMove(world, bothAxes, id, []string{id})
	case gizmoMotion:
		ms.mode, ms.moved = dragMotion, false
		ms.items = append(ms.items[:0], dragItem{id, s.transformOf(id).Pos})
	case gizmoResize:
		target, t, ok := s.resizeTarget()
		e, found := s.nineSliceKnobAt(s.e.LogicalToWindow(cur))
		if !ok || !found {
			return
		}
		ms.mode, ms.grab, ms.moved = dragResize, world, false
		ms.items = append(ms.items[:0], dragItem{id, t.Pos})
		ms.startBox, ms.knobEdges, ms.circle = target.box, e, target.circle
	case gizmoRotate, gizmoScale:
		t := s.transformOf(id)
		o, _ := s.handleOrigin()
		d := s.e.LogicalToWindow(cur).Sub(o)
		ms.mode, ms.moved = dragRotate, false
		if g == gizmoScale {
			ms.mode = dragScale
		}
		ms.items = append(ms.items[:0], dragItem{id, t.Pos})
		ms.startRot, ms.startScale = t.Rot, scaleOrOne(t.Scale)
		ms.grabAngle = float32(math.Atan2(float64(d.Y), float64(d.X)))
		ms.grabDist = max(d.Len(), 1)
	}
}

// scaleOrOne returns v, or (1, 1) for the zero Scale.
func scaleOrOne(v gfx.Vec2) gfx.Vec2 {
	if v == (gfx.Vec2{}) {
		return gfx.Vec2{X: 1, Y: 1}
	}
	return v
}

// dragTo continues the left drag with the cursor at the logical position cur
// (world position world).
func (s *Session) dragTo(cur, world gfx.Vec2) {
	ms := &s.mouse
	if ms.mode == dragBox {
		ms.boxTo = world
		return
	}
	if ms.mode == dragRoom {
		s.dragRoomTo(world)
		return
	}
	if ms.mode == dragRoomSelect {
		d := cur.Sub(ms.boxFrom)
		ms.moved = ms.moved || math.Hypot(float64(d.X), float64(d.Y)) > boxMinSize
		return
	}
	if ms.mode == dragRoomCreate {
		ms.boxTo = world
		return
	}
	if ms.mode == dragRoomResize {
		s.dragRoomEdges(world)
		return
	}
	if ms.mode == dragCamera {
		s.dragCameraTo(world)
		return
	}
	if len(ms.items) == 0 {
		return
	}
	t := s.transformOf(ms.items[0].id)
	if t == nil {
		return
	}
	switch ms.mode {
	case dragMove:
		s.moveTo(world)
	case dragMotion:
		s.dragMotionTo(world)
	case dragResize:
		s.dragNineSliceTo(world)
	case dragRotate:
		o, _ := s.handleOrigin()
		d := s.e.LogicalToWindow(cur).Sub(o)
		rot := ms.startRot + float32(math.Atan2(float64(d.Y), float64(d.X))) - ms.grabAngle
		if s.shift {
			rot = snapTo(rot, rotateStep)
		}
		t.Rot = rot
		s.dragged(ms.items[0].id)
		ms.moved = ms.moved || rot != ms.startRot
	case dragScale:
		o, _ := s.handleOrigin()
		ratio := s.e.LogicalToWindow(cur).Sub(o).Len() / ms.grabDist
		sc := ms.startScale.Mul(ratio)
		if s.shift {
			sc = gfx.Vec2{X: snapTo(sc.X, scaleStep), Y: snapTo(sc.Y, scaleStep)}
		} else {
			sc = gfx.Vec2{X: snapTo(sc.X, 0.001), Y: snapTo(sc.Y, 0.001)}
		}
		// A zero Scale would read as (1, 1): keep a sliver instead.
		if sc.X == 0 {
			sc.X = scaleStep / 25
		}
		if sc.Y == 0 {
			sc.Y = scaleStep / 25
		}
		t.Scale = sc
		s.dragged(ms.items[0].id)
		ms.moved = ms.moved || sc != ms.startScale
	}
}

// Steps of the shift-snapped rotate (15 degrees) and scale gizmos.
const (
	rotateStep = math.Pi / 12
	scaleStep  = 0.25
)

// moveTo puts the dragged objects where the cursor at the world position
// cur takes them: start plus the movement since the grab, on the allowed
// axes. The grabbed object is rounded by the snap mode ([Session.SetSnap])
// on each axis the cursor moved along, and the others keep their offset to it. Transform.Prev moves with Pos, so the
// paused frame shows the new place without blending.
func (s *Session) moveTo(cur gfx.Vec2) {
	ms := &s.mouse
	first := ms.items[0]
	// A mixed selection follows the same cursor displacement in both spaces.
	en := s.objs[first.id].entity
	grab := s.objectPoint(en, ms.grab)
	d := s.objectPoint(en, cur).Sub(grab)
	want := first.start
	if ms.axes.X != 0 {
		want.X += d.X
	}
	if ms.axes.Y != 0 {
		want.Y += d.Y
	}
	// An axis the cursor has not moved along keeps its start value, so a
	// click, or a drag back to the press, does not round an object that
	// starts off the grid.
	if g, ok := s.snapGrid(); ok {
		if s.world != nil && ecs.HasComp[gfx.ScreenSpace](s.e.World(), en) {
			g.Origin = g.Origin.Sub(s.world.pos)
		}
		want = g.Snap(want, gfx.Vec2{X: axisMoved(ms.axes.X, d.X), Y: axisMoved(ms.axes.Y, d.Y)})
	}
	delta := want.Sub(first.start)
	for _, it := range ms.items {
		t := s.transformOf(it.id)
		if t == nil {
			continue
		}
		move := delta
		other := s.objs[it.id].entity
		if ecs.HasComp[gfx.ScreenSpace](s.e.World(), other) != ecs.HasComp[gfx.ScreenSpace](s.e.World(), en) {
			target := s.objectWorldPoint(en, grab.Add(delta))
			move = s.objectPoint(other, target).Sub(s.objectPoint(other, ms.grab))
		}
		if p := it.start.Add(move); p != t.Pos {
			t.Prev.Pos = t.Prev.Pos.Add(p.Sub(t.Pos))
			t.Pos = p
			s.dragged(it.id)
		}
	}
	ms.moved = ms.moved || delta != (gfx.Vec2{})
}

// axisMoved is 1 when the drag may move an axis (mask) and the cursor moved
// along it (d), else 0.
func axisMoved(mask, d float32) float32 {
	if mask != 0 && d != 0 {
		return 1
	}
	return 0
}

// snapTo rounds v to the nearest multiple of grid.
func snapTo(v, grid float32) float32 {
	return float32(math.Round(float64(v/grid))) * grid
}

// cancelDrag drops the drag in progress without reporting anything.
func (s *Session) cancelDrag() {
	ms := &s.mouse
	ms.mode, ms.moved, ms.clickTo, ms.items, ms.room = dragNone, false, "", ms.items[:0], ""
}

// endDrag finishes a drag. A box selects what it touches. If objects moved,
// rotated or scaled, it emits one Edit per object with its whole Transform
// (its Transform override for a prefab instance). The session records that
// JSON as applied, so the shell sending the edited document back changes
// nothing. A press that never moved is a click and selects the object
// clickTo. An attached object reports its Parent, whose Local the drag
// changed, instead of its Transform.
func (s *Session) endDrag() {
	ms := &s.mouse
	mode, moved, clicked, room := ms.mode, ms.moved, ms.clickTo, ms.room
	items := slices.Clone(ms.items)
	s.cancelDrag()
	if (mode != dragRoom && mode != dragRoomSelect && mode != dragBox) || moved {
		// Only two clicks in a row on a room open it (finishBox decides
		// for a click on empty space).
		s.lastRoomClick = roomClick{}
	}
	switch {
	case mode == dragBox:
		s.finishBox()
	case mode == dragRoom:
		if moved {
			s.landRooms()
			s.emitRoomMove()
		} else {
			if len(s.world.selectedRooms) > 1 {
				s.selectRooms(room)
			}
			s.clickRoom(room)
		}
	case mode == dragRoomSelect:
		if !moved {
			s.clickRoom(room)
		}
	case mode == dragRoomCreate:
		s.finishRoomCreate()
	case mode == dragRoomResize:
		if moved {
			s.emitRoomResize(room)
		}
	case mode == dragCamera:
		if moved {
			s.emitRoomCamera(ms.cameraAt)
		}
	case !moved:
		if clicked != "" {
			s.setSelection(clicked)
			ms.lastClick = clickSpot{pos: ms.pressed, set: true}
		}
	case mode == dragMotion:
		s.emitComponent(items[0].id, MotionKey)
	case mode == dragResize:
		// The panel moved when an edge other than its pivot's side followed
		// the cursor: that is a placement, as for a move.
		if t := s.transformOf(items[0].id); t != nil && t.Pos != items[0].start {
			s.emitPlacement(items[0].id)
		}
		if target, _, ok := s.resizeTarget(); ok {
			s.emitComponent(items[0].id, target.key)
		}
	default:
		for _, it := range items {
			s.emitPlacement(it.id)
		}
	}
}

// boxMinSize is the side, in window pixels, below which a selection box
// counts as a click on empty space.
const boxMinSize = 3

// finishBox selects the shown objects whose bounds the rubber band touches
// (added to the selection when a modifier was held), or clears the selection
// for a band so small it is a click. In a world's overview it selects rooms.
func (s *Session) finishBox() {
	ms := &s.mouse
	wr := s.windowRect(normRect(ms.boxFrom, ms.boxTo))
	if wr.Max.X-wr.Min.X < boxMinSize && wr.Max.Y-wr.Min.Y < boxMinSize {
		if !ms.boxAdd {
			s.setSelection()
		}
		s.clickAway(ms.boxFrom)
		return
	}
	s.lastRoomClick = roomClick{}
	box := normRect(ms.boxFrom, ms.boxTo)
	s.boxRooms(box, ms.boxAdd)
	var ids []string
	if ms.boxAdd {
		ids = slices.Clone(s.selection)
	}
	for _, id := range s.order {
		if r, ok := s.Bounds(id); ok && s.shown(s.objs[id]) && r.Min.X <= box.Max.X && box.Min.X <= r.Max.X && r.Min.Y <= box.Max.Y && box.Min.Y <= r.Max.Y && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	s.setSelection(ids...)
}

// rootOfPart returns the id of the instance root when id is a part of a
// multi-object prefab instance, else id: clicking a part in the viewport
// selects its instance.
func (s *Session) rootOfPart(id string) string {
	if o := s.objs[id]; o != nil && o.part != "" && s.objs[o.root] != nil {
		return o.root
	}
	return id
}

// emitTransform reports the Transform of object id as an Edit.
func (s *Session) emitTransform(id string) { s.emitComponent(id, TransformKey) }

// emitComponent reports the component key of object id as an Edit.
func (s *Session) emitComponent(id, key string) {
	raw, err := s.encode(id, key)
	if err != nil {
		return // no such component on the object: nothing to report
	}
	o := s.objs[id]
	if o == nil {
		return
	}
	if o.prefab == "" {
		// A plain object's file leaves out what equals the defaults.
		if c, ok := god.LookupComponent(god.SplitKey(key)); ok {
			if pruned, err := c.Schema.Prune(raw); err == nil {
				raw = pruned
			}
		}
	}
	o.comps[key] = compactJSON(raw)
	ev := Edit{ID: id, Component: key, JSON: raw}
	if o.part != "" {
		ev.ID, ev.Part = o.root, o.part
	}
	if o.prefab != "" {
		// An instance keeps only what differs from its prefab.
		if ov, err := s.override(o, key, raw); err == nil {
			ev.JSON, ev.Override = ov, true
		}
	}
	s.emit(ev)
}
