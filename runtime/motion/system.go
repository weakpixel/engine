package motion

import (
	"encoding/json"
	"fmt"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/physics"
	"github.com/weakpixel/engine/runtime/tween"
)

// DefaultMove is the offset of a [Tween] that targets a position and has no
// Value: a new "Tween motion" already moves the object, so it can be seen
// and its end point grabbed in the editor. The tween is relative.
var DefaultMove = gfx.Vec2{X: 96}

// System starts the tween of every [Tween] component that has not started
// one yet. It only starts them: [tween.System] advances them, so run it
// right before that system (game.Engine does, in the camera stage).
//
// A Tween whose tween cannot start is reported once, through the report
// function of [NewSystem], and never retried, so a broken field costs one
// message, not one per tick. Refused are:
//
//   - a Field that names no component or field, a field that is not a float,
//     Vec2 or Color, an object without that component, and a Value of the
//     wrong shape;
//   - a position tween of a kinematic body that physics does not drive:
//     tweening Transform.Pos or Parent.Local.Pos teleports the body, so
//     riders are not carried; add KinematicTarget ("Driven by tweens") and
//     leave Field empty;
//   - a position tween of a kinematic body on a child that follows its
//     parent: physics moves the body, then the hierarchy stage places the
//     child from its parent again, so the two fight (see
//     doc/guide/engine/hierarchy.md). Put the body on a root object.
//
// The tweens are the engine's ordinary ones: they run on the game clock,
// stop while the game is paused and are cleared by the editor's Stop.
type System struct {
	w      *ecs.World
	tweens *tween.Tweens
	report func(error)
	view   ecs.View1[Tween]
}

// NewSystem returns the system that starts the Tween components of w on
// tw. report receives the errors described at [System]; nil discards them.
// It is called inside the system's run, so it must not change w.
func NewSystem(w *ecs.World, tw *tween.Tweens, report func(error)) *System {
	if tw == nil {
		panic("motion: nil Tweens")
	}
	if report == nil {
		report = func(error) {}
	}
	return &System{w: w, tweens: tw, report: report, view: ecs.NewView1[Tween](w)}
}

// Run implements system.Runner. Cost: one pass over the Tween components,
// 0 allocations once every tween has started.
func (s *System) Run(*system.Context) {
	for e, m := range s.view.Each() {
		if m.started {
			continue
		}
		m.started = true // also when refused: report once, never retry
		if err := s.start(e, m); err != nil {
			s.report(fmt.Errorf("%w (%s)", err, s.describe(e)))
		}
	}
}

// describe names an entity for a message: its prefab when it has one.
func (s *System) describe(e ecs.Entity) string {
	if key, ok := god.PrefabOf(s.w, e); ok {
		return fmt.Sprintf("entity %v, prefab %s", e, key)
	}
	return fmt.Sprintf("entity %v", e)
}

// start starts the tween of m on e.
func (s *System) start(e ecs.Entity, m *Tween) error {
	f, err := ResolveField(FieldFor(s.w, e, m))
	if err != nil {
		return err
	}
	if !s.w.HasComp(e, f.Comp) {
		return fmt.Errorf("motion: Field %s: the object has no %s component", f, f.Key)
	}
	if err := s.checkBody(e, f); err != nil {
		return err
	}
	value, relative := m.Value, m.Relative
	if value == nil {
		if !isPosition(f) {
			return fmt.Errorf("motion: Field %s: Value is empty", f)
		}
		value, relative = DefaultMove, true // a new motion already moves, so the editor handle has a length
	}
	if f.Target.Kind() == Color {
		relative = false // tween.Builder.Relative is for numbers; colors are always absolute
	}
	if f.Key == "KinematicTarget" && relative {
		s.seedKinematicTarget(e)
	}
	b, err := s.startTween(e, m, value, f.Target)
	if err != nil {
		return fmt.Errorf("motion: Field %s: %w", f, err)
	}
	if relative {
		b = b.Relative()
	}
	b = b.Ease(m.Ease).Delay(m.Delay)
	switch m.Loop {
	case PingPong:
		b.Yoyo().Repeat(-1)
	case Restart:
		b.Repeat(-1)
	}
	return nil
}

// startTween decodes value as the field's kind and starts the tween.
func (s *System) startTween(e ecs.Entity, m *Tween, value any, t *Target) (tween.Builder, error) {
	switch t.Kind() {
	case Float32:
		v, err := decodeValue[float32](value, t.Kind())
		return start(err, func() tween.Builder { return t.StartFloat32(s.tweens, e, v, m.Seconds, false) })
	case Float64:
		v, err := decodeValue[float64](value, t.Kind())
		return start(err, func() tween.Builder { return t.StartFloat64(s.tweens, e, v, m.Seconds, false) })
	case Vec2:
		v, err := decodeValue[gfx.Vec2](value, t.Kind())
		return start(err, func() tween.Builder { return t.StartVec2(s.tweens, e, v, m.Seconds, false) })
	default:
		v, err := decodeValue[gfx.Color](value, t.Kind())
		return start(err, func() tween.Builder { return t.StartColor(s.tweens, e, v, m.Seconds, false) })
	}
}

func start(err error, f func() tween.Builder) (tween.Builder, error) {
	if err != nil {
		return tween.Builder{}, err
	}
	return f(), nil
}

// decodeValue converts a Value, as a file or code holds it (a number, a
// map from JSON, a gfx.Vec2 or gfx.Color), to the field's type through its
// JSON form, which is the form the docs promise.
func decodeValue[V any](raw any, k Kind) (V, error) {
	var v V
	data, err := json.Marshal(raw)
	if err == nil {
		err = json.Unmarshal(data, &v)
	}
	if err != nil {
		return v, fmt.Errorf("Value %v is not a %s: %w", raw, k, err)
	}
	return v, nil
}

// isPosition reports whether f is one of the fields that place an object.
func isPosition(f Field) bool { return IsPositionField(f.String()) }

// checkBody refuses the position tweens of kinematic bodies described at
// [System].
func (s *System) checkBody(e ecs.Entity, f Field) error {
	if !isPosition(f) {
		return nil
	}
	body := ecs.GetCompOrNil[physics.Body](s.w, e)
	if body == nil || body.Kind != physics.Kinematic {
		return nil
	}
	if followsParent(s.w, e) {
		return fmt.Errorf("motion: a kinematic body on a child that follows its parent cannot be tweened: the hierarchy places it again after physics moves it; put the body on a root object")
	}
	if f.Key != "KinematicTarget" {
		return fmt.Errorf("motion: Field %s would teleport a kinematic body and not carry its riders; add KinematicTarget (Driven by tweens) and leave Field empty", f)
	}
	return nil
}

// seedKinematicTarget gives a KinematicTarget that physics has not seen
// yet its body's position, so a relative tween does not start from the
// origin when physics has not run (physics does the same on its first
// tick, so the seed never disagrees with it).
func (s *System) seedKinematicTarget(e ecs.Entity) {
	kt := ecs.GetCompOrNil[physics.KinematicTarget](s.w, e)
	t := ecs.GetCompOrNil[gfx.Transform](s.w, e)
	if kt != nil && t != nil && kt.Target == (gfx.Vec2{}) {
		kt.Target = t.Pos
	}
}
