package scriptgame

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/script"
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

func stringField[T any](ptr func(*T) *string) field[T] {
	return field[T]{
		get: func(p *T) goscript.Value { return goscript.String(*ptr(p)) },
		set: func(p *T, v goscript.Value) error {
			s, ok := v.AsString()
			if !ok {
				return fmt.Errorf("want a string, got %s", v.Kind())
			}
			*ptr(p) = s
			return nil
		},
	}
}

// secondsField is a time.Duration field that scripts give in seconds, as
// everywhere else in goscript.
func secondsField[T any](ptr func(*T) *time.Duration) field[T] {
	return field[T]{
		get: func(p *T) goscript.Value { return goscript.Float(ptr(p).Seconds()) },
		set: func(p *T, v goscript.Value) error {
			f, ok := v.Number()
			if !ok {
				return fmt.Errorf("want seconds (a number), got %s", v.Kind())
			}
			*ptr(p) = time.Duration(f * float64(time.Second))
			return nil
		},
	}
}

// layerField is an int16 render layer.
func layerField[T any](ptr func(*T) *int16) field[T] {
	return field[T]{
		get: func(p *T) goscript.Value { return goscript.Int(int64(*ptr(p))) },
		set: func(p *T, v goscript.Value) error {
			n, err := layerValue(v)
			*ptr(p) = n
			return err
		},
	}
}

// layerValue reads a render layer, an int16.
func layerValue(v goscript.Value) (int16, error) {
	n, ok := v.AsInt()
	if !ok || n < math.MinInt16 || n > math.MaxInt16 {
		return 0, fmt.Errorf("want a layer, an int from %d to %d, got %s", math.MinInt16, math.MaxInt16, v)
	}
	return int16(n), nil
}

func colorField[T any](ptr func(*T) *gfx.Color) field[T] {
	return field[T]{
		get: func(p *T) goscript.Value { return script.ColorValue(*ptr(p)) },
		set: func(p *T, v goscript.Value) error {
			c, ok := script.AsColor(v)
			if !ok {
				return fmt.Errorf("want a Color (rgb or rgba), got %s", v.Kind())
			}
			*ptr(p) = c
			return nil
		},
	}
}

// paramsField is the "Params" vec4 uniform of a shader, a list of up to
// four numbers (missing ones are 0): list{0.6} or list{1, 0.5, 0, 0}.
func paramsField[T any](ptr func(*T) *[4]float32) field[T] {
	return field[T]{
		get: func(p *T) goscript.Value {
			ps := ptr(p)
			l := goscript.NewList()
			for _, f := range ps {
				l.Append(goscript.Float(float64(f)))
			}
			return l.Value()
		},
		set: func(p *T, v goscript.Value) error {
			l, ok := v.AsList()
			if !ok {
				return fmt.Errorf("want a list of up to 4 numbers, got %s", v.Kind())
			}
			if l.Len() > 4 {
				return fmt.Errorf("has %d numbers, the most is 4", l.Len())
			}
			var ps [4]float32
			for i, x := range l.All() {
				f, ok := x.Number()
				if !ok {
					return fmt.Errorf("entry %d: want a number, got %s", i, x.Kind())
				}
				ps[i] = float32(f)
			}
			*ptr(p) = ps
			return nil
		},
	}
}

// nestedField is a field that holds another config literal type t, copied
// in and out by value like the Go struct field.
func nestedField[T, N any](t *goscript.Type, ptr func(*T) *N) field[T] {
	return field[T]{
		get: func(p *T) goscript.Value {
			cp := *ptr(p)
			return goscript.HostValue(t, &cp)
		},
		set: func(p *T, v goscript.Value) error {
			n, ok := goscript.HostPointer[N](t, v)
			if !ok {
				return fmt.Errorf("want %s, got %s", t.Name, v.Kind())
			}
			*ptr(p) = *n
			return nil
		},
	}
}
