package script

import (
	"fmt"
	"reflect"
	"sync"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/internal/fieldpath"
	"github.com/weakpixel/engine/physics"
	"github.com/weakpixel/engine/tween"
	"github.com/weakpixel/engine/xmath"
)

// tweenField is the value of a field selector on a component type,
// comp.Transform.Pos or comp.Parent.Local.Pos: the field a tween writes.
// Field values are made once per component and path and cached, so
// selecting one in a script allocates nothing after the first time; the
// lens behind it is built on its first tween and cached too, so every
// script that tweens a field shares one lens and its overwrite rule.
type tweenField struct {
	comp *structType
	path string       // "Local.Pos"
	name string       // "comp.Parent.Local.Pos", for messages
	typ  reflect.Type // the field's Go type

	children map[string]*tweenField
	start    tweenStart // nil until the first tween
	err      error      // why the field cannot be tweened, once known
}

// tweenStart starts a tween of one field: To, or From when from is set. It
// converts the script value to the field's type and fails for a value of
// another type.
type tweenStart func(tw *tween.Tweens, e ecs.Entity, v goscript.Value, seconds float32, from bool) (tween.Builder, error)

// tweenFields guards the field values and their children and lenses. Field
// values are process-wide like the struct types they belong to.
var tweenFields sync.Mutex

// tweenFieldType is the script type of field values. Their fields are the
// fields of the selected struct, known at run time only, so they are read
// through Select.
var tweenFieldType = &goscript.Type{Name: "Field"}

func init() {
	tweenFieldType.String = func(v goscript.Value) string {
		f, _ := goscript.HostPointer[tweenField](tweenFieldType, v)
		return f.name
	}
	tweenFieldType.Select = func(_ *goscript.VM, v goscript.Value, name string) (goscript.Value, error) {
		f, _ := goscript.HostPointer[tweenField](tweenFieldType, v)
		child, err := f.child(name)
		if err != nil {
			return goscript.Value{}, err
		}
		return goscript.HostValue(tweenFieldType, child), nil
	}
}

// selectField is the TypeSelect hook of a component type: comp.Transform.Pos.
func (st *structType) selectField(_ *goscript.VM, name string) (goscript.Value, error) {
	tweenFields.Lock()
	if st.fields == nil {
		st.fields = &tweenField{comp: st, name: st.t.Name, typ: st.rtype}
	}
	root := st.fields
	tweenFields.Unlock()
	f, err := root.child(name)
	if err != nil {
		return goscript.Value{}, err
	}
	return goscript.HostValue(tweenFieldType, f), nil
}

// child returns the field value f.name, resolving and caching it on first
// use.
func (f *tweenField) child(name string) (*tweenField, error) {
	tweenFields.Lock()
	defer tweenFields.Unlock()
	if c := f.children[name]; c != nil {
		return c, nil
	}
	path := name
	if f.path != "" {
		path = f.path + "." + name
	}
	res, err := fieldpath.Resolve(f.comp.rtype, path)
	if err != nil {
		return nil, fmt.Errorf("%s has no field %s", f.name, name)
	}
	c := &tweenField{comp: f.comp, path: path, name: f.name + "." + name, typ: res.Type}
	if f.children == nil {
		f.children = map[string]*tweenField{}
	}
	f.children[name] = c
	return c, nil
}

// starter returns the function that starts tweens of f, building its lens
// on first use: a built-in lens of the engine where the field has one (so
// script and Go tweens of the field overwrite each other), otherwise a
// tween.FieldLens.
func (f *tweenField) starter() (tweenStart, error) {
	tweenFields.Lock()
	defer tweenFields.Unlock()
	if f.start != nil || f.err != nil {
		return f.start, f.err
	}
	if f.path == "" {
		f.err = fmt.Errorf("cannot tween %s: select a field, such as %s.Pos", f.name, f.name)
		return nil, f.err
	}
	if s := builtinTweens[builtinKey{f.comp.rtype, f.path}]; s != nil {
		f.start = s
		return s, nil
	}
	f.start, f.err = fieldStarter(f)
	return f.start, f.err
}

// builtinKey names a field that has a lens in the engine.
type builtinKey struct {
	comp reflect.Type
	path string
}

