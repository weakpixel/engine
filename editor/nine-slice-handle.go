package editor

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/collision"
)

// This file contains the resize handles of a NineSlice, ParallaxPanel,
// Collider or CameraZone: eight knobs on panels, zones and rectangular colliders, or one radius
// knob on a circle. The geometry is in plain functions ([nineSliceBox]), so
// that tests need no session.

// NineSliceKey is the component key of gfx.NineSlice, the component whose
// Size the resize knobs write ([Session.nineSliceTarget]).
const NineSliceKey = "NineSlice"

// ParallaxPanelKey is the component key of gfx.ParallaxPanel, which has the
// same knobs.
const ParallaxPanelKey = "ParallaxPanel"

// ColliderKey is the component key of a rectangular collision.Collider whose
// Size the resize knobs write ([Session.resizeTarget]).
const ColliderKey = "Collider"

// CameraZoneKey is the component key of camera.Zone, whose Size the resize
// knobs write too ([zoneTarget]).
const CameraZoneKey = "CameraZone"

const (
	// resizeKnob is the side of a resize knob, in gizmo pixels.
	resizeKnob = 6
	// minPanelSize is the smallest Size a resize leaves a panel with, per
	// axis: a zero Size would mean "the image's own size".
	minPanelSize = 1
)

var (
	resizeKnobColor = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	// resizeKnobEdge outlines a knob so that it shows on light and dark art.
	resizeKnobEdge = color.RGBA{R: 20, G: 20, B: 20, A: 255}
)

// nineSliceBox is the placement of a panel: where gfx.Transform puts it and
// how big the component draws it, with the zero values already resolved
// (Size is the drawn size, Scale is not 0).
type nineSliceBox struct {
	pos    gfx.Vec2 // Transform.Pos, the pivot's world position
	size   gfx.Vec2 // NineSlice.Size before Scale
	origin gfx.Vec2 // NineSlice.Origin, the pivot as a fraction of size
	scale  gfx.Vec2 // Transform.Scale, positive on both axes
}

// rect returns the world rectangle the panel covers.
func (b nineSliceBox) rect() gfx.Rect {
	min := gfx.Vec2{X: b.pos.X - b.origin.X*b.size.X*b.scale.X, Y: b.pos.Y - b.origin.Y*b.size.Y*b.scale.Y}
	return gfx.Rect{Min: min, Max: min.Add(gfx.Vec2{X: b.size.X * b.scale.X, Y: b.size.Y * b.scale.Y})}
}

// movesPos reports whether resizing by the edges e writes Transform.Pos: the
// pivot sits at origin along the size, so it only stays when the edge that
// follows the cursor is the side the pivot is on.
func (b nineSliceBox) movesPos(e roomEdges) bool {
	return (e&edgeLeft != 0 && b.origin.X != 1) || (e&edgeRight != 0 && b.origin.X != 0) ||
		(e&edgeTop != 0 && b.origin.Y != 1) || (e&edgeBottom != 0 && b.origin.Y != 0)
}

// resizeNineSlice returns the Size and Pos of the panel b after its edges e
// followed a cursor that moved by d (world units). The side opposite to a
// grabbed edge keeps its world position, whatever the origin is. Size is
// whole pixels, at least [minPanelSize] per axis, so an edge stops that
// short of the opposite one. With grid set, a grabbed edge's world position
// is rounded to it first. An axis whose edge the cursor did not move on is
// returned as it was, so a click changes nothing.
func resizeNineSlice(b nineSliceBox, e roomEdges, d gfx.Vec2, grid *Grid) (size, pos gfx.Vec2) {
	var snapX, snapY func(float32) float32
	if grid != nil {
		snapX = func(v float32) float32 { return grid.Snap(gfx.Vec2{X: v}, gfx.Vec2{X: 1}).X }
		snapY = func(v float32) float32 { return grid.Snap(gfx.Vec2{Y: v}, gfx.Vec2{Y: 1}).Y }
	}
	size.X, pos.X = resizeAxis(b.pos.X, b.size.X, b.origin.X, b.scale.X, e&edgeLeft != 0, e&edgeRight != 0, d.X, snapX)
	size.Y, pos.Y = resizeAxis(b.pos.Y, b.size.Y, b.origin.Y, b.scale.Y, e&edgeTop != 0, e&edgeBottom != 0, d.Y, snapY)
	return size, pos
}

