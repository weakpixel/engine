package script

import (
	"fmt"
	"reflect"
	"unsafe"

	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/xmath"
)

// valueMethod is one method of a value type: its hook and its signature for
// the compiler's checks.
type valueMethod struct {
	sig  goscript.Signature
	call func(name string, c *goscript.Call) error
}

// setMethods gives t the methods, before t is registered. Errors name a
// method Type.Name.
func setMethods(t *goscript.Type, methods map[string]valueMethod) {
	t.Methods = map[string]func(*goscript.Call) error{}
	t.MethodTypes = map[string]goscript.Signature{}
	for name, m := range methods {
		full := t.Name + "." + name
		t.Methods[name] = func(c *goscript.Call) error {
			if got, want := len(c.Args())-1, len(m.sig.Params); got != want {
				return fmt.Errorf("%s takes %d arguments, got %d", full, want, got)
			}
			return m.call(full, c)
		}
		t.MethodTypes[name] = m.sig
	}
}

// valueKind converts between the script values of one type and the Go type
// T, so a method is a plain Go function with its kinds next to it.
type valueKind[T any] struct {
	typ goscript.ValueType
	// from returns the T that v holds. It fails for a value of another type
	// and for a stale reference.
	from func(vm *goscript.VM, v goscript.Value) (T, error)
	to   func(T) goscript.Value
}

func wantKind(want string, v goscript.Value) error {
	return fmt.Errorf("want %s, got %s", want, kindName(v))
}

var (
	floatKind = valueKind[float32]{
		typ: goscript.ValueType{Kind: goscript.KindFloat},
		from: func(_ *goscript.VM, v goscript.Value) (float32, error) {
			f, ok := v.Number()
			if !ok {
				return 0, wantKind("float", v)
			}
			return float32(f), nil
		},
		to: func(f float32) goscript.Value { return goscript.Float(float64(f)) },
	}
	// boolKind is a result only: no method takes a bool.
	boolKind = valueKind[bool]{typ: goscript.ValueType{Kind: goscript.KindBool}, to: goscript.Bool}
	vec2Kind = valueKind[xmath.Vec2]{
		typ: goscript.HostValueType(Vec2Type),
		from: func(_ *goscript.VM, v goscript.Value) (xmath.Vec2, error) {
			vec, ok := AsVec2(v)
			if !ok {
				return vec, wantKind("Vec2", v)
			}
			return vec, nil
		},
		to: Vec2Value,
	}
	rectKind = valueKind[xmath.Rect]{
		typ: goscript.HostValueType(rectStruct.t),
		from: func(vm *goscript.VM, v goscript.Value) (xmath.Rect, error) {
			if _, _, ok := rectStruct.t.Deref(v); !ok {
				return xmath.Rect{}, wantKind("Rect", v)
			}
			p, _, err := rectStruct.ptr(vm, v)
			if err != nil {
				return xmath.Rect{}, err
			}
			return *(*xmath.Rect)(p), nil
		},
		to: func(r xmath.Rect) goscript.Value { return rectStruct.ref(unsafe.Pointer(&r), 0) },
	}
)

// rectStruct is xmath.Rect in scripts, the type Rect: a struct type that
// scripts can name, unlike the other structs nested in components. Its
// values are references like those of any struct, because its 16 bytes do
// not fit into a goscript.Value.
var rectStruct = structTypeOf(reflect.TypeFor[xmath.Rect](), "Rect")

func initRect() {
	rectStruct.t.ZeroValue = true
	setMethods(rectStruct.t, rectMethods)
}

