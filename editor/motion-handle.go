package editor

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/hierarchy"
	"github.com/weakpixel/engine/runtime/motion"
)

// MotionKey is the component key of motion.Tween, the "Tween motion"
// feature's component. The end point of one that moves the object's position
// is a handle in the viewport ([Session.motionEnd]).
const MotionKey = "TweenMotion"

// motionColor is the dashed line and knob of a motion's end point.
var motionColor = color.RGBA{R: 255, G: 150, B: 40, A: 255}

// motionDashGap is the distance, in gizmo pixels, between the dashes of a
// motion's line, motionDash the side of a dash.
const (
	motionDashGap = 8
	motionDash    = 3
)

// motionEnd describes the TweenMotion of the single selected object when it
// moves the object's position: the object's position and the position its
// end point is at. ok is false for no selection or several, an
// object without a Transform or a motion, a motion of another field (a
// tint, a scale) and a Value that is no vector (the system would refuse it).
// Both are in the space of Transform.Pos ([Session.objectWorldPoint]).
//
// For a child the hierarchy places, the end point lies in the parent's
// space: it moves with the parent, as the tween does.
func (s *Session) motionEnd() (m *motion.Tween, start, end gfx.Vec2, ok bool) {
	if len(s.selection) != 1 {
		return nil, gfx.Vec2{}, gfx.Vec2{}, false
	}
	o := s.objs[s.selection[0]]
	w := s.e.World()
	if o == nil || !w.IsAlive(o.entity) {
		return nil, gfx.Vec2{}, gfx.Vec2{}, false
	}
	m = ecs.GetCompOrNil[motion.Tween](w, o.entity)
	t := s.transformOf(s.selection[0])
	if m == nil || t == nil || !motion.IsPositionField(motion.FieldFor(w, o.entity, m)) {
		return nil, gfx.Vec2{}, gfx.Vec2{}, false
	}
	v, relative, valid := m.Move()
	if !valid {
		return nil, gfx.Vec2{}, gfx.Vec2{}, false
	}
	if motion.FieldFor(w, o.entity, m) == "Parent.Local.Pos" {
		p, parent, found := s.parentOf(s.selection[0])
		if !found {
			return nil, gfx.Vec2{}, gfx.Vec2{}, false
		}
		target := v
		if relative {
			target = p.Local.Pos.Add(v)
		}
		l := p.Local
		l.Pos = target
		return m, t.Pos, hierarchy.Compose(parent, l).Pos, true
	}
	if relative {
		return m, t.Pos, t.Pos.Add(v), true
	}
	return m, t.Pos, v, true
}

// worldToWindow converts a world position to window pixels, where the
// gizmos live.
func (s *Session) worldToWindow(p gfx.Vec2) gfx.Vec2 {
	return s.e.LogicalToWindow(s.e.Camera().WorldToScreen(p, s.screenSize()))
}

// motionKnob returns the window position of the selected object's motion
// knob, and false when it has none.
func (s *Session) motionKnob() (gfx.Vec2, bool) {
	_, _, end, ok := s.motionEnd()
	if !ok {
		return gfx.Vec2{}, false
	}
	return s.worldToWindow(s.objectWorldPoint(s.objs[s.selection[0]].entity, end)), true
}

// dragMotionTo puts the end point of the selected object's motion at the
// cursor, at the world position cur: rounded by the snap mode, and written back as the motion's Value (relative to the start when
// the motion is relative, in the parent's space for a child). The component
// is written in place; endDrag reports it.
func (s *Session) dragMotionTo(cur gfx.Vec2) {
	id := s.selection[0]
	m, start, _, ok := s.motionEnd()
	if !ok {
		return
	}
	cur = s.objectPoint(s.objs[id].entity, cur)
	if g, ok := s.snapGrid(); ok {
		cur = g.Snap(cur, bothAxes)
	}
	_, relative, _ := m.Move()
	target, origin := cur, start
	if p, parent, found := s.parentOf(id); found && motion.FieldFor(s.e.World(), s.objs[id].entity, m) == "Parent.Local.Pos" {
		// The tween moves Local.Pos: convert the cursor into the parent's space.
		target = hierarchy.LocalOf(parent, gfx.Transform{Pos: cur, Rot: parent.Rot, Scale: parent.Scale}).Pos
		origin = p.Local.Pos
	}
	if relative {
		target = target.Sub(origin)
	}
	// Whole thousandths: a drag must not write float noise into the file.
	target = gfx.Vec2{X: thousandths(target.X), Y: thousandths(target.Y)}
	if v, _, _ := m.Move(); v != target || m.Value == nil {
		m.Value = target
		s.mouse.moved = true
	}
}

// thousandths rounds v to three decimals, computed in float64 so that a
// whole number stays whole (v/0.001*0.001 in float32 does not).
func thousandths(v float32) float32 { return float32(math.Round(float64(v)*1000) / 1000) }

// drawMotion draws the dashed line from the selected object to the end point
// of its motion and the knob that drags it, sized in gizmo pixels
// ([Session.gizmoPx]).
func (s *Session) drawMotion(screen ebiten.FinalScreen) {
	_, start, end, ok := s.motionEnd()
	if !ok {
		return
	}
	en := s.objs[s.selection[0]].entity
	a, b := s.worldToWindow(s.objectWorldPoint(en, start)), s.worldToWindow(s.objectWorldPoint(en, end))
	px := s.gizmoPx()
	dash, knob := motionDash*px, knobRadius*px
	n := max(int(b.Sub(a).Len()/(motionDashGap*px)), 1)
	for i := 0; i < n; i += 2 {
		p := a.Add(b.Sub(a).Mul(float32(i) / float32(n)))
		s.fillRect(screen, p.X-dash/2, p.Y-dash/2, dash, dash, motionColor)
	}
	s.fillRect(screen, b.X-knob/2, b.Y-knob/2, knob, knob, motionColor)
}
