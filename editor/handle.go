package editor

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/xmath"
)

// The gizmo sizes are in gizmo pixels: device-independent pixels times the
// host's gizmo scale ([Session.gizmoPx]), so the gizmos look the same on any
// display and grow with the setting.
const (
	// handleLen is the length of a move handle's arrows.
	handleLen = 40
	// handleTolerance is how far from an arrow's line a press still grabs it.
	handleTolerance = 6
	// handleThickness is the drawn width of an arrow line.
	handleThickness = 2
	// rotateRadius is the radius of the rotate ring, knobRadius the reach
	// (and size) of its knob.
	rotateRadius = 56
	knobRadius   = 8
	ringDots     = 32
	// scaleOffset is the scale box's distance from the origin on both axes,
	// scaleHalf its half side.
	scaleOffset = 26
	scaleHalf   = 5
	// arrowHead is the side of the square at the end of a move arrow.
	arrowHead = 6
)

// Gizmo scales a host may set ([Session.SetGizmoScale]).
const (
	MinGizmoScale = 1
	MaxGizmoScale = 3
)

// SetGizmoScale sets how large the gizmos of the selected object are drawn
// and picked: 1 (the default) to 3 times their size. A value outside that
// range is clamped to it.
func (s *Session) SetGizmoScale(scale float32) {
	s.gizmoScale = min(max(scale, MinGizmoScale), MaxGizmoScale)
}

// GizmoScale returns the gizmo scale, 1 unless [Session.SetGizmoScale]
// changed it.
func (s *Session) GizmoScale() float32 { return max(s.gizmoScale, MinGizmoScale) }

// gizmoPx is the number of window pixels a gizmo pixel takes: the display's
// scale (window pixels are device pixels) times the gizmo scale.
func (s *Session) gizmoPx() float32 { return float32(deviceScale()) * s.GizmoScale() }

var (
	handleXColor = color.RGBA{R: 235, G: 70, B: 70, A: 255}
	handleYColor = color.RGBA{R: 80, G: 200, B: 90, A: 255}
	rotateColor  = color.RGBA{R: 90, G: 150, B: 255, A: 255}
	ringColor    = color.RGBA{R: 90, G: 150, B: 255, A: 120}
	scaleColor   = color.RGBA{R: 230, G: 230, B: 230, A: 255}
)

// handleOrigin returns where the move handle of the single selected object
// stands, in window pixels (its Transform.Pos, or the middle of a camera
// zone), and false when no handle is
// shown: nothing or several objects are selected, or the object has no
// Transform.
func (s *Session) handleOrigin() (gfx.Vec2, bool) {
	if len(s.selection) != 1 {
		return gfx.Vec2{}, false
	}
	t := s.transformOf(s.selection[0])
	if t == nil {
		return gfx.Vec2{}, false
	}
	cam := s.e.Camera()
	return s.e.LogicalToWindow(cam.WorldToScreen(s.gizmoPoint(s.objs[s.selection[0]].entity, t.Pos), s.screenSize())), true
}

// gizmo names a handle of the selected object.
type gizmo uint8

const (
	gizmoMoveX gizmo = iota + 1
	gizmoMoveY
	gizmoRotate
	gizmoScale
	gizmoMotion // the end point of a TweenMotion
	gizmoResize // a resize knob of a NineSlice
	gizmoMoveXY // the icon in the middle of a camera zone
)

// rotateKnob returns where the rotate knob stands for an object at window
// position o with rotation rot, px window pixels per gizmo pixel: on the
// ring, at the angle of its Rot.
func rotateKnob(o gfx.Vec2, rot, px float32) gfx.Vec2 {
	return o.Add(xmath.FromAngle(rot).Mul(rotateRadius * px))
}

// scaleBox returns the center of the scale box for an object at o, px
// window pixels per gizmo pixel.
func scaleBox(o gfx.Vec2, px float32) gfx.Vec2 {
	return o.Add(gfx.Vec2{X: scaleOffset * px, Y: scaleOffset * px})
}

