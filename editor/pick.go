package editor

import (
	"cmp"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/hierarchy"
)

// handleSize is the side of the square that stands for an object with a
// Transform and nothing drawable the editor can measure.
const handleSize = 8

// hit is a pickable object with its world bounds and draw order.
type hit struct {
	id     string
	bounds gfx.Rect
	// current is set for an object on the current objects layer of a room
	// ([Session.Band]).
	current bool
	layer   int16
	y       float32
	index   int // document order
	// marker is set for an object without art, drawn as a marker icon at
	// pos, over the picture: it is picked within markerPx.
	marker bool
	pos    gfx.Vec2
}

// bounds returns the world-space rectangle of the object with entity e, and
// false when it has no Transform (it cannot be placed in the viewport).
// Sprites use the visible art of their loaded frame (alpha > 0; the whole
// frame while loading or unreadable), with the renderer's pivot rules and
// Transform.Scale; rotation and flips are ignored. A NineSlice and a
// ParallaxPanel use their whole rectangle. A DebugShape uses its outline;
// anything else a handle around Transform.Pos.
func bounds(w *ecs.World, sprites render.SpriteStore, alpha *alphaCache, e ecs.Entity) (gfx.Rect, int16, bool) {
	if ecs.GetCompOrNil[gfx.Transform](w, e) == nil {
		return gfx.Rect{}, 0, false
	}
	// An attached object's Transform is written by the hierarchy stage, which
	// has not run yet for objects spawned since the last tick (a document framed
	// right after its document applied): compose its placement instead.
	world, ok := hierarchy.WorldOf(w, e)
	if !ok {
		return gfx.Rect{}, 0, false
	}
	t := &world
	scale := t.Scale
	if scale == (gfx.Vec2{}) {
		scale = gfx.Vec2{X: 1, Y: 1}
	}
	if sp := ecs.GetCompOrNil[gfx.Sprite](w, e); sp != nil {
		frame := sprites.Get(sp.ID)
		origin := sp.Origin
		if origin == (gfx.Vec2{}) {
			origin = frame.Origin
		}
		// Like render.spriteShift: the trimmed image starts at Offset in the
		// untrimmed frame, and the pivot is a fraction of the untrimmed size.
		shift := gfx.Vec2{X: frame.Offset.X - origin.X*frame.Size.X, Y: frame.Offset.Y - origin.Y*frame.Size.Y}
		art := alpha.of(sprites, sp.ID, frame)
		shift = shift.Add(gfx.Vec2{X: float32(art.Min.X), Y: float32(art.Min.Y)})
		size := gfx.Vec2{X: float32(art.Dx()), Y: float32(art.Dy())}
		a := t.Pos.Add(gfx.Vec2{X: shift.X * scale.X, Y: shift.Y * scale.Y})
		b := a.Add(gfx.Vec2{X: size.X * scale.X, Y: size.Y * scale.Y})
		return normRect(a, b), sp.Layer, true
	}
	if p, ok := panelOf(w, sprites, e); ok {
		// A panel is its whole rectangle from the Origin pivot, scaled by
		// Transform.Scale.
		a := t.Pos.Sub(gfx.Vec2{X: p.origin.X * p.shown.X * scale.X, Y: p.origin.Y * p.shown.Y * scale.Y})
		layer, _ := drawnLayer(w, e)
		return normRect(a, a.Add(gfx.Vec2{X: p.shown.X * scale.X, Y: p.shown.Y * scale.Y})), layer, true
	}
	if ds := ecs.GetCompOrNil[gfx.DebugShape](w, e); ds != nil {
		switch ds.Kind {
		case gfx.ShapeRect, gfx.ShapeLine:
			return normRect(t.Pos, t.Pos.Add(ds.Size)), 0, true
		case gfx.ShapeCircle:
			r := gfx.Vec2{X: ds.Size.X, Y: ds.Size.X}
			return gfx.Rect{Min: t.Pos.Sub(r), Max: t.Pos.Add(r)}, 0, true
		}
	}
	h := gfx.Vec2{X: handleSize / 2, Y: handleSize / 2}
	return gfx.Rect{Min: t.Pos.Sub(h), Max: t.Pos.Add(h)}, 0, true
}

