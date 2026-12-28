package bind

import (
	"fmt"
	"reflect"
	"unsafe"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/xmath"
)

// Host is what the glue needs from the script runtime that runs the call;
// the VM's host (goscript.VM.SetHost) implements it. Its methods must not
// allocate unless they say so.
type Host interface {
	// Context returns the game context of the running script call, or an
	// error naming fn when no script call runs.
	Context(fn string) (*game.Context, error)
	// Entity returns the entity v holds and true when v is an Entity.
	Entity(v goscript.Value) (ecs.Entity, bool)
	// EntityValue returns e as a script value; the zero Entity is nil.
	EntityValue(e ecs.Entity) goscript.Value
	// Vec2 returns the vector v holds and true when v is a Vec2.
	Vec2(v goscript.Value) (xmath.Vec2, bool)
	// Vec2Value returns v as a script value.
	Vec2Value(v xmath.Vec2) goscript.Value
	// Color returns the color v holds and true when v is a Color.
	Color(v goscript.Value) (gfx.Color, bool)
	// ColorValue returns c as a script value.
	ColorValue(c gfx.Color) goscript.Value
	// Asset returns the asset of handle type h that v names: a handle of
	// that type, nil (the zero Ref) or a key, which the runtime loads on
	// first use and then finds again without allocating.
	Asset(h reflect.Type, v goscript.Value) (asset.Ref, error)
	// AssetValue returns r as a script value of handle type h.
	AssetValue(h reflect.Type, r asset.Ref) goscript.Value
	// Struct returns the address of the Go struct of type t that v refers
	// to: a literal or a reference made in the running call.
	Struct(t reflect.Type, v goscript.Value) (unsafe.Pointer, error)
	// StructValue returns a script value holding a copy of the struct of
	// type t at p. It allocates the copy.
	StructValue(t reflect.Type, p unsafe.Pointer) goscript.Value
	// Component returns a copy of the component value v refers to, boxed
	// as the Go value, for ecs.World.SetComp and prefab overrides. It
	// allocates.
	Component(v goscript.Value) (any, error)
}

// Args is one call of a glue function: the call, the host and the script
// name for messages. Get it from [Begin]; it lives on the glue's stack.
type Args struct {
	c    *goscript.Call
	h    Host
	name string
}

// Begin checks the argument count of a call of the function name, n
// arguments or at least n when variadic, and returns its Args.
func Begin(c *goscript.Call, name string, n int, variadic bool) (Args, error) {
	h, ok := c.VM().Host().(Host)
	if !ok {
		return Args{}, fmt.Errorf("%s: the VM has no script runtime", name)
	}
	got := len(c.Args())
	switch {
	case variadic && got < n:
		return Args{}, fmt.Errorf("%s: want at least %d arguments, got %d", name, n, got)
	case !variadic && got != n:
		return Args{}, fmt.Errorf("%s: want %d arguments, got %d", name, n, got)
	}
	return Args{c: c, h: h, name: name}, nil
}

// Context returns the game context of the running script call.
func (a *Args) Context() (*game.Context, error) { return a.h.Context(a.name) }

// Err wraps err, an error the Go function returned, with the function's
// name.
func (a *Args) Err(err error) error { return fmt.Errorf("%s: %w", a.name, err) }

func (a *Args) wrong(i int, want string) error {
	return fmt.Errorf("%s: argument %d: want %s, got %s", a.name, i+1, want, kindName(a.c.Arg(i)))
}

// kindName names the type of v for messages: a host type's name, else
// the kind.
func kindName(v goscript.Value) string {
	if t, ok := goscript.HostTypeOf(v); ok {
		return t.Name
	}
	return v.Kind().String()
}

// Int returns argument i as an int.
func (a *Args) Int(i int) (int64, error) {
	if n, ok := a.c.Arg(i).AsInt(); ok {
		return n, nil
	}
	return 0, a.wrong(i, "int")
}

// Float returns argument i as a float; an int converts.
func (a *Args) Float(i int) (float64, error) {
	if f, ok := a.c.Arg(i).Number(); ok {
		return f, nil
	}
	return 0, a.wrong(i, "float")
}

// Bool returns argument i as a bool.
func (a *Args) Bool(i int) (bool, error) {
	if b, ok := a.c.Arg(i).AsBool(); ok {
		return b, nil
	}
	return false, a.wrong(i, "bool")
}

