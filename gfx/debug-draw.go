package gfx

// DebugDrawShape is one shape queued on a [DebugDraw] for the current tick.
type DebugDrawShape struct {
	// Kind is ShapeRect, ShapeCircle or ShapeLine.
	Kind ShapeKind
	// A is the rectangle's corner with the smallest coordinates, the circle's
	// center or the line's start; B is the rectangle's size, the radius in X
	// or the line's end.
	A, B Vec2
	// Color is the line color.
	Color Color
}

// DebugDraw is a World resource for immediate-mode debug drawing in world
// space: code calls Line, Rect or Circle during a tick, the debug overlay
// draws the shapes in that tick's frame (on the debug layer, like
// [DebugShape]) and then forgets them, so a shape that should stay is drawn
// again every tick.
//
// While On is false (the overlay is off) the calls do nothing, so debug code
// costs a branch and can stay in a game. The engine sets On with its debug
// overlay. Appending allocates only while the slice grows to the largest
// number of shapes in a tick.
type DebugDraw struct {
	// On reports whether shapes are collected; the engine keeps it equal to
	// its debug overlay switch.
	On bool
	// Shapes are the shapes of the current tick, read and cleared by the
	// overlay.
	Shapes []DebugDrawShape
}

// Line queues a line from a to b.
func (d *DebugDraw) Line(a, b Vec2, c Color) {
	if d.On {
		d.Shapes = append(d.Shapes, DebugDrawShape{Kind: ShapeLine, A: a, B: b, Color: c})
	}
}

// Rect queues the outline of r.
func (d *DebugDraw) Rect(r Rect, c Color) {
	if d.On {
		d.Shapes = append(d.Shapes, DebugDrawShape{Kind: ShapeRect, A: r.Min, B: r.Max.Sub(r.Min), Color: c})
	}
}

// Circle queues the outline of the circle of radius r around center.
func (d *DebugDraw) Circle(center Vec2, r float32, c Color) {
	if d.On {
		d.Shapes = append(d.Shapes, DebugDrawShape{Kind: ShapeCircle, A: center, B: Vec2{X: r}, Color: c})
	}
}

// Clear forgets the queued shapes and keeps the slice's capacity.
func (d *DebugDraw) Clear() { d.Shapes = d.Shapes[:0] }
