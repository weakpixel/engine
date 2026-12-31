package editor

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/support/worldedit"
)

// This file is the room tool of a world's overview: what the left button
// does there (move and resize rooms, or drag out a new one). The rooms are
// the document's; the session only reports the finished edit as an event,
// as for a moved room, and the host writes it.

// RoomTool is what the left button does in a world's overview.
type RoomTool uint8

const (
	// RoomToolSelect moves a room by its body and resizes it by its edges.
	RoomToolSelect RoomTool = iota
	// RoomToolCreate drags out the rectangle of a new room.
	RoomToolCreate
)

// String returns the tool's name in the protocol: "select" or "create".
func (t RoomTool) String() string {
	switch t {
	case RoomToolSelect:
		return "select"
	case RoomToolCreate:
		return "create"
	}
	return fmt.Sprintf("RoomTool(%d)", uint8(t))
}

// ParseRoomTool returns the tool named s ("select" or "create").
func ParseRoomTool(s string) (RoomTool, error) {
	for _, t := range []RoomTool{RoomToolSelect, RoomToolCreate} {
		if t.String() == s {
			return t, nil
		}
	}
	return 0, fmt.Errorf("editor: unknown room tool %q (want select or create)", s)
}

// RoomToolChange reports that the session changed the room tool by itself:
// a finished create drag puts it back to [RoomToolSelect]. The shell shows the
// tool it names. [Session.SetRoomTool] emits nothing.
type RoomToolChange struct {
	Tool RoomTool
}

func (RoomToolChange) event() {}

// SetRoomTool sets the room tool of a world. It returns an error outside a
// world, and for the overview only: a room view has no room tool, so
// [RoomToolCreate] there is an error too. A drag in progress is dropped. The
// tool is [RoomToolSelect] again after every Open and OpenAt.
func (s *Session) SetRoomTool(t RoomTool) error {
	if t > RoomToolCreate {
		return fmt.Errorf("editor: unknown room tool %d", uint8(t))
	}
	v := s.world
	if v == nil {
		return fmt.Errorf("editor: SetRoomTool: no world is open")
	}
	if t != RoomToolSelect && v.room != "" {
		return fmt.Errorf("editor: SetRoomTool: room %s is open, the room tool is for the overview", v.room)
	}
	s.cancelDrag()
	v.roomTool = t
	return nil
}

// RoomTool returns the room tool ([Session.SetRoomTool]), [RoomToolSelect]
// outside a world.
func (s *Session) RoomTool() RoomTool {
	if s.world == nil {
		return RoomToolSelect
	}
	return s.world.roomTool
}

// RoomCreate reports a finished create drag: the shell appends a room with
// this id, position and size, no map layers and no objects, to the world's
// "rooms". The session draws the rectangle until the next text is applied;
// the text coming back with the room spawns its (empty) map.
type RoomCreate struct {
	Room           string
	Position, Size gfx.Vec2
}

func (RoomCreate) event() {}

// roomWarnColor is the outline of a room rectangle that is over another room
// during a drag. A moved room does not stay there ([Session.landRoom]), and
// a new one that starts there is not created.
var roomWarnColor = color.RGBA{R: 240, G: 170, B: 60, A: 230}

// pressRoomCreate starts a create drag at the world position p when the
// overview's tool is [RoomToolCreate], wherever the cursor is, and reports
// whether it did.
func (s *Session) pressRoomCreate(p gfx.Vec2) bool {
	v := s.world
	if v == nil || v.room != "" || v.roomTool != RoomToolCreate {
		return false
	}
	ms := &s.mouse
	ms.mode, ms.boxFrom, ms.boxTo, ms.moved = dragRoomCreate, p, p, false
	return true
}

// newRoomRect is the rectangle of the create drag in progress: both corners
// rounded by [Session.roomSnap], so that it is a whole number of grid
// cells, and cut at the borders of other rooms. It overlaps a room only when
// the drag began inside that room. It is empty (zero width or height) while the cursor is within a
// cell of where the drag began.
func (s *Session) newRoomRect() gfx.Rect {
	ms := &s.mouse
	from, to := s.roomSnap(ms.boxFrom, bothAxes), s.roomSnap(ms.boxTo, bothAxes)
	r := normRect(from, to)
	tile, _ := s.world.tileGrid()
	return inwardTiles(s.world.clipRoom(r, gfx.Rect{Min: from, Max: from}, ""), r, gfx.Vec2{}, tile.CellSize)
}