// pickGizmo returns the gizmo of the single selected object under the
// window pixel p, and false when p is on none. The root of a prefab stage has
// no move arrows ([Session.anchored]). The rotate knob wins over the
// scale box, which wins over a nine-slice's resize knobs, which win over the
// move arrows (a motion's knob wins over all); the X arrow wins over the Y
// arrow where both are in reach (at the origin). A camera zone has no rotate
// knob and no scale box, and its icon at the origin moves it on both axes.
func (s *Session) pickGizmo(p gfx.Vec2) (gizmo, bool) {
	o, ok := s.handleOrigin()
	if !ok {
		return 0, false
	}
	px := s.gizmoPx()
	// A motion's end point is tested first: it may stand on top of the
	// other gizmos, and it is the one the author is placing.
	if k, ok := s.motionKnob(); ok && p.Sub(k).Len() <= knobRadius*px {
		return gizmoMotion, true
	}
	zone := s.zoneSelected()
	if !zone && p.Sub(rotateKnob(o, s.transformOf(s.selection[0]).Rot, px)).Len() <= knobRadius*px {
		return gizmoRotate, true
	}
	reach := (scaleHalf + handleTolerance/2) * px
	if b := p.Sub(scaleBox(o, px)); !zone && xmath.Abs(b.X) <= reach && xmath.Abs(b.Y) <= reach {
		return gizmoScale, true
	}
	if _, ok := s.nineSliceKnobAt(p); ok {
		return gizmoResize, true
	}
	if s.anchored(s.selection[0]) {
		return 0, false // the root of a stage does not move
	}
	if d := p.Sub(o); zone && max(xmath.Abs(d.X), xmath.Abs(d.Y)) <= markerPx/2*float32(deviceScale()) {
		return gizmoMoveXY, true
	}
	dx := xmath.SegmentDist(p, o, o.Add(gfx.Vec2{X: handleLen * px}))
	dy := xmath.SegmentDist(p, o, o.Add(gfx.Vec2{Y: handleLen * px}))
	switch {
	case dx <= handleTolerance*px && dx <= dy:
		return gizmoMoveX, true
	case dy <= handleTolerance*px:
		return gizmoMoveY, true
	}
	return 0, false
}

// drawHandle draws the gizmos of the selected object (the root of a prefab
// stage gets no move arrows, see [Session.anchored]) at a fixed size on
// screen (gizmo pixels, see [Session.gizmoPx]): the move arrows (a red one to the right for X, a green one down for
// Y), a ring with the rotate knob at the object's rotation, and the scale
// box on the diagonal. A camera zone has only the arrows, which start at its
// icon.
func (s *Session) drawHandle(screen ebiten.FinalScreen) {
	o, ok := s.handleOrigin()
	if !ok {
		return
	}
	px := s.gizmoPx()
	length, thick, head := handleLen*px, handleThickness*px, arrowHead*px
	zone := s.zoneSelected()
	if !s.anchored(s.selection[0]) {
		start := float32(0)
		if zone {
			start = markerPx / 2 * float32(deviceScale()) // beside the icon
		}
		s.fillRect(screen, o.X+start, o.Y-thick/2, length-start, thick, handleXColor)
		s.fillRect(screen, o.X+length-head/2, o.Y-head/2, head, head, handleXColor)
		s.fillRect(screen, o.X-thick/2, o.Y+start, thick, length-start, handleYColor)
		s.fillRect(screen, o.X-head/2, o.Y+length-head/2, head, head, handleYColor)
	}
	if zone {
		return
	}
	radius, dot := rotateRadius*px, 2*px
	for i := range ringDots {
		a := float64(i) * 2 * math.Pi / ringDots
		s.fillRect(screen, o.X+float32(math.Cos(a))*radius-dot/2, o.Y+float32(math.Sin(a))*radius-dot/2, dot, dot, ringColor)
	}
	k, knob := rotateKnob(o, s.transformOf(s.selection[0]).Rot, px), knobRadius*px
	s.fillRect(screen, k.X-knob/2, k.Y-knob/2, knob, knob, rotateColor)
	b, half := scaleBox(o, px), scaleHalf*px
	s.fillRect(screen, b.X-half, b.Y-half, 2*half, 2*half, scaleColor)
}
