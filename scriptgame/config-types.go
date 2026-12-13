package scriptgame

import (
	"errors"
	"fmt"

	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/script"
	"github.com/weakpixel/engine/xmath"
)

// field reads and writes one field of the Go struct T behind a config
// literal such as engine.PhysicsConfig{...}.
type field[T any] struct {
	get func(*T) goscript.Value
	set func(*T, goscript.Value) error
}

// newConfigType returns the host type of a config struct: a heap value
// wrapping a *T, made by a composite literal (omitted fields keep T's zero
// value, which the engine reads as its default), whose fields scripts read
// and write. name is the type's name, "engine.PhysicsConfig".
func newConfigType[T any](name string, fields map[string]field[T]) *goscript.Type {
	t := &goscript.Type{Name: name, Fields: map[string]goscript.Field{}}
	for fname, f := range fields {
		t.Fields[fname] = goscript.Field{
			Get: func(_ *goscript.VM, v goscript.Value) (goscript.Value, error) {
				p, ok := goscript.HostPointer[T](t, v)
				if !ok {
					return goscript.Value{}, errors.New(name + ": not a " + name)
				}
				return f.get(p), nil
			},
			Set: func(_ *goscript.VM, v, x goscript.Value) (goscript.Value, error) {
				p, ok := goscript.HostPointer[T](t, v)
				if !ok {
					return v, errors.New(name + ": not a " + name)
				}
				if err := f.set(p, x); err != nil {
					return v, fmt.Errorf("%s.%s: %w", name, fname, err)
				}
				return v, nil
			},
		}
	}
	t.New = func(c *goscript.Call) error {
		p := new(T)
		args := c.Args()
		for i := 0; i+1 < len(args); i += 2 {
			fname, _ := c.String(i)
			if err := fields[fname].set(p, args[i+1]); err != nil {
				return fmt.Errorf("%s.%s: %w", name, fname, err)
			}
		}
		c.Return(goscript.HostValue(t, p))
		return nil
	}
	return t
}

// configArg returns the *T of argument i of c, or a zero T when the call has
// no such argument, so engine.Physics() takes the defaults.
func configArg[T any](c *goscript.Call, t *goscript.Type, i int) (*T, error) {
	if i >= len(c.Args()) {
		return new(T), nil
	}
	p, ok := goscript.HostPointer[T](t, c.Arg(i))
	if !ok {
		return nil, fmt.Errorf("argument %d: want %s, got %s", i+1, t.Name, c.Arg(i).Kind())
	}
	return p, nil
}

// intField and the functions after it make the field accessors of the
// config types.
func intField[T any](ptr func(*T) *int) field[T] {
	return field[T]{
		get: func(p *T) goscript.Value { return goscript.Int(int64(*ptr(p))) },
		set: func(p *T, v goscript.Value) error {
			n, ok := v.AsInt()
			if !ok {
				return fmt.Errorf("want an int, got %s", v.Kind())
			}
			*ptr(p) = int(n)
			return nil
		},
	}
}

func float32Field[T any](ptr func(*T) *float32) field[T] {
	return field[T]{
		get: func(p *T) goscript.Value { return goscript.Float(float64(*ptr(p))) },
		set: func(p *T, v goscript.Value) error {
			f, ok := v.Number()
			if !ok {
				return fmt.Errorf("want a number, got %s", v.Kind())
			}
			*ptr(p) = float32(f)
			return nil
		},
	}
}

func boolField[T any](ptr func(*T) *bool) field[T] {
	return field[T]{
		get: func(p *T) goscript.Value { return goscript.Bool(*ptr(p)) },
		set: func(p *T, v goscript.Value) error {
			b, ok := v.AsBool()
			if !ok {
				return fmt.Errorf("want a bool, got %s", v.Kind())
			}
			*ptr(p) = b
			return nil
		},
	}
}

func vec2Field[T any](ptr func(*T) *xmath.Vec2) field[T] {
	return field[T]{
		get: func(p *T) goscript.Value { return script.Vec2Value(*ptr(p)) },
		set: func(p *T, v goscript.Value) error {
			vec, ok := script.AsVec2(v)
			if !ok {
				return fmt.Errorf("want a Vec2, got %s", v.Kind())
			}
			*ptr(p) = vec
			return nil
		},
	}
}
