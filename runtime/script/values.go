package script

import (
	"errors"
	"fmt"
	"math"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/xmath"
)

// The engine's value types. Vec2 and Color are inline (the whole value is
// in the 64 bits of a goscript.Value), so making and computing with them
// allocates nothing. The types are process-wide: their hooks hold no state.
var (
	// Vec2Type is xmath.Vec2 in scripts: two float32, written vec2(x, y) or
	// Vec2{X: x, Y: y}, with + and - between vectors, * and / by a number,
	// unary -, the fields X and Y and the methods of vec2Methods.
	Vec2Type = &goscript.Type{Name: "Vec2", Inline: true, ZeroValue: true}
	// ColorType is gfx.Color in scripts: rgba(r, g, b, a) with 0..255
	// channels, the int fields R, G, B and A, printed as "#rrggbbaa".
	ColorType = &goscript.Type{Name: "Color", Inline: true, ZeroValue: true}
)

// Vec2Value returns v as a script value. A coordinate of -0 becomes 0:
// inline values compare by their bits, in == and as dict keys, and -0 has
// other bits than the 0 it equals in Go.
func Vec2Value(v xmath.Vec2) goscript.Value {
	// Not a no-op: -0 + 0 is +0, and every other float stays as it is.
	v.X += 0
	v.Y += 0
	return Vec2Type.Make(uint64(math.Float32bits(v.X)) | uint64(math.Float32bits(v.Y))<<32)
}

// AsVec2 returns the vector v holds and true when v is a Vec2.
func AsVec2(v goscript.Value) (xmath.Vec2, bool) {
	bits, ok := Vec2Type.Bits(v)
	return xmath.Vec2{X: math.Float32frombits(uint32(bits)), Y: math.Float32frombits(uint32(bits >> 32))}, ok
}

// AsControl returns what v means as the value of an input action that is held
// from code: true or false, a number, or a Vec2 for a stick, each from -1 to 1.
func AsControl(v goscript.Value) (x, y float32, err error) {
	if b, ok := v.AsBool(); ok {
		if b {
			x = 1
		}
	} else if n, ok := v.Number(); ok {
		x = float32(n)
	} else if d, ok := AsVec2(v); ok {
		x, y = d.X, d.Y
	} else {
		return 0, 0, fmt.Errorf("the value is %s, not true, false, a number or a Vec2", v)
	}
	if !(x >= -1 && x <= 1 && y >= -1 && y <= 1) { // also for NaN
		return 0, 0, fmt.Errorf("the value %s is not in -1 to 1", v)
	}
	return x, y, nil
}

// ColorValue returns c as a script value.
func ColorValue(c gfx.Color) goscript.Value { return ColorType.Make(uint64(c)) }

// AsColor returns the color v holds and true when v is a Color.
func AsColor(v goscript.Value) (gfx.Color, bool) {
	bits, ok := ColorType.Bits(v)
	return gfx.Color(bits), ok
}

// entityValue packs e into the 64 bits of an inline value.
func entityValue(t *goscript.Type, e ecs.Entity) goscript.Value {
	return t.Make(uint64(e.ID) | uint64(e.Generation)<<32)
}

func entityOf(t *goscript.Type, v goscript.Value) (ecs.Entity, bool) {
	bits, ok := t.Bits(v)
	return ecs.Entity{ID: ecs.EntityID(uint32(bits)), Generation: uint32(bits >> 32)}, ok
}

func init() {
	initVec2()
	initColor()
	initRect()
}

func vecField(get func(xmath.Vec2) float32, set func(*xmath.Vec2, float32)) goscript.Field {
	return goscript.Field{
		Type: goscript.ValueType{Kind: goscript.KindFloat},
		Get: func(_ *goscript.VM, v goscript.Value) (goscript.Value, error) {
			vec, _ := AsVec2(v)
			return goscript.Float(float64(get(vec))), nil
		},
		Set: func(_ *goscript.VM, v, x goscript.Value) (goscript.Value, error) {
			f, ok := x.Number()
			if !ok {
				return v, fmt.Errorf("cannot use %s as a Vec2 coordinate", x.Kind())
			}
			vec, _ := AsVec2(v)
			set(&vec, float32(f))
			return Vec2Value(vec), nil
		},
	}
}