// String returns argument i as a string.
func (a *Args) String(i int) (string, error) {
	if s, ok := a.c.Arg(i).AsString(); ok {
		return s, nil
	}
	return "", a.wrong(i, "string")
}

// Vec2 returns argument i as a vector.
func (a *Args) Vec2(i int) (xmath.Vec2, error) {
	if v, ok := a.h.Vec2(a.c.Arg(i)); ok {
		return v, nil
	}
	return xmath.Vec2{}, a.wrong(i, "Vec2")
}

// Color returns argument i as a color.
func (a *Args) Color(i int) (gfx.Color, error) {
	if c, ok := a.h.Color(a.c.Arg(i)); ok {
		return c, nil
	}
	return 0, a.wrong(i, "Color")
}

// Entity returns argument i as an entity; nil is the zero Entity.
func (a *Args) Entity(i int) (ecs.Entity, error) {
	v := a.c.Arg(i)
	if v.IsNil() {
		return ecs.Entity{}, nil
	}
	if e, ok := a.h.Entity(v); ok {
		return e, nil
	}
	return ecs.Entity{}, a.wrong(i, "Entity")
}

// Components returns the arguments from i on as boxed component values,
// for a variadic ...any parameter. It allocates the slice and the boxes.
func (a *Args) Components(i int) ([]any, error) {
	args := a.c.Args()
	if i >= len(args) {
		return nil, nil
	}
	out := make([]any, len(args)-i)
	for j := range out {
		v, err := a.h.Component(args[i+j])
		if err != nil {
			return nil, fmt.Errorf("%s: argument %d: %w", a.name, i+j+1, err)
		}
		out[j] = v
	}
	return out, nil
}

// Handle returns argument i as an asset handle of type H: a handle, nil or
// a key (see [Host.Asset]).
func Handle[H any](a *Args, i int) (H, error) {
	var h H
	r, err := a.h.Asset(reflect.TypeFor[H](), a.c.Arg(i))
	if err != nil {
		return h, fmt.Errorf("%s: argument %d: %w", a.name, i+1, err)
	}
	*refOf(&h) = r
	return h, nil
}

// Struct returns argument i as a copy of a Go struct of type T.
func Struct[T any](a *Args, i int) (T, error) {
	p, err := a.h.Struct(reflect.TypeFor[T](), a.c.Arg(i))
	if err != nil {
		var zero T
		return zero, fmt.Errorf("%s: argument %d: %w", a.name, i+1, err)
	}
	return *(*T)(p), nil
}

// The result conversions.

// IntValue returns n as a script value.
func IntValue[T ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr](n T) goscript.Value {
	return goscript.Int(int64(n))
}

// FloatValue returns f as a script value.
func FloatValue[T ~float32 | ~float64](f T) goscript.Value { return goscript.Float(float64(f)) }

// Vec2Value returns v as a script value.
func (a *Args) Vec2Value(v xmath.Vec2) goscript.Value { return a.h.Vec2Value(v) }

// ColorValue returns c as a script value.
func (a *Args) ColorValue(c gfx.Color) goscript.Value { return a.h.ColorValue(c) }

// EntityValue returns e as a script value; the zero Entity is nil.
func (a *Args) EntityValue(e ecs.Entity) goscript.Value { return a.h.EntityValue(e) }

// HandleValue returns h as a script value; the zero handle is nil.
func HandleValue[H any](a *Args, h H) goscript.Value {
	return a.h.AssetValue(reflect.TypeFor[H](), *refOf(&h))
}

// StructValue returns a script value holding a copy of v. It allocates.
func StructValue[T any](a *Args, v T) goscript.Value {
	return a.h.StructValue(reflect.TypeFor[T](), unsafe.Pointer(&v))
}

// Return sets the results of the call.
func (a *Args) Return(results ...goscript.Value) { a.c.Return(results...) }

// refOf returns the asset.Ref inside the handle at h. Every handle type is
// struct{ asset.Ref } (the generator checks it), so the Ref is the
// handle's only memory; reading it this way needs no reflection.
func refOf[H any](h *H) *asset.Ref {
	if unsafe.Sizeof(*h) != unsafe.Sizeof(asset.Ref{}) {
		panic(fmt.Sprintf("bind: %T is not an asset handle", *h))
	}
	return (*asset.Ref)(unsafe.Pointer(h))
}