// The method tables. A method is added by hand, so scripts get only what
// they need; the Go method does the work.
var (
	vec2Methods = map[string]valueMethod{
		"Len":      method0(vec2Kind, floatKind, xmath.Vec2.Len),
		"LenSq":    method0(vec2Kind, floatKind, xmath.Vec2.LenSq),
		"Norm":     method0(vec2Kind, vec2Kind, xmath.Vec2.Norm),
		"Angle":    method0(vec2Kind, floatKind, xmath.Vec2.Angle),
		"Perp":     method0(vec2Kind, vec2Kind, xmath.Vec2.Perp),
		"Abs":      method0(vec2Kind, vec2Kind, xmath.Vec2.Abs),
		"Floor":    method0(vec2Kind, vec2Kind, xmath.Vec2.Floor),
		"Round":    method0(vec2Kind, vec2Kind, xmath.Vec2.Round),
		"IsZero":   method0(vec2Kind, boolKind, xmath.Vec2.IsZero),
		"Dot":      method1(vec2Kind, vec2Kind, floatKind, xmath.Vec2.Dot),
		"Dist":     method1(vec2Kind, vec2Kind, floatKind, xmath.Vec2.Dist),
		"DistSq":   method1(vec2Kind, vec2Kind, floatKind, xmath.Vec2.DistSq),
		"AngleTo":  method1(vec2Kind, vec2Kind, floatKind, xmath.Vec2.AngleTo),
		"Rotate":   method1(vec2Kind, floatKind, vec2Kind, xmath.Vec2.Rotate),
		"WithLen":  method1(vec2Kind, floatKind, vec2Kind, xmath.Vec2.WithLen),
		"ClampLen": method1(vec2Kind, floatKind, vec2Kind, xmath.Vec2.ClampLen),
		"Project":  method1(vec2Kind, vec2Kind, vec2Kind, xmath.Vec2.Project),
		"Reflect":  method1(vec2Kind, vec2Kind, vec2Kind, xmath.Vec2.Reflect),
		"Min":      method1(vec2Kind, vec2Kind, vec2Kind, xmath.Vec2.Min),
		"Max":      method1(vec2Kind, vec2Kind, vec2Kind, xmath.Vec2.Max),
		"Snap":     method1(vec2Kind, vec2Kind, vec2Kind, xmath.Vec2.Snap),
		"Approach": method2(vec2Kind, vec2Kind, floatKind, vec2Kind, xmath.Vec2.Approach),
		"Clamp":    method2(vec2Kind, vec2Kind, vec2Kind, vec2Kind, xmath.Vec2.Clamp),
		"Damp":     method3(vec2Kind, vec2Kind, floatKind, floatKind, vec2Kind, xmath.Vec2.Damp),
	}
	rectMethods = map[string]valueMethod{
		"W":            method0(rectKind, floatKind, xmath.Rect.W),
		"H":            method0(rectKind, floatKind, xmath.Rect.H),
		"Size":         method0(rectKind, vec2Kind, xmath.Rect.Size),
		"Center":       method0(rectKind, vec2Kind, xmath.Rect.Center),
		"Empty":        method0(rectKind, boolKind, xmath.Rect.Empty),
		"Contains":     method1(rectKind, vec2Kind, boolKind, xmath.Rect.Contains),
		"ContainsRect": method1(rectKind, rectKind, boolKind, xmath.Rect.ContainsRect),
		"Overlaps":     method1(rectKind, rectKind, boolKind, xmath.Rect.Overlaps),
		"Intersect":    method1(rectKind, rectKind, rectKind, xmath.Rect.Intersect),
		"Union":        method1(rectKind, rectKind, rectKind, xmath.Rect.Union),
		"Translate":    method1(rectKind, vec2Kind, rectKind, xmath.Rect.Translate),
		"Grow":         method1(rectKind, floatKind, rectKind, xmath.Rect.Grow),
		"GrowV":        method1(rectKind, vec2Kind, rectKind, xmath.Rect.GrowV),
		"ClampPoint":   method1(rectKind, vec2Kind, vec2Kind, xmath.Rect.ClampPoint),
		"Lerp":         method2(rectKind, rectKind, floatKind, rectKind, xmath.Rect.Lerp),
	}
)

// receiver returns the value a method is called on.
func receiver[R any](k valueKind[R], name string, c *goscript.Call) (R, error) {
	r, err := k.from(c.VM(), c.Arg(0))
	if err != nil {
		return r, fmt.Errorf("%s: %w", name, err)
	}
	return r, nil
}

// argument returns argument i of a method call, from 1.
func argument[A any](k valueKind[A], name string, c *goscript.Call, i int) (A, error) {
	a, err := k.from(c.VM(), c.Arg(i))
	if err != nil {
		return a, fmt.Errorf("%s: argument %d: %w", name, i, err)
	}
	return a, nil
}

func signature(result goscript.ValueType, params ...goscript.ValueType) goscript.Signature {
	return goscript.Signature{Params: params, Results: []goscript.ValueType{result}}
}

// method0 is the method f of R without arguments.
func method0[R, T any](recv valueKind[R], result valueKind[T], f func(R) T) valueMethod {
	return valueMethod{sig: signature(result.typ), call: func(name string, c *goscript.Call) error {
		r, err := receiver(recv, name, c)
		if err != nil {
			return err
		}
		c.Return(result.to(f(r)))
		return nil
	}}
}

// method1 is the method f of R with one argument.
func method1[R, A, T any](recv valueKind[R], arg valueKind[A], result valueKind[T], f func(R, A) T) valueMethod {
	return valueMethod{sig: signature(result.typ, arg.typ), call: func(name string, c *goscript.Call) error {
		r, err := receiver(recv, name, c)
		if err != nil {
			return err
		}
		a, err := argument(arg, name, c, 1)
		if err != nil {
			return err
		}
		c.Return(result.to(f(r, a)))
		return nil
	}}
}

// method2 is the method f of R with two arguments.
func method2[R, A, B, T any](recv valueKind[R], argA valueKind[A], argB valueKind[B], result valueKind[T], f func(R, A, B) T) valueMethod {
	return valueMethod{sig: signature(result.typ, argA.typ, argB.typ), call: func(name string, c *goscript.Call) error {
		r, err := receiver(recv, name, c)
		if err != nil {
			return err
		}
		a, err := argument(argA, name, c, 1)
		if err != nil {
			return err
		}
		b, err := argument(argB, name, c, 2)
		if err != nil {
			return err
		}
		c.Return(result.to(f(r, a, b)))
		return nil
	}}
}

// method3 is the method f of R with three arguments.
func method3[R, A, B, C, T any](recv valueKind[R], argA valueKind[A], argB valueKind[B], argC valueKind[C], result valueKind[T], f func(R, A, B, C) T) valueMethod {
	return valueMethod{sig: signature(result.typ, argA.typ, argB.typ, argC.typ), call: func(name string, c *goscript.Call) error {
		r, err := receiver(recv, name, c)
		if err != nil {
			return err
		}
		a, err := argument(argA, name, c, 1)
		if err != nil {
			return err
		}
		b, err := argument(argB, name, c, 2)
		if err != nil {
			return err
		}
		third, err := argument(argC, name, c, 3)
		if err != nil {
			return err
		}
		c.Return(result.to(f(r, a, b, third)))
		return nil
	}}
}