// resizeAxis is resizeNineSlice along one axis: lo or hi is the grabbed
// edge (the left or top, the right or bottom), d the cursor's movement and
// snap rounds an edge's position (nil for free).
func resizeAxis(pos, size, origin, scale float32, lo, hi bool, d float32, snap func(float32) float32) (newSize, newPos float32) {
	if (!lo && !hi) || d == 0 {
		return size, pos
	}
	start := pos - origin*size*scale
	end := start + size*scale
	if lo {
		start += d
		if snap != nil {
			start = snap(start)
		}
	} else {
		end += d
		if snap != nil {
			end = snap(end)
		}
	}
	// Whole pixels of the image, not of the screen: scale is the factor from
	// Size to world units.
	newSize = max(float32(math.Round(float64((end-start)/scale))), minPanelSize)
	if lo {
		start = end - newSize*scale
	}
	// The pivot is a fraction of the new size from the edge that held.
	// Whole thousandths: a drag must not write float noise into the file.
	return newSize, thousandths(start + origin*newSize*scale)
}

// knob is one resize knob of a panel.
type knob struct {
	edges roomEdges // the edges it grabs
	at    gfx.Vec2  // its center, in window pixels
}

// nineSliceKnobs returns the eight knobs of a panel whose rectangle is win
// (window pixels): the corners first, then the middles of the top, bottom,
// left and right edges. The order decides a tie when knobs overlap on a
// small panel.
func nineSliceKnobs(win gfx.Rect) [8]knob {
	cx, cy := (win.Min.X+win.Max.X)/2, (win.Min.Y+win.Max.Y)/2
	return [8]knob{
		{edgeLeft | edgeTop, gfx.Vec2{X: win.Min.X, Y: win.Min.Y}},
		{edgeRight | edgeTop, gfx.Vec2{X: win.Max.X, Y: win.Min.Y}},
		{edgeLeft | edgeBottom, gfx.Vec2{X: win.Min.X, Y: win.Max.Y}},
		{edgeRight | edgeBottom, gfx.Vec2{X: win.Max.X, Y: win.Max.Y}},
		{edgeTop, gfx.Vec2{X: cx, Y: win.Min.Y}},
		{edgeBottom, gfx.Vec2{X: cx, Y: win.Max.Y}},
		{edgeLeft, gfx.Vec2{X: win.Min.X, Y: cy}},
		{edgeRight, gfx.Vec2{X: win.Max.X, Y: cy}},
	}
}

// sizedPanel is the resizable component of an object: a gfx.NineSlice or a
// gfx.ParallaxPanel.
type sizedPanel struct {
	key    string    // the component's key
	size   *gfx.Vec2 // its Size field
	shown  gfx.Vec2  // the size it draws at: a zero side is its image's own
	origin gfx.Vec2
}

// resizeTarget is the component rectangle currently controlled by the resize
// knobs. box.pos is the position used by [resizeNineSlice]; transformPos
// converts its result back to the object's Transform.Pos. Panels use their
// pivot position directly, while a collider's box begins at Transform.Pos plus
// Collider.Offset.
type resizeTarget struct {
	key          string
	size         *gfx.Vec2
	box          nineSliceBox
	transformPos func(gfx.Vec2) gfx.Vec2
	// screen is set for a panel of a ScreenSpace object: its box is in
	// logical screen pixels, like Transform.Pos. A Collider is always in the
	// world.
	screen bool
	circle bool
	center gfx.Vec2
	scaleX float32
}