func initVec2() {
	Vec2Type.Fields = map[string]goscript.Field{
		"X": vecField(func(v xmath.Vec2) float32 { return v.X }, func(v *xmath.Vec2, f float32) { v.X = f }),
		"Y": vecField(func(v xmath.Vec2) float32 { return v.Y }, func(v *xmath.Vec2, f float32) { v.Y = f }),
	}
	setMethods(Vec2Type, vec2Methods)
	Vec2Type.Binary = vec2Binary
	Vec2Type.String = func(v goscript.Value) string {
		vec, _ := AsVec2(v)
		return fmt.Sprintf("Vec2(%g, %g)", vec.X, vec.Y)
	}
	Vec2Type.New = func(c *goscript.Call) error {
		var v xmath.Vec2
		args := c.Args()
		for i := 0; i+1 < len(args); i += 2 {
			name, _ := c.String(i)
			f, err := c.Float(i + 1)
			if err != nil {
				return err
			}
			if name == "X" {
				v.X = float32(f)
			} else {
				v.Y = float32(f)
			}
		}
		c.Return(Vec2Value(v))
		return nil
	}
}

func vec2Binary(op goscript.Op, a, b goscript.Value) (goscript.Value, error) {
	av, aok := AsVec2(a)
	if op == goscript.OpNeg {
		return Vec2Value(av.Neg()), nil
	}
	bv, bok := AsVec2(b)
	switch {
	case aok && bok:
		switch op {
		case goscript.OpAdd:
			return Vec2Value(av.Add(bv)), nil
		case goscript.OpSub:
			return Vec2Value(av.Sub(bv)), nil
		}
	case aok:
		if f, ok := b.Number(); ok {
			switch op {
			case goscript.OpMul:
				return Vec2Value(av.Mul(float32(f))), nil
			case goscript.OpDiv:
				return Vec2Value(av.Div(float32(f))), nil
			}
		}
	case bok:
		if f, ok := a.Number(); ok && op == goscript.OpMul {
			return Vec2Value(bv.Mul(float32(f))), nil
		}
	}
	return goscript.Value{}, fmt.Errorf("operator %s not defined on %s and %s", op, kindName(a), kindName(b))
}

// kindName names a value's type for messages.
func kindName(v goscript.Value) string {
	if t, ok := goscript.HostTypeOf(v); ok {
		return t.Name
	}
	return v.Kind().String()
}

func colorField(shift uint) goscript.Field {
	return goscript.Field{
		Type: goscript.ValueType{Kind: goscript.KindInt},
		Get: func(_ *goscript.VM, v goscript.Value) (goscript.Value, error) {
			c, _ := AsColor(v)
			return goscript.Int(int64(c >> shift & 0xff)), nil
		},
		Set: func(_ *goscript.VM, v, x goscript.Value) (goscript.Value, error) {
			n, ok := x.AsInt()
			if !ok || n < 0 || n > 255 {
				return v, errors.New("a color channel needs an int from 0 to 255")
			}
			c, _ := AsColor(v)
			c = c&^(0xff<<shift) | gfx.Color(n)<<shift
			return ColorValue(c), nil
		},
	}
}

func initColor() {
	ColorType.Fields = map[string]goscript.Field{
		"R": colorField(24), "G": colorField(16), "B": colorField(8), "A": colorField(0),
	}
	ColorType.String = func(v goscript.Value) string {
		c, _ := AsColor(v)
		return fmt.Sprintf("#%08x", uint32(c))
	}
}

// channel returns argument i of c as a color channel.
func channel(c *goscript.Call, i int) (uint8, error) {
	n, err := c.Int(i)
	if err != nil {
		return 0, err
	}
	if n < 0 || n > 255 {
		return 0, fmt.Errorf("rgba: argument %d: channel %d is not in 0..255", i+1, n)
	}
	return uint8(n), nil
}

// addValueFuncs registers the constructors vec2 and rgba.
func addValueFuncs(env *goscript.Env) {
	env.Type(Vec2Type)
	env.Type(ColorType)
	addHandleTypes(env)
	vec2 := goscript.HostValueType(Vec2Type)
	number := goscript.ValueType{Kind: goscript.KindFloat}
	env.TypedFunc("vec2", goscript.Signature{Params: []goscript.ValueType{number, number}, Results: []goscript.ValueType{vec2}}, func(c *goscript.Call) error {
		x, err := c.Float(0)
		if err != nil {
			return err
		}
		y, err := c.Float(1)
		if err != nil {
			return err
		}
		c.Return(Vec2Value(xmath.V(float32(x), float32(y))))
		return nil
	})
	color := goscript.HostValueType(ColorType)
	byteParam := goscript.ValueType{Kind: goscript.KindInt}
	env.TypedFunc("rgba", goscript.Signature{Params: []goscript.ValueType{byteParam, byteParam, byteParam, byteParam}, Results: []goscript.ValueType{color}}, func(c *goscript.Call) error {
		var ch [4]uint8
		for i := range ch {
			n, err := channel(c, i)
			if err != nil {
				return err
			}
			ch[i] = n
		}
		c.Return(ColorValue(gfx.RGBA(ch[0], ch[1], ch[2], ch[3])))
		return nil
	})
}