// finishRoomCreate ends a create drag at the button's release. A rectangle
// of at least one cell on both axes becomes a [RoomCreate] and puts the tool
// back to [RoomToolSelect] ([RoomToolChange]); anything smaller, or a
// rectangle that began inside a room, creates nothing and keeps the tool, so
// a click does not leave the tool.
func (s *Session) finishRoomCreate() {
	v := s.world
	if v == nil {
		return
	}
	r := s.newRoomRect()
	size := r.Max.Sub(r.Min)
	if size.X <= 0 || size.Y <= 0 || v.overlapsRoom(r) {
		return
	}
	id := v.freeRoomID()
	room := Room{ID: id, Position: r.Min, Size: size}
	v.created = append(v.created, room)
	v.roomTool = RoomToolSelect
	s.emit(RoomCreate{Room: id, Position: room.Position, Size: room.Size})
	s.emit(RoomToolChange{Tool: RoomToolSelect})
}

// freeRoomID returns "room-<n>" for the lowest n, from 1, that no room of
// the text and no room still waiting for the text has as its id.
func (w *worldView) freeRoomID() string {
	used := func(id string) bool {
		has := func(r Room) bool { return r.ID == id }
		return slices.ContainsFunc(w.rooms, has) || slices.ContainsFunc(w.created, has)
	}
	for n := 1; ; n++ {
		if id := "room-" + strconv.Itoa(n); !used(id) {
			return id
		}
	}
}

// drawNewRooms draws the rooms waiting for the host's text and the
// rectangle of the create drag, over the room outlines.
func (s *Session) drawNewRooms(screen ebiten.FinalScreen) {
	v := s.world
	if v.room != "" {
		return
	}
	for _, r := range v.created {
		s.strokeRect(screen, s.windowRect(r.Rect()), roomColor)
	}
	s.drawRoomLanding(screen)
	s.drawRoomHandles(screen)
	if s.mouse.mode != dragRoomCreate {
		return
	}
	r := s.newRoomRect()
	c := roomColor
	if v.overlapsRoom(r) {
		c = roomWarnColor
	}
	s.strokeRect(screen, s.windowRect(r), c)
}

// roomEdges is a set of the edges of a room rectangle.
type roomEdges uint8

const (
	edgeLeft roomEdges = 1 << iota
	edgeRight
	edgeTop
	edgeBottom
)

// roomHandleReach is how far from an edge, in gizmo pixels, a press still
// grabs it. On a room too small to keep a body, each side shrinks to a third
// of the room, so the middle third still moves it.
const roomHandleReach = 3

// RoomResize reports a finished resize drag: the shell writes the room's
// position and size, and every shift of what the room holds. A resize
// that only moved the right or bottom edge has no shifts.
type RoomResize struct {
	Room           string
	Position, Size gfx.Vec2
	// Layers are the map layers whose placement changed so that they keep
	// their world position when the left or top edge moved, and Edits the
	// Transforms of the root objects shifted for the same reason.
	Layers []worldedit.LayerShift
	Edits  []Edit
}

func (RoomResize) event() {}

// roomEdgesAt returns the edges of room r the window position p is within
// reach of (none when it is not near the room).
func roomEdgesAt(wr gfx.Rect, p gfx.Vec2, reach float32) roomEdges {
	hx := min(reach, (wr.Max.X-wr.Min.X)/3)
	hy := min(reach, (wr.Max.Y-wr.Min.Y)/3)
	if p.X < wr.Min.X-hx || p.X > wr.Max.X+hx || p.Y < wr.Min.Y-hy || p.Y > wr.Max.Y+hy {
		return 0
	}
	var e roomEdges
	switch {
	case p.X <= wr.Min.X+hx:
		e |= edgeLeft
	case p.X >= wr.Max.X-hx:
		e |= edgeRight
	}
	switch {
	case p.Y <= wr.Min.Y+hy:
		e |= edgeTop
	case p.Y >= wr.Max.Y-hy:
		e |= edgeBottom
	}
	return e
}