// panelOf returns the panel of the entity en, and false when it has none.
func panelOf(w *ecs.World, sprites render.SpriteStore, en ecs.Entity) (sizedPanel, bool) {
	if ns := ecs.GetCompOrNil[gfx.NineSlice](w, en); ns != nil {
		size := ns.Size
		if size.X == 0 || size.Y == 0 {
			// The frame size, as the renderer reads it.
			frame := sprites.Get(ns.ID)
			if size.X == 0 {
				size.X = frame.Size.X
			}
			if size.Y == 0 {
				size.Y = frame.Size.Y
			}
		}
		return sizedPanel{key: NineSliceKey, size: &ns.Size, shown: size, origin: ns.Origin}, true
	}
	if p := ecs.GetCompOrNil[gfx.ParallaxPanel](w, en); p != nil {
		size := p.FrameSize(func(id gfx.SpriteHandle) gfx.Vec2 { return sprites.Get(id).Size })
		return sizedPanel{key: ParallaxPanelKey, size: &p.Size, shown: size, origin: p.Origin}, true
	}
	return sizedPanel{}, false
}

// colliderTarget returns the built-in resizable Collider of en, and false for
// a custom shape or animation-owned body. Its offset is part of the displayed
// geometry but is never edited by a resize.
func colliderTarget(w *ecs.World, en ecs.Entity, t *gfx.Transform) (resizeTarget, bool) {
	c := ecs.GetCompOrNil[collision.Collider](w, en)
	if c == nil || (c.Shape != collision.ShapeRect && c.Shape != collision.ShapeCircle) {
		return resizeTarget{}, false
	}
	scale := scaleOrOne(t.Scale)
	if c.Shape == collision.ShapeCircle {
		return resizeTarget{
			key:    ColliderKey,
			size:   &c.Size,
			box:    nineSliceBox{size: c.Size},
			circle: true,
			center: t.Pos.Add(gfx.Vec2{X: c.Offset.X * scale.X, Y: c.Offset.Y * scale.Y}),
			scaleX: scale.X,
		}, true
	}
	offset := gfx.Vec2{X: c.Offset.X * scale.X, Y: c.Offset.Y * scale.Y}
	return resizeTarget{
		key:          ColliderKey,
		size:         &c.Size,
		box:          nineSliceBox{pos: t.Pos.Add(offset), size: c.Size, origin: gfx.Vec2{}, scale: scale},
		transformPos: func(pos gfx.Vec2) gfx.Vec2 { return pos.Sub(offset) },
	}, true
}

// nineSliceTarget returns the panel the resize knobs belong to: the single
// selected object's panel, its (world) Transform and the placement they give.
// It is retained for panel-specific callers; resizeTarget adds rectangular
// Collider support.
func (s *Session) nineSliceTarget() (p sizedPanel, t *gfx.Transform, box nineSliceBox, ok bool) {
	if len(s.selection) != 1 {
		return sizedPanel{}, nil, nineSliceBox{}, false
	}
	id := s.selection[0]
	o, t := s.objs[id], s.transformOf(id)
	if o == nil || t == nil || t.Rot != 0 || !s.e.World().IsAlive(o.entity) {
		return sizedPanel{}, nil, nineSliceBox{}, false
	}
	scale := scaleOrOne(t.Scale)
	if scale.X < 0 || scale.Y < 0 {
		return sizedPanel{}, nil, nineSliceBox{}, false
	}
	if p, ok = panelOf(s.e.World(), s.e.Stores().Sprites(), o.entity); !ok {
		return sizedPanel{}, nil, nineSliceBox{}, false
	}
	return p, t, nineSliceBox{pos: t.Pos, size: p.shown, origin: p.origin, scale: scale}, true
}