// builtinTweens are the engine's own lenses, by component and path.
var builtinTweens = map[builtinKey]tweenStart{
	{reflect.TypeFor[gfx.Transform](), "Pos"}:              typedStarter(tween.Pos, asVec2, "Vec2"),
	{reflect.TypeFor[gfx.Transform](), "Scale"}:            typedStarter(tween.Scale, asVec2, "Vec2"),
	{reflect.TypeFor[gfx.Transform](), "Rot"}:              typedStarter(tween.Rot, asFloat32, "float"),
	{reflect.TypeFor[gfx.Sprite](), "Tint"}:                typedStarter(tween.Tint, AsColor, "Color"),
	{reflect.TypeFor[physics.KinematicTarget](), "Target"}: typedStarter(physics.KinematicTargetPos, asVec2, "Vec2"),
}

// fieldStarter builds a tween.FieldLens for f by the field's Go type.
func fieldStarter(f *tweenField) (tweenStart, error) {
	switch f.typ {
	case reflect.TypeFor[float32]():
		return newFieldStarter(f, tween.LerpFloat, asFloat32, "float")
	case reflect.TypeFor[float64]():
		return newFieldStarter(f, lerpFloat64, asFloat64, "float")
	case vec2RType:
		return newFieldStarter(f, tween.LerpVec2, asVec2, "Vec2")
	case colorRType:
		return newFieldStarter(f, tween.LerpColor, AsColor, "Color")
	}
	return nil, fmt.Errorf("cannot tween %s: it is a %s; tweens animate float, Vec2 and Color fields", f.name, f.typ)
}

func newFieldStarter[V any](f *tweenField, lerp func(a, b V, t float32) V, conv func(goscript.Value) (V, bool), want string) (tweenStart, error) {
	lens, err := tween.NewFieldLens(f.comp.id, f.comp.rtype, f.path, lerp)
	if err != nil {
		return nil, err
	}
	return func(tw *tween.Tweens, e ecs.Entity, v goscript.Value, seconds float32, from bool) (tween.Builder, error) {
		x, ok := conv(v)
		if !ok {
			return tween.Builder{}, tweenValueError(f.name, v, want)
		}
		if from {
			return tween.FromField(tw, e, lens, x, seconds), nil
		}
		return tween.ToField(tw, e, lens, x, seconds), nil
	}, nil
}

func typedStarter[C, V any](lens *tween.Lens[C, V], conv func(goscript.Value) (V, bool), want string) tweenStart {
	name := ComponentTypeName("", reflect.TypeFor[C]().Name())
	return func(tw *tween.Tweens, e ecs.Entity, v goscript.Value, seconds float32, from bool) (tween.Builder, error) {
		x, ok := conv(v)
		if !ok {
			return tween.Builder{}, tweenValueError(name, v, want)
		}
		if from {
			return tween.From(tw, e, lens, x, seconds), nil
		}
		return tween.To(tw, e, lens, x, seconds), nil
	}
}

func tweenValueError(field string, v goscript.Value, want string) error {
	return fmt.Errorf("cannot use %s as %s for %s", kindName(v), want, field)
}

func asVec2(v goscript.Value) (xmath.Vec2, bool) { return AsVec2(v) }

func asFloat32(v goscript.Value) (float32, bool) {
	f, ok := v.Number()
	return float32(f), ok
}

func asFloat64(v goscript.Value) (float64, bool) { return v.Number() }

func lerpFloat64(a, b float64, t float32) float64 { return a + (b-a)*float64(t) }

// tweenType is a running tween in scripts: an inline value holding its
// tween.ID, with the Builder options as methods that return the tween, so
// they chain: tween.To(...).Ease(tween.OutBack).Yoyo(). On a tween that has
// finished or was killed every method is a no-op.
var tweenType = &goscript.Type{Name: "Tween", Inline: true}

// easeType is a tween.Ease in scripts: the constants tween.Linear to
// tween.Step.
var easeType = &goscript.Type{Name: "Ease", Inline: true}

func tweenValue(id tween.ID) goscript.Value { return tweenType.Make(id.Uint64()) }