// roomHandleAt returns the selected room whose edge or corner the window
// position p is on, and the edges. ok is false when no selected-room handle
// is under the pointer, in a room view, or with another tool.
func (s *Session) roomHandleAt(p gfx.Vec2) (i int, e roomEdges, ok bool) {
	v := s.world
	if v == nil || v.room != "" || v.roomTool != RoomToolSelect {
		return 0, 0, false
	}
	for i := len(v.rooms) - 1; i >= 0; i-- {
		if v.rooms[i].ID == v.singleRoom() {
			if e := roomEdgesAt(s.windowRect(v.rooms[i].Rect()), p, roomHandleReach*s.gizmoPx()); e != 0 {
				return i, e, true
			}
		}
	}
	return 0, 0, false
}

// pressRoomResize starts a resize drag when the press at logical position
// cur is on an edge or corner handle of the selected room, and reports
// whether it did.
func (s *Session) pressRoomResize(cur, world gfx.Vec2) bool {
	i, e, ok := s.roomHandleAt(s.e.LogicalToWindow(cur))
	if !ok {
		return false
	}
	r := s.world.rooms[i]
	ms := &s.mouse
	ms.mode, ms.grab, ms.moved = dragRoomResize, world, false
	ms.room, ms.roomStart, ms.roomSize, ms.roomEdges = r.ID, r.Position, r.Size, e
	if e&(edgeLeft|edgeTop) != 0 {
		s.loadRoomPrefabs(r.ID)
	}
	return true
}

// resizedRect is the rectangle of the dragged room when the cursor is at
// world position p: each grabbed edge follows the cursor by its movement
// since the press, rounded by [Session.roomSnap]. The room keeps at least
// one cell of [Session.roomGrid] on each axis, and an edge stops at the
// opposite one and at the borders of other rooms.
//
// In a world with a tile layer a grabbed edge also moves by whole tiles. A
// left or top edge moves the room's corner, and the room's cells move back by
// whole tiles only (worldedit.ResizeRoom); a right or bottom edge ends the
// room on a whole tile. On the tile grid the rounding already does that, so it
// matters for a room that is off the grid in the file, which stays off it by
// the same distance until it is moved.
func (s *Session) resizedRect(p gfx.Vec2) gfx.Rect {
	ms := &s.mouse
	d := p.Sub(ms.grab)
	start := gfx.Rect{Min: ms.roomStart, Max: ms.roomStart.Add(ms.roomSize)}
	r := start
	cell := s.roomGrid().CellSize
	tile, _ := s.world.tileGrid()
	to := s.roomSnap(start.Min.Add(d), bothAxes)
	end := s.roomSnap(start.Max.Add(d), bothAxes)
	// An edge the cursor did not move on keeps its value, off the grid or not.
	if ms.roomEdges&edgeLeft != 0 && d.X != 0 {
		r.Min.X = wholeTiles(to.X, start.Min.X, tile.CellSize.X, start.Max.X-cell.X)
	}
	if ms.roomEdges&edgeTop != 0 && d.Y != 0 {
		r.Min.Y = wholeTiles(to.Y, start.Min.Y, tile.CellSize.Y, start.Max.Y-cell.Y)
	}
	if ms.roomEdges&edgeRight != 0 && d.X != 0 {
		r.Max.X = max(wholeTiles(end.X, start.Min.X, tile.CellSize.X, end.X), start.Min.X+cell.X)
	}
	if ms.roomEdges&edgeBottom != 0 && d.Y != 0 {
		r.Max.Y = max(wholeTiles(end.Y, start.Min.Y, tile.CellSize.Y, end.Y), start.Min.Y+cell.Y)
	}
	return s.clipResize(r, tile.CellSize)
}

// wholeTiles returns the value at most limit that is closest to e and whole
// tiles away from from; without a tile (0), e itself, at most limit.
func wholeTiles(e, from, tile, limit float32) float32 {
	if tile <= 0 {
		return min(e, limit)
	}
	n := math.Round(float64((e - from) / tile))
	return from + float32(min(n, math.Floor(float64((limit-from)/tile))))*tile
}

