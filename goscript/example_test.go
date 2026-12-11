package goscript_test

import (
	"errors"
	"fmt"
	"math"
	"os"

	"github.com/weakpixel/engine/goscript"
)

// point is an inline host type: two float32 packed into the 64 bits of a
// Value, so making and adding points never allocates.
var point = &goscript.Type{Name: "Point", Inline: true}

func makePoint(x, y float32) goscript.Value {
	return point.Make(uint64(math.Float32bits(x)) | uint64(math.Float32bits(y))<<32)
}

func pointXY(v goscript.Value) (x, y float32) {
	bits, _ := point.Bits(v)
	return math.Float32frombits(uint32(bits)), math.Float32frombits(uint32(bits >> 32))
}

func init() {
	point.Fields = map[string]goscript.Field{
		"X": {Get: func(_ *goscript.VM, v goscript.Value) (goscript.Value, error) {
			x, _ := pointXY(v)
			return goscript.Float(float64(x)), nil
		}},
	}
	point.Binary = func(op goscript.Op, a, b goscript.Value) (goscript.Value, error) {
		if _, ok := point.Bits(b); !ok || op != goscript.OpAdd {
			return goscript.Value{}, fmt.Errorf("operator %s not defined on Point and %s", op, b.Kind())
		}
		ax, ay := pointXY(a)
		bx, by := pointXY(b)
		return makePoint(ax+bx, ay+by), nil
	}
	point.String = func(v goscript.Value) string {
		x, y := pointXY(v)
		return fmt.Sprintf("Point(%g, %g)", x, y)
	}
}

// A host registers functions and types in an Env, compiles a script
// against it and calls the script's functions.
func Example() {
	env := goscript.NewEnv()
	env.Type(point)
	env.Func("geo.Pt", func(c *goscript.Call) error {
		x, err := c.Float(0)
		if err != nil {
			return err
		}
		y, err := c.Float(1)
		if err != nil {
			return err
		}
		c.Return(makePoint(float32(x), float32(y)))
		return nil
	})
	env.Func("log", func(c *goscript.Call) error {
		if len(c.Args()) == 0 {
			return errors.New("log needs an argument")
		}
		fmt.Println("log:", c.Arg(0))
		return nil
	})

	src := `package body

type Body struct { Pos, Vel Point }

func step(b *Body) { b.Pos = b.Pos + b.Vel }

func run(n) {
	b := &Body{Pos: geo.Pt(0, 0), Vel: geo.Pt(1, 2)}
	for range n {
		step(b)
	}
	log(b.Pos)
	return b.Pos.X
}
`
	prog, err := goscript.Compile("body.gs", []byte(src), env)
	if err != nil {
		fmt.Println(err)
		return
	}
	m, err := goscript.New(goscript.Options{Output: os.Stdout, Budget: 1_000_000}).Load(prog)
	if err != nil {
		fmt.Println(err)
		return
	}
	results := make([]goscript.Value, 1)
	if _, err := m.Func("run").Call([]goscript.Value{goscript.Int(3)}, results); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(results[0])
	// Output:
	// log: Point(3, 6)
	// 3
}
