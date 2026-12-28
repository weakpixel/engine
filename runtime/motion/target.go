package motion

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/internal/fieldpath"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/runtime/physics"
	"github.com/weakpixel/engine/runtime/tween"
)

// Kind is the value type of a tweenable field.
type Kind uint8

// The value types tweens animate: the fields that have a lerp.
const (
	Float32 Kind = iota // float32
	Float64             // float64
	Vec2                // gfx.Vec2
	Color               // gfx.Color
)

// String returns the Go type name of the kind.
func (k Kind) String() string {
	switch k {
	case Float32:
		return "float32"
	case Float64:
		return "float64"
	case Vec2:
		return "Vec2"
	case Color:
		return "Color"
	}
	return fmt.Sprintf("Kind(%d)", uint8(k))
}

// starter starts a tween of one field: To, or From when from is set.
type starter[V any] func(tw *tween.Tweens, e ecs.Entity, v V, seconds float32, from bool) tween.Builder

// Target is a component field a tween can animate: the lens that writes it.
// Targets are shared by every caller in the process (see [TargetOf]), so
// every tween of a field overwrites the others on it, whether a script, a
// [Tween] component or Go code with the engine's own lens started it.
//
// A Target is safe for concurrent use; its methods only read it.
type Target struct {
	name string
	kind Kind

	f32 starter[float32]
	f64 starter[float64]
	vec starter[gfx.Vec2]
	col starter[gfx.Color]
}

// String returns the component type and path, "Transform.Pos".
func (t *Target) String() string { return t.name }

// Kind returns the value type of the field.
func (t *Target) Kind() Kind { return t.kind }

// StartFloat32 starts a tween of a float32 field (see [Kind]): To v, or
// From v when from is set. It panics if the field is not a float32.
func (t *Target) StartFloat32(tw *tween.Tweens, e ecs.Entity, v, seconds float32, from bool) tween.Builder {
	t.require(Float32)
	return t.f32(tw, e, v, seconds, from)
}

// StartFloat64 is [Target.StartFloat32] for a float64 field.
func (t *Target) StartFloat64(tw *tween.Tweens, e ecs.Entity, v float64, seconds float32, from bool) tween.Builder {
	t.require(Float64)
	return t.f64(tw, e, v, seconds, from)
}

// StartVec2 is [Target.StartFloat32] for a gfx.Vec2 field.
func (t *Target) StartVec2(tw *tween.Tweens, e ecs.Entity, v gfx.Vec2, seconds float32, from bool) tween.Builder {
	t.require(Vec2)
	return t.vec(tw, e, v, seconds, from)
}

// StartColor is [Target.StartFloat32] for a gfx.Color field.
func (t *Target) StartColor(tw *tween.Tweens, e ecs.Entity, v gfx.Color, seconds float32, from bool) tween.Builder {
	t.require(Color)
	return t.col(tw, e, v, seconds, from)
}

func (t *Target) require(k Kind) {
	if t.kind != k {
		panic(fmt.Sprintf("motion: field %s is a %s, not a %s", t.name, t.kind, k))
	}
}

// targetKey names a field by its component's Go type and path.
type targetKey struct {
	comp reflect.Type
	path string
}

// targets caches the Targets by field, so one field has one lens (and one
// overwrite rule) in the process. A failed lookup is not cached: it is a
// rare, cheap error.
var targets = struct {
	sync.Mutex
	byField map[targetKey]*Target
}{byField: map[targetKey]*Target{}}

// TargetOf returns the Target for the field at path (dotted, "Local.Pos")
// of the component type comp, whose component ID is id. The engine's own
// lenses serve the fields that have one (Transform.Pos, Transform.Scale,
// Transform.Rot, Sprite.Tint, KinematicTarget.Target), so tweens of those
// fields overwrite each other whoever started them and Scale keeps its
// zero-means-one rule. Every other field gets one [tween.FieldLens].
//
// Errors: a path that names no exported field reachable without a pointer,
// and a field that is not a float32, float64, gfx.Vec2 or gfx.Color. The
// cost is a map lookup under a mutex once the Target exists; resolve once
// and keep the result.
func TargetOf(comp reflect.Type, id ecs.ComponentID, path string) (*Target, error) {
	key := targetKey{comp, path}
	targets.Lock()
	defer targets.Unlock()
	if t := targets.byField[key]; t != nil {
		return t, nil
	}
	t, err := buildTarget(comp, id, path)
	if err != nil {
		return nil, err
	}
	targets.byField[key] = t
	return t, nil
}

func buildTarget(comp reflect.Type, id ecs.ComponentID, path string) (*Target, error) {
	name := comp.Name() + "." + path
	if t := builtinTargets[targetKey{comp, path}]; t != nil {
		return t, nil
	}
	res, err := fieldpath.Resolve(comp, path)
	if err != nil {
		return nil, err
	}
	f := res.Type
	t := &Target{name: name}
	switch f {
	case reflect.TypeFor[float32]():
		t.kind = Float32
		t.f32, err = fieldStarter(id, comp, path, tween.LerpFloat)
	case reflect.TypeFor[float64]():
		t.kind = Float64
		t.f64, err = fieldStarter(id, comp, path, lerpFloat64)
	case reflect.TypeFor[gfx.Vec2]():
		t.kind = Vec2
		t.vec, err = fieldStarter(id, comp, path, tween.LerpVec2)
	case reflect.TypeFor[gfx.Color]():
		t.kind = Color
		t.col, err = fieldStarter(id, comp, path, tween.LerpColor)
	default:
		return nil, fmt.Errorf("motion: cannot tween %s: it is a %s; tweens animate float, Vec2 and Color fields", name, f)
	}
	if err != nil {
		return nil, err
	}
	return t, nil
}