// clipResize ends the resized rectangle r of the dragged room at the borders
// of other rooms. Only what the drag added is cut, so a room that already
// overlapped another one can still be resized. A cut edge moves back to a
// whole tile of the room (tile, 0 for a world without tiles).
func (s *Session) clipResize(r gfx.Rect, tile gfx.Vec2) gfx.Rect {
	ms := &s.mouse
	end := ms.roomStart.Add(ms.roomSize)
	keep := gfx.Rect{
		Min: gfx.Vec2{X: max(r.Min.X, ms.roomStart.X), Y: max(r.Min.Y, ms.roomStart.Y)},
		Max: gfx.Vec2{X: min(r.Max.X, end.X), Y: min(r.Max.Y, end.Y)},
	}
	return inwardTiles(s.world.clipRoom(r, keep, ms.room), r, ms.roomStart, tile)
}

// inwardTiles moves every edge of cut that is not r's inward to a whole tile
// counted from from. Without tiles (0) it returns cut.
func inwardTiles(cut, r gfx.Rect, from, tile gfx.Vec2) gfx.Rect {
	if tile.X <= 0 || tile.Y <= 0 {
		return cut
	}
	step := func(e, from, tile float32, round func(float64) float64) float32 {
		return from + float32(round(float64((e-from)/tile)))*tile
	}
	if cut.Min.X != r.Min.X {
		cut.Min.X = step(cut.Min.X, from.X, tile.X, math.Ceil)
	}
	if cut.Min.Y != r.Min.Y {
		cut.Min.Y = step(cut.Min.Y, from.Y, tile.Y, math.Ceil)
	}
	if cut.Max.X != r.Max.X {
		cut.Max.X = step(cut.Max.X, from.X, tile.X, math.Floor)
	}
	if cut.Max.Y != r.Max.Y {
		cut.Max.Y = step(cut.Max.Y, from.Y, tile.Y, math.Floor)
	}
	return cut
}

// dragRoomEdges puts the dragged room's rectangle where the cursor at world
// position p takes it. Its map stays: what it holds keeps its world
// position, and the text of the finished drag says how.
func (s *Session) dragRoomEdges(p gfx.Vec2) {
	ms := &s.mouse
	v := s.world
	i := slices.IndexFunc(v.rooms, func(r Room) bool { return r.ID == ms.room })
	if i < 0 {
		return
	}
	r := s.resizedRect(p)
	v.rooms[i].Position, v.rooms[i].Size = r.Min, r.Max.Sub(r.Min)
	ms.moved = ms.moved || v.rooms[i].Position != ms.roomStart || v.rooms[i].Size != ms.roomSize
}

// emitRoomResize reports the dragged room's rectangle as a RoomResize, with
// the shifts of what it holds ([Session.resizeEvent]), unless the drag ended
// where it began. (ms.roomStart and ms.roomSize outlive the drag, which only
// resets the mode.)
func (s *Session) emitRoomResize(id string) {
	ms := &s.mouse
	for _, r := range s.world.rooms {
		if r.ID == id {
			if r.Position != ms.roomStart || r.Size != ms.roomSize {
				s.resizeEvent(r)
			}
			return
		}
	}
}

// roomCursor is the cursor shape the overview wants: the resize arrows over
// a handle (and for the whole drag), the default elsewhere.
func (s *Session) roomCursor() ebiten.CursorShapeType {
	e := roomEdges(0)
	switch {
	case s.mouse.mode == dragRoomResize:
		e = s.mouse.roomEdges
	case s.mouse.mode == dragNone && s.world != nil:
		if _, he, ok := s.roomHandleAt(s.e.LogicalToWindow(s.mouse.pos)); ok {
			e = he
		}
	case s.mouse.mode == dragRoomCreate:
		return ebiten.CursorShapeCrosshair
	}
	switch {
	case e&(edgeLeft|edgeTop) == edgeLeft|edgeTop, e&(edgeRight|edgeBottom) == edgeRight|edgeBottom:
		return ebiten.CursorShapeNWSEResize
	case e&(edgeRight|edgeTop) == edgeRight|edgeTop, e&(edgeLeft|edgeBottom) == edgeLeft|edgeBottom:
		return ebiten.CursorShapeNESWResize
	case e&(edgeLeft|edgeRight) != 0:
		return ebiten.CursorShapeEWResize
	case e&(edgeTop|edgeBottom) != 0:
		return ebiten.CursorShapeNSResize
	}
	if s.world != nil && s.world.room == "" && s.world.roomTool == RoomToolCreate {
		return ebiten.CursorShapeCrosshair
	}
	return ebiten.CursorShapeDefault
}