// resizeTarget returns the selected object's resizable rectangle. A panel
// wins over a Collider when an object has both, preserving the existing panel
// gizmo behavior, and a Collider over a camera zone.
func (s *Session) resizeTarget() (target resizeTarget, t *gfx.Transform, ok bool) {
	if len(s.selection) != 1 {
		return resizeTarget{}, nil, false
	}
	id := s.selection[0]
	o, t := s.objs[id], s.transformOf(id)
	if o == nil || t == nil || !s.e.World().IsAlive(o.entity) {
		return resizeTarget{}, nil, false
	}
	if _, zone := s.zoneArea(o.entity); zone { // ignores rotation and scale
		target, ok = zoneTarget(s.e.World(), o.entity, t)
		return target, t, ok
	}
	if t.Rot != 0 {
		return resizeTarget{}, nil, false
	}
	scale := scaleOrOne(t.Scale)
	if scale.X < 0 || scale.Y < 0 {
		return resizeTarget{}, nil, false
	}
	if p, ok := panelOf(s.e.World(), s.e.Stores().Sprites(), o.entity); ok {
		target = resizeTarget{
			key:          p.key,
			size:         p.size,
			box:          nineSliceBox{pos: t.Pos, size: p.shown, origin: p.origin, scale: scale},
			transformPos: func(pos gfx.Vec2) gfx.Vec2 { return pos },
			screen:       ecs.GetCompOrNil[gfx.ScreenSpace](s.e.World(), o.entity) != nil,
		}
		return target, t, true
	}
	if target, ok = colliderTarget(s.e.World(), o.entity, t); !ok {
		target, ok = zoneTarget(s.e.World(), o.entity, t)
	}
	return target, t, ok
}

// shownNineSliceKnobs returns the eight knobs of the selected resizable
// component in window pixels and which of them are shown. The root of a
// prefab stage does not move ([Session.anchored]), so it only shows the knobs
// that leave Transform.Pos alone. ok is false when the selection has no
// knobs ([Session.resizeTarget]).
func (s *Session) shownNineSliceKnobs() (ks [8]knob, shown [8]bool, ok bool) {
	target, _, ok := s.resizeTarget()
	if !ok {
		return ks, shown, false
	}
	r := target.box.rect()
	if target.screen {
		r = s.screenRectToWorld(r)
	}
	ks = nineSliceKnobs(s.windowRect(r))
	anchored := s.anchored(s.selection[0])
	for i, k := range ks {
		shown[i] = !anchored || !target.box.movesPos(k.edges)
	}
	return ks, shown, true
}

// nineSliceKnobAt returns the edges of the resize knob under the window
// position p. Where rectangular knobs overlap the nearest wins, the first of
// the [nineSliceKnobs] order on a tie. A circle returns its right-edge marker.
func (s *Session) nineSliceKnobAt(p gfx.Vec2) (roomEdges, bool) {
	if target, _, ok := s.resizeTarget(); ok && target.circle {
		knob := s.circleKnob(target)
		reach := (resizeKnob/2 + handleTolerance/2) * s.gizmoPx()
		if max(abs32(p.X-knob.X), abs32(p.Y-knob.Y)) <= reach {
			return edgeRight, true
		}
		return 0, false
	}
	ks, shown, ok := s.shownNineSliceKnobs()
	if !ok {
		return 0, false
	}
	reach := (resizeKnob/2 + handleTolerance/2) * s.gizmoPx()
	best, found := roomEdges(0), false
	bestDist := reach + 1
	for i, k := range ks {
		d := p.Sub(k.at)
		if dist := max(abs32(d.X), abs32(d.Y)); shown[i] && dist <= reach && dist < bestDist {
			best, bestDist, found = k.edges, dist, true
		}
	}
	return best, found
}

// circleKnob returns the rightmost radius knob of a circle target in window
// pixels. The target's scale is positive because resizeTarget filters flipped
// transforms.
func (s *Session) circleKnob(target resizeTarget) gfx.Vec2 {
	return s.windowPoint(target.center.Add(gfx.Vec2{X: target.size.X * target.scaleX}))
}