// normRect is the rectangle spanned by a and b in any order (negative
// scales and lines flip them).
func normRect(a, b gfx.Vec2) gfx.Rect {
	return gfx.Rect{
		Min: gfx.Vec2{X: min(a.X, b.X), Y: min(a.Y, b.Y)},
		Max: gfx.Vec2{X: max(a.X, b.X), Y: max(a.Y, b.Y)},
	}
}

// shown reports whether the editor's view shows the object o, so that it can
// be picked: its world layer is not hidden in the editor, and art is not on a
// layer the game hides. A marker icon stays on a layer only the game hides,
// because the editor draws it and not the game.
func (s *Session) shown(o *object) bool {
	if s.world != nil && s.WorldLayerHidden(s.world.layers[o.root]) {
		return false
	}
	w := s.e.World()
	layer, draws := drawnLayer(w, o.entity)
	return !draws || !hasArt(w, o.entity) || !s.e.Layers().Hidden(layer)
}

// hits returns the placeable objects the view shows, in draw order,
// front-most first: higher render layer, then lower on screen (larger Y, as
// Y-sorted layers draw it), then later in the document.
func (s *Session) hits() []hit {
	w := s.e.World()
	band := s.Band()
	hs := make([]hit, 0, len(s.order))
	for i, id := range s.order {
		o := s.objs[id]
		if !w.IsAlive(o.entity) || !s.shown(o) {
			continue
		}
		r, layer, ok := s.objectBounds(o.entity)
		if !ok {
			continue
		}
		if l, draws := drawnLayer(w, o.entity); draws {
			layer = l // also of a label or particles, which have no bounds of their own
		}
		pos := ecs.GetComp[gfx.Transform](w, o.entity).Pos
		hs = append(hs, hit{
			id: id, bounds: r, layer: layer, y: pos.Y, index: i,
			current: band != "" && s.world.layers[o.root] == band,
			marker:  !hasArt(w, o.entity), pos: s.objectWorldPoint(o.entity, pos),
		})
	}
	slices.SortStableFunc(hs, func(a, b hit) int {
		return cmp.Or(cmp.Compare(b.layer, a.layer), cmp.Compare(b.y, a.y), cmp.Compare(b.index, a.index))
	})
	return hs
}

// minPickPx is the least size, in device-independent window pixels, of the
// area that picks an object. A tiny sprite or a zoomed-out view would
// otherwise leave a target of a pixel or two.
const minPickPx = 12

// markerPx is the side, in device-independent window pixels, of the marker
// icon of an object without art (see markerIcons), and the area that picks
// it: a glyph of up to 10 pixels with a border.
const markerPx = 16

// nativeDeviceScale is the last display scale observed while Ebiten is
// drawing. It starts at one because tools and headless tests can update an
// engine without running Ebiten's game loop, where Monitor is not safe to
// call on macOS.
var nativeDeviceScale = 1.0

// deviceScale is the display's scale factor (devicePixelRatio in a browser):
// window pixels are device pixels. It is a variable so tests can set it.
var deviceScale = func() float64 { return nativeDeviceScale }

// refreshDeviceScale updates the native display scale. Call this only from an
// Ebiten draw callback: Monitor must run on Ebiten's thread before RunGame and
// is concurrent-safe only after the game loop has started.
func refreshDeviceScale() {
	if m := ebiten.Monitor(); m != nil {
		nativeDeviceScale = max(m.DeviceScaleFactor(), 1)
	}
}

// Pick returns the id of the object a click at the world position p selects
// first: the first of [Session.pickAll].
func (s *Session) Pick(p gfx.Vec2) (string, bool) {
	if ids := s.pickAll(p); len(ids) > 0 {
		return ids[0], true
	}
	return "", false
}