func fieldStarter[V any](id ecs.ComponentID, comp reflect.Type, path string, lerp func(a, b V, t float32) V) (starter[V], error) {
	lens, err := tween.NewFieldLens(id, comp, path, lerp)
	if err != nil {
		return nil, err
	}
	return func(tw *tween.Tweens, e ecs.Entity, v V, seconds float32, from bool) tween.Builder {
		if from {
			return tween.FromField(tw, e, lens, v, seconds)
		}
		return tween.ToField(tw, e, lens, v, seconds)
	}, nil
}

func typedStarter[C, V any](lens *tween.Lens[C, V]) starter[V] {
	return func(tw *tween.Tweens, e ecs.Entity, v V, seconds float32, from bool) tween.Builder {
		if from {
			return tween.From(tw, e, lens, v, seconds)
		}
		return tween.To(tw, e, lens, v, seconds)
	}
}

func lerpFloat64(a, b float64, t float32) float64 { return a + (b-a)*float64(t) }

// builtinTargets are the engine's own lenses, by component type and path.
// Using them (instead of a FieldLens) is what makes a tween of the same
// field started from Go code overwrite one started from data.
var builtinTargets = map[targetKey]*Target{
	{reflect.TypeFor[gfx.Transform](), "Pos"}:              {name: "Transform.Pos", kind: Vec2, vec: typedStarter(tween.Pos)},
	{reflect.TypeFor[gfx.Transform](), "Scale"}:            {name: "Transform.Scale", kind: Vec2, vec: typedStarter(tween.Scale)},
	{reflect.TypeFor[gfx.Transform](), "Rot"}:              {name: "Transform.Rot", kind: Float32, f32: typedStarter(tween.Rot)},
	{reflect.TypeFor[gfx.Sprite](), "Tint"}:                {name: "Sprite.Tint", kind: Color, col: typedStarter(tween.Tint)},
	{reflect.TypeFor[physics.KinematicTarget](), "Target"}: {name: "KinematicTarget.Target", kind: Vec2, vec: typedStarter(physics.KinematicTargetPos)},
}

// Field is a component field named by data: the result of [ResolveField].
type Field struct {
	// Key is the key of the component, "Sprite" or "mylib.Health".
	Key string
	// Path is the dotted path inside the component, "Tint".
	Path string
	// Comp is the ID of the component type.
	Comp ecs.ComponentID
	// Target animates the field.
	Target *Target
}

// String returns the field as written in a [Tween], "Sprite.Tint".
func (f Field) String() string { return f.Key + "." + f.Path }

var fields = struct {
	sync.Mutex
	byName map[string]Field
}{byName: map[string]Field{}}

// ResolveField resolves a field written as in [Tween.Field]: a component
// key, then a dotted path. "Sprite.Tint" is the component Sprite, path
// Tint; "game.Health.Shown" the component game.Health (a lower-case first
// part is a group), path Shown. Results are cached by name.
//
// Errors name the field: no component with that key, no such field, or a
// field of a kind tweens cannot animate. Call [Check] to validate a name in
// a tool without a World.
func ResolveField(name string) (Field, error) {
	fields.Lock()
	f, ok := fields.byName[name]
	fields.Unlock()
	if ok {
		return f, nil
	}
	f, err := resolveField(name)
	if err != nil {
		return Field{}, err
	}
	fields.Lock()
	fields.byName[name] = f
	fields.Unlock()
	return f, nil
}

// Check reports why name cannot be tweened (see [ResolveField]); nil when
// it can.
func Check(name string) error {
	_, err := ResolveField(name)
	return err
}

func resolveField(name string) (Field, error) {
	parts := strings.Split(name, ".")
	group, nameAt := "", 0
	if len(parts) > 0 && god.IsGroup(parts[0]) {
		group, nameAt = parts[0], 1
	}
	if len(parts) < nameAt+2 || !god.IsName(parts[nameAt]) {
		return Field{}, fmt.Errorf("motion: field %q: want a component key and a path, such as Sprite.Tint", name)
	}
	c, ok := god.LookupComponent(group, parts[nameAt])
	if !ok {
		return Field{}, fmt.Errorf("motion: field %q: no component %s", name, god.ComponentKey(group, parts[nameAt]))
	}
	v, err := c.Decode(json.RawMessage("null"))
	if err != nil || v == nil {
		return Field{}, fmt.Errorf("motion: field %q: component %s has no Go type", name, c.Key())
	}
	path := strings.Join(parts[nameAt+1:], ".")
	t, err := TargetOf(reflect.TypeOf(v), c.RuntimeID, path)
	if err != nil {
		return Field{}, fmt.Errorf("motion: field %q: %w", name, err)
	}
	return Field{Key: c.Key(), Path: path, Comp: c.RuntimeID, Target: t}, nil
}