func init() {
	tweenType.String = func(v goscript.Value) string {
		bits, _ := tweenType.Bits(v)
		return fmt.Sprintf("Tween(%d)", uint32(bits))
	}
	easeType.String = func(v goscript.Value) string {
		bits, _ := easeType.Bits(v)
		return "tween." + tween.Ease(bits).String()
	}
	tweenType.Methods = map[string]func(*goscript.Call) error{
		"Ease": tweenOption("Ease", func(c *goscript.Call, b tween.Builder) error {
			bits, ok := easeType.Bits(c.Arg(1))
			if !ok {
				return fmt.Errorf("Tween.Ease: argument 1: want an ease such as tween.OutBack, got %s", kindName(c.Arg(1)))
			}
			b.Ease(tween.Ease(bits))
			return nil
		}),
		"Delay": tweenOption("Delay", func(c *goscript.Call, b tween.Builder) error {
			s, err := c.Float(1)
			b.Delay(float32(s))
			return err
		}),
		"Speed": tweenOption("Speed", func(c *goscript.Call, b tween.Builder) error {
			f, err := c.Float(1)
			if err != nil {
				return err
			}
			if f < 0 {
				return fmt.Errorf("Tween.Speed: negative speed %v", f)
			}
			b.Speed(float32(f))
			return nil
		}),
		"Repeat": tweenOption("Repeat", func(c *goscript.Call, b tween.Builder) error {
			n, err := c.Int(1)
			b.Repeat(int(n))
			return err
		}),
		"Yoyo":          tweenFlag("Yoyo", tween.Builder.Yoyo),
		"Unscaled":      tweenFlag("Unscaled", tween.Builder.Unscaled),
		"Relative":      tweenFlag("Relative", tween.Builder.Relative),
		"Additive":      tweenFlag("Additive", tween.Builder.Additive),
		"DespawnOnDone": tweenFlag("DespawnOnDone", tween.Builder.DespawnOnDone),
		"Then": tweenOption("Then", func(c *goscript.Call, b tween.Builder) error {
			next, ok := tweenType.Bits(c.Arg(1))
			if !ok {
				return fmt.Errorf("Tween.Then: argument 1: want Tween, got %s", kindName(c.Arg(1)))
			}
			b.Then(tween.IDFromUint64(next))
			return nil
		}),
		"OnDone": tweenOption("OnDone", tweenOnDone),
		"Running": func(c *goscript.Call) error {
			tw, id, err := tweenRecv(c, "Running")
			if err != nil {
				return err
			}
			c.Return(goscript.Bool(tw.Running(id)))
			return nil
		},
	}
}

// tweenRecv returns the Tweens of the call's runtime and the receiver's ID.
func tweenRecv(c *goscript.Call, method string) (*tween.Tweens, tween.ID, error) {
	bits, ok := tweenType.Bits(c.Arg(0))
	if !ok {
		return nil, tween.ID{}, fmt.Errorf("Tween.%s: receiver is %s, not a Tween", method, kindName(c.Arg(0)))
	}
	rt := runtimeOf(c.VM())
	if rt == nil {
		return nil, tween.ID{}, fmt.Errorf("Tween.%s: %w", method, errNotInstalled)
	}
	return rt.engine.Tweens(), tween.IDFromUint64(bits), nil
}

// tweenOption is a chaining method: it applies set and returns the
// receiver.
func tweenOption(method string, set func(c *goscript.Call, b tween.Builder) error) func(*goscript.Call) error {
	return func(c *goscript.Call) error {
		tw, id, err := tweenRecv(c, method)
		if err != nil {
			return err
		}
		if err := set(c, tw.Builder(id)); err != nil {
			return err
		}
		c.Return(c.Arg(0))
		return nil
	}
}

func tweenFlag(method string, set func(tween.Builder) tween.Builder) func(*goscript.Call) error {
	return tweenOption(method, func(_ *goscript.Call, b tween.Builder) error {
		set(b)
		return nil
	})
}

// tweenOnDone sets a script function as the tween's OnDone. It runs after
// the tween system's pools, as an outermost script call with a context of
// the scene that started the tween; an error goes to Config.OnError. The
// closure that holds it allocates once, here.
func tweenOnDone(c *goscript.Call, b tween.Builder) error {
	f, ok := c.Arg(1).AsFunc()
	if !ok {
		return fmt.Errorf("Tween.OnDone: argument 1: want a function, got %s", kindName(c.Arg(1)))
	}
	rt := runtimeOf(c.VM())
	ctx, err := rt.context("Tween.OnDone")
	if err != nil {
		return err
	}
	scene := ctx.Scene
	b.OnDone(func() { rt.callback(scene, f) })
	return nil
}

// callback calls f from Go code that runs outside a script call (a tween's
// OnDone), with a context of scene at the engine's current tick. Inside a
// script call (tween.Complete from a script) it is a nested call.
func (rt *Runtime) callback(scene *game.Scene, f *goscript.Func) {
	ctx := rt.ctx
	if ctx == nil {
		e := rt.engine
		clock := e.Time()
		rt.cbCtx = game.Context{
			World:    rt.world,
			Commands: system.CommandsOf(rt.world),
			Engine:   e,
			Scene:    scene,
			Time: game.Time{
				Delta:    clock.Delta,
				Dt:       float32(clock.Delta.Seconds()),
				Unscaled: clock.Unscaled,
				Tick:     e.Tick(),
			},
		}
		ctx = &rt.cbCtx
	}
	_ = rt.call(ctx, f)
}