// pickAll returns the ids of the shown objects under the world position p, in
// the order clicks go through them: the objects of the current layer
// ([Session.Band]) before the others, and in each group the marker icons,
// which are drawn over the picture, before the objects whose bounds contain
// p, front-most first. When there is none, an object smaller on screen than
// minPickPx is picked within that size around its center (only the nearest
// one), so small objects stay clickable.
func (s *Session) pickAll(p gfx.Vec2) []string {
	perUnit := s.windowPxPerUnit()
	if perUnit <= 0 {
		return nil
	}
	hs := s.hits()
	icon := markerPx * float32(deviceScale()) / perUnit // in world units
	// The current layer's icons and objects, then those of the others.
	var groups [4][]string
	for _, h := range hs {
		onIcon := h.marker && atLeast(gfx.Rect{Min: h.pos, Max: h.pos}, icon).Contains(p)
		if !onIcon && !h.bounds.Contains(p) {
			continue
		}
		g := 0
		if !h.current {
			g += 2
		}
		if !onIcon {
			g++
		}
		groups[g] = append(groups[g], h.id)
	}
	if ids := slices.Concat(groups[:]...); len(ids) > 0 {
		return ids
	}
	least := minPickPx * float32(deviceScale()) / perUnit
	var best []string
	bestD := float32(math.Inf(1))
	for _, h := range hs {
		if !atLeast(h.bounds, least).Contains(p) {
			continue
		}
		c := gfx.Vec2{X: (h.bounds.Min.X + h.bounds.Max.X) / 2, Y: (h.bounds.Min.Y + h.bounds.Max.Y) / 2}
		if d := p.Sub(c).Len(); d < bestD {
			best, bestD = []string{h.id}, d
		}
	}
	return best
}

// windowPxPerUnit is the size of one world unit in window pixels, 0 before
// the view has a size.
func (s *Session) windowPxPerUnit() float32 {
	unit := s.windowRect(gfx.Rect{Max: gfx.Vec2{X: 1, Y: 1}})
	return unit.Max.X - unit.Min.X
}

// Bounds returns the world bounds of the object with id, as picking sees
// them.
func (s *Session) Bounds(id string) (gfx.Rect, bool) {
	o, ok := s.objs[id]
	if !ok || !s.e.World().IsAlive(o.entity) {
		return gfx.Rect{}, false
	}
	r, _, ok := s.objectBounds(o.entity)
	return r, ok
}

// objectBounds returns bounds in the editor's world coordinate system. The
// renderer keeps ScreenSpace positions in logical screen pixels; prefab stages
// center those pixels for preview, while the world editor maps them through
// its camera before tools frame, pick or outline them.
func (s *Session) objectBounds(e ecs.Entity) (gfx.Rect, int16, bool) {
	r, layer, ok := bounds(s.e.World(), s.e.Stores().Sprites(), s.alpha, e)
	if !ok || ecs.GetCompOrNil[gfx.ScreenSpace](s.e.World(), e) == nil {
		return r, layer, ok
	}
	return s.screenRectToWorld(r), layer, true
}

func (s *Session) screenRectToWorld(r gfx.Rect) gfx.Rect {
	if !s.InStage() {
		cam, size := s.e.Camera(), s.screenSize()
		return normRect(cam.ScreenToWorld(r.Min, size), cam.ScreenToWorld(r.Max, size))
	}
	center := s.screenPreviewCenter()
	offset := gfx.Vec2{X: -center.X, Y: -center.Y}
	return gfx.Rect{Min: r.Min.Add(offset), Max: r.Max.Add(offset)}
}

// objectWorldPoint converts p, in the space of e's Transform.Pos, to the
// editor's world coordinates: they differ for a ScreenSpace object.
func (s *Session) objectWorldPoint(e ecs.Entity, p gfx.Vec2) gfx.Vec2 {
	if ecs.GetCompOrNil[gfx.ScreenSpace](s.e.World(), e) == nil {
		return p
	}
	if !s.InStage() {
		return s.e.Camera().ScreenToWorld(p, s.screenSize())
	}
	return p.Sub(s.screenPreviewCenter())
}

// objectPoint is the inverse of [Session.objectWorldPoint]: it converts the
// world position p, such as the cursor, to the space of e's Transform.Pos.
func (s *Session) objectPoint(e ecs.Entity, p gfx.Vec2) gfx.Vec2 {
	if ecs.GetCompOrNil[gfx.ScreenSpace](s.e.World(), e) == nil {
		return p
	}
	if !s.InStage() {
		return s.e.Camera().WorldToScreen(p, s.screenSize())
	}
	return p.Add(s.screenPreviewCenter())
}

func (s *Session) screenPreviewCenter() gfx.Vec2 {
	size := s.screenSize()
	return gfx.Vec2{X: float32(size.X) / 2, Y: float32(size.Y) / 2}
}