// roomHandleSize is the side, in gizmo pixels, of the squares drawn on the
// handles of a room.
const roomHandleSize = 6

// roomOutlineWidth is the width, in gizmo pixels, of a selected room's
// outline.
const roomOutlineWidth = 1.5

// strokeRoomOutline outlines the window-pixel rectangle r inside r, width
// gizmo pixels wide.
func (s *Session) strokeRoomOutline(screen ebiten.FinalScreen, r gfx.Rect, c color.RGBA, width float32) {
	w, h := r.Max.X-r.Min.X, r.Max.Y-r.Min.Y
	width *= s.gizmoPx()
	s.fillRect(screen, r.Min.X, r.Min.Y, w, width, c)
	s.fillRect(screen, r.Min.X, r.Max.Y-width, w, width, c)
	s.fillRect(screen, r.Min.X, r.Min.Y, width, h, c)
	s.fillRect(screen, r.Max.X-width, r.Min.Y, width, h, c)
}

// drawRoomHandles draws squares on the corners and edge midpoints of the
// selected room while it is the only one, and outlines each selected room in
// the warning color while a move or a resize puts it over another room.
func (s *Session) drawRoomHandles(screen ebiten.FinalScreen) {
	v := s.world
	ms := &s.mouse
	if v.roomTool != RoomToolSelect {
		return
	}
	c := roomSelectedColor
	if ms.moved && (ms.mode == dragRoom || ms.mode == dragRoomResize) {
		for _, r := range v.rooms {
			if v.roomSelected(r.ID) && v.overlapsRoom(r.Rect(), v.selectedRooms...) {
				c = roomWarnColor
				s.strokeRoomOutline(screen, s.windowRect(r.Rect()), c, roomOutlineWidth)
			}
		}
	}
	i := v.roomIndex(v.singleRoom())
	if i < 0 {
		return
	}
	wr := s.windowRect(v.rooms[i].Rect())
	mid := gfx.Vec2{X: (wr.Min.X + wr.Max.X) / 2, Y: (wr.Min.Y + wr.Max.Y) / 2}
	size := roomHandleSize * s.gizmoPx()
	for _, x := range []float32{wr.Min.X, mid.X, wr.Max.X} {
		for _, y := range []float32{wr.Min.Y, mid.Y, wr.Max.Y} {
			if x == mid.X && y == mid.Y {
				continue
			}
			s.fillRect(screen, x-size/2, y-size/2, size, size, c)
		}
	}
}

// applyRoomCursor sets the window's cursor shape to what the overview wants
// when that changed since the last call. A session outside the overview
// never touches the cursor, so a game or a shell keeps its own.
func (s *Session) applyRoomCursor() {
	want := ebiten.CursorShapeDefault
	if s.world != nil && s.world.room == "" && !s.play {
		want = s.roomCursor()
	}
	if want == s.cursorShape {
		return
	}
	s.cursorShape = want
	ebiten.SetCursorShape(want)
}

// commonCell is the smallest cell that is whole cells of tile and, on each
// axis where cell is a whole number of pixels, of cell too.
func commonCell(cell, tile gfx.Vec2) gfx.Vec2 {
	axis := func(c, tile float32) float32 {
		ci, ti := int(c), int(tile)
		if float32(ci) != c || ci <= 0 || ti <= 0 {
			return tile
		}
		return float32(ci / gcd(ci, ti) * ti)
	}
	return gfx.Vec2{X: axis(cell.X, tile.X), Y: axis(cell.Y, tile.Y)}
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}