// tweensOf returns the Tweens of the call's runtime.
func tweensOf(c *goscript.Call, fn string) (*tween.Tweens, error) {
	rt := runtimeOf(c.VM())
	if rt == nil {
		return nil, fmt.Errorf("%s: %w", fn, errNotInstalled)
	}
	return rt.engine.Tweens(), nil
}

// tweenArg returns argument i as a tween's ID.
func tweenArg(c *goscript.Call, fn string, i int) (tween.ID, error) {
	bits, ok := tweenType.Bits(c.Arg(i))
	if !ok {
		return tween.ID{}, fmt.Errorf("%s: argument %d: want Tween, got %s", fn, i+1, kindName(c.Arg(i)))
	}
	return tween.IDFromUint64(bits), nil
}

// addTween registers the tween namespace: To, From, the control functions
// and the ease constants.
func (rt *Runtime) addTween(env *goscript.Env) {
	env.Type(tweenType)
	env.Type(easeType)
	env.FieldType(tweenFieldType)
	for e := tween.Linear; e.String() != "invalid"; e++ {
		env.Global("tween."+e.String(), easeType.Make(uint64(e)))
	}
	env.Func("tween.To", rt.tweenStartFunc("tween.To", false))
	env.Func("tween.From", rt.tweenStartFunc("tween.From", true))
	control := func(fn string, do func(tw *tween.Tweens, id tween.ID)) {
		env.Func(fn, func(c *goscript.Call) error {
			id, err := tweenArg(c, fn, 0)
			if err != nil {
				return err
			}
			tw, err := tweensOf(c, fn)
			if err != nil {
				return err
			}
			do(tw, id)
			return nil
		})
	}
	control("tween.Kill", (*tween.Tweens).Kill)
	control("tween.Complete", (*tween.Tweens).Complete)
	control("tween.Pause", func(tw *tween.Tweens, id tween.ID) { tw.Pause(id, true) })
	control("tween.Resume", func(tw *tween.Tweens, id tween.ID) { tw.Pause(id, false) })
	env.Func("tween.KillEntity", func(c *goscript.Call) error {
		e, ok := entityOf(rt.entityType, c.Arg(0))
		if !ok {
			return fmt.Errorf("tween.KillEntity: argument 1: want Entity, got %s", kindName(c.Arg(0)))
		}
		rt.engine.Tweens().KillEntity(e)
		return nil
	})
	env.Func("tween.Sequence", func(c *goscript.Call) error {
		tw := rt.engine.Tweens()
		var first, prev tween.ID
		for i := range c.Args() {
			id, err := tweenArg(c, "tween.Sequence", i)
			if err != nil {
				return err
			}
			if i == 0 {
				first = id
			} else {
				tw.Builder(prev).Then(id)
			}
			prev = id
		}
		c.Return(tweenValue(first))
		return nil
	})
}

// tweenStartFunc is tween.To (from false) or tween.From (from true):
// fn(e, field, value, seconds).
func (rt *Runtime) tweenStartFunc(fn string, from bool) func(*goscript.Call) error {
	return func(c *goscript.Call) error {
		e, ok := entityOf(rt.entityType, c.Arg(0))
		if !ok {
			return fmt.Errorf("%s: argument 1: want Entity, got %s", fn, kindName(c.Arg(0)))
		}
		f, ok := goscript.HostPointer[tweenField](tweenFieldType, c.Arg(1))
		if !ok {
			return fmt.Errorf("%s: argument 2: want a component field such as comp.Transform.Pos, got %s", fn, kindName(c.Arg(1)))
		}
		seconds, err := c.Float(3)
		if err != nil {
			return err
		}
		start, err := f.starter()
		if err != nil {
			return fmt.Errorf("%s: %w", fn, err)
		}
		if !rt.world.IsAlive(e) && !rt.world.IsReserved(e) {
			return fmt.Errorf("%s: %w", fn, deadEntity(rt.world, e))
		}
		b, err := start(rt.engine.Tweens(), e, c.Arg(2), float32(seconds), from)
		if err != nil {
			return fmt.Errorf("%s: %w", fn, err)
		}
		c.Return(tweenValue(b.ID()))
		return nil
	}
}