// windowPoint maps a world point to window pixels.
func (s *Session) windowPoint(p gfx.Vec2) gfx.Vec2 {
	return s.e.LogicalToWindow(s.e.Camera().WorldToScreen(p, s.screenSize()))
}

func abs32(v float32) float32 { return float32(math.Abs(float64(v))) }

// dragNineSliceTo continues a resize drag with the cursor at world position
// cur: the resizable component's Size, and Pos when it moves, are written in
// place (the Local of an attached object follows, as for a move). endDrag
// reports them.
func (s *Session) dragNineSliceTo(cur gfx.Vec2) {
	ms := &s.mouse
	id := ms.items[0].id
	target, t, ok := s.resizeTarget()
	if !ok {
		return
	}
	if ms.circle {
		s.dragCircleTo(cur, target)
		return
	}
	grab := ms.grab
	if target.screen {
		e := s.objs[id].entity
		cur, grab = s.objectPoint(e, cur), s.objectPoint(e, grab)
	}
	var grid *Grid
	if g, snap := s.snapGrid(); snap {
		grid = &g
	}
	size, boxPos := resizeNineSlice(ms.startBox, ms.knobEdges, cur.Sub(grab), grid)
	pos := target.transformPos(boxPos)
	// Once the drag changed anything, Size is written even where it equals
	// the start again, which also writes out a zero Size as the real one.
	if size != ms.startBox.size || ms.moved {
		*target.size = size
		if target.key == ColliderKey {
			staticsChanged(s.e.World())
		}
	}
	if pos != t.Pos {
		// Prev moves with Pos, so the paused frame shows the new place
		// without blending.
		t.Prev.Pos = t.Prev.Pos.Add(pos.Sub(t.Pos))
		t.Pos = pos
		s.dragged(id)
	}
	ms.moved = ms.moved || size != ms.startBox.size || pos != ms.items[0].start
}

// dragCircleTo resizes a circle from its rightmost point. The center stays
// fixed, so the drag changes no Transform or Parent placement.
func (s *Session) dragCircleTo(cur gfx.Vec2, target resizeTarget) {
	ms := &s.mouse
	startRadius := ms.startBox.size.X
	right := target.center.X + startRadius*target.scaleX + cur.X - ms.grab.X
	if grid, snap := s.snapGrid(); snap {
		right = grid.Snap(gfx.Vec2{X: right}, gfx.Vec2{X: 1}).X
	}
	radius := max(float32(math.Round(float64((right-target.center.X)/target.scaleX))), minPanelSize)
	changed := radius != startRadius
	if changed || ms.moved {
		target.size.X = radius
		staticsChanged(s.e.World())
	}
	ms.moved = ms.moved || changed
}

// drawNineSliceKnobs draws the resize knobs of the selected panel or collider,
// sized in gizmo pixels ([Session.gizmoPx]).
func (s *Session) drawNineSliceKnobs(screen ebiten.FinalScreen) {
	target, _, ok := s.resizeTarget()
	if !ok {
		return
	}
	if target.circle {
		s.drawResizeKnob(screen, s.circleKnob(target))
		return
	}
	ks, shown, _ := s.shownNineSliceKnobs()
	for i, k := range ks {
		if !shown[i] {
			continue
		}
		s.drawResizeKnob(screen, k.at)
	}
}

func (s *Session) drawResizeKnob(screen ebiten.FinalScreen, at gfx.Vec2) {
	px := s.gizmoPx()
	side, rim := resizeKnob*px, px
	s.fillRect(screen, at.X-side/2-rim, at.Y-side/2-rim, side+2*rim, side+2*rim, resizeKnobEdge)
	s.fillRect(screen, at.X-side/2, at.Y-side/2, side, side, resizeKnobColor)
}
