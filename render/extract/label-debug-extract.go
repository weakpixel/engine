package extract

import (
	"iter"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/hierarchy"
)

// LabelExtract queues a text item for every entity with a Transform and a
// Label: in world space, sorted like a sprite (a child by its root's Y), or
// in screen space with Transform.Pos in logical screen pixels when the
// entity has [gfx.ScreenSpace]. Labels are not culled: a label has no size
// before it is laid out, and texts are few.
type LabelExtract struct {
	view     ecs.View2[gfx.Transform, gfx.Label]                   // without Parent, ScreenSpace
	children ecs.View3[gfx.Transform, gfx.Label, hierarchy.Parent] // without ScreenSpace
	screen   ecs.View3[gfx.Transform, gfx.Label, gfx.ScreenSpace]
	res      resources
}

// NewLabelExtract returns the system for w.
func NewLabelExtract(w *ecs.World) *LabelExtract {
	return &LabelExtract{
		view:     ecs.NewView2[gfx.Transform, gfx.Label](w, ecs.Without[hierarchy.Parent](), ecs.Without[gfx.ScreenSpace]()),
		children: ecs.NewView3[gfx.Transform, gfx.Label, hierarchy.Parent](w, ecs.Without[gfx.ScreenSpace]()),
		screen:   ecs.NewView3[gfx.Transform, gfx.Label, gfx.ScreenSpace](w, ecs.Without[gfx.ScreenHidden]()),
	}
}

// Init implements system.Initializer.
func (s *LabelExtract) Init(ctx *system.Context) { s.res.init(ctx.World) }

// Run implements system.Runner.
func (s *LabelExtract) Run(ctx *system.Context) {
	for _, c := range s.view.Each() {
		t, l := c.Unpack()
		pushLabel(s.res.queue, render.WorldSpace, t, l, t.Pos.Y)
	}
	for _, c := range s.children.Each() {
		t, l, p := c.Unpack()
		pushLabel(s.res.queue, render.WorldSpace, t, l, childSortY(p))
	}
	for _, c := range s.screen.Each() {
		t, l, _ := c.Unpack()
		pushLabel(s.res.queue, render.ScreenSpace, t, l, t.Pos.Y)
	}
}

func pushLabel(q *render.Queue, space render.Space, t *gfx.Transform, l *gfx.Label, sortY float32) {
	q.Push(render.Item{
		Kind: render.KindText, Space: space, Layer: l.Layer, SortY: sortY,
		Pos: t.Pos, PrevPos: t.Prev.Pos, HasPrev: t.Prev.Set, Rot: t.Rot, Scale: scaleOrOne(t.Scale),
		Color: l.Color, Text: l.Text, Font: l.Font,
		Shader: l.Shader, Params: l.Params,
	})
}

// DebugExtract queues a world-space shape item for every entity with a
// Transform and a DebugShape, culled with its size taken into account (and
// counted in render.Queue.Culled). Shapes draw on layer
// DebugLayer, above ordinary content.
//
// It also draws the outlines a shape package publishes as the World's
// gfx.DebugOutlines resource: collision publishes its colliders as the last
// run placed them (nothing without a collision system), colored by the
// collider's lowest layer (collision.ColliderColor). Custom shapes draw as
// their bounds.
//
// Last it draws the shapes queued on the World's gfx.DebugDraw resource in
// this tick, not culled, and clears them.
type DebugExtract struct {
	// Margin grows the culling rectangle, in world units.
	Margin float32

	view ecs.View2[gfx.Transform, gfx.DebugShape]
	res  resources
}

// DebugLayer is the layer debug shapes are drawn on.
const DebugLayer int16 = 32767

// NewDebugExtract returns the system for w.
func NewDebugExtract(w *ecs.World) *DebugExtract {
	return &DebugExtract{view: ecs.NewView2[gfx.Transform, gfx.DebugShape](w)}
}

// Init implements system.Initializer.
func (s *DebugExtract) Init(ctx *system.Context) { s.res.init(ctx.World) }

// Run implements system.Runner.
func (s *DebugExtract) Run(ctx *system.Context) {
	bounds := s.res.bounds(s.Margin)
	culled := 0
	for _, c := range s.view.Each() {
		t, d := c.Unpack()
		// A circle's radius is in Size.X, so the diagonal covers every kind.
		if !bounds.Grow(diagonal(d.Size, scaleOrOne(t.Scale))).Contains(t.Pos) {
			culled++
			continue
		}
		s.res.queue.Push(render.Item{
			Kind: shapeKind(d.Kind), Layer: DebugLayer,
			Pos: t.Pos, PrevPos: t.Prev.Pos, HasPrev: t.Prev.Set, Rot: t.Rot, Scale: scaleOrOne(t.Scale),
			Size: d.Size, Color: d.Color,
		})
	}
	if o := ecs.GetResourceOrNil[gfx.DebugOutlines](ctx.World); o != nil && o.Outlines != nil {
		culled += s.outlines(o.Outlines, bounds)
	}
	if d := ecs.GetResourceOrNil[gfx.DebugDraw](ctx.World); d != nil {
		s.drawn(d)
	}
	s.res.queue.AddCulled(culled)
}

// drawn queues the shapes of d and clears it. They are few and short-lived,
// so they are not culled.
func (s *DebugExtract) drawn(d *gfx.DebugDraw) {
	one := gfx.Vec2{X: 1, Y: 1}
	for _, sh := range d.Shapes {
		it := render.Item{Kind: shapeKind(sh.Kind), Layer: DebugLayer, Scale: one, Color: sh.Color, Pos: sh.A, Size: sh.B}
		if sh.Kind == gfx.ShapeLine {
			it.Size = sh.B.Sub(sh.A) // a line item runs from Pos to Pos+Size
		}
		s.res.queue.Push(it)
	}
	d.Clear()
}

// outlines queues the outlines a shape package published as
// gfx.DebugOutlines and returns how many were culled.
func (s *DebugExtract) outlines(seq iter.Seq[gfx.DebugOutline], bounds gfx.Rect) (culled int) {
	one := gfx.Vec2{X: 1, Y: 1}
	for o := range seq {
		b := o.Bounds
		if o.Circle {
			b = gfx.Rect{Min: gfx.Vec2{X: o.Center.X - o.Radius, Y: o.Center.Y - o.Radius}, Max: gfx.Vec2{X: o.Center.X + o.Radius, Y: o.Center.Y + o.Radius}}
		}
		if b.Max.X < bounds.Min.X || b.Min.X > bounds.Max.X || b.Max.Y < bounds.Min.Y || b.Min.Y > bounds.Max.Y {
			culled++
			continue
		}
		it := render.Item{Kind: render.KindRect, Layer: DebugLayer, Scale: one, Color: o.Color,
			Pos: b.Min, Size: b.Max.Sub(b.Min)}
		if o.Circle {
			it.Kind, it.Pos, it.Size = render.KindCircle, o.Center, gfx.Vec2{X: o.Radius}
		}
		s.res.queue.Push(it)
	}
	return culled
}

func shapeKind(k gfx.ShapeKind) render.Kind {
	switch k {
	case gfx.ShapeCircle:
		return render.KindCircle
	case gfx.ShapeLine:
		return render.KindLine
	default:
		return render.KindRect
	}
}
