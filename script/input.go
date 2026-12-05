package script

import (
	"fmt"
	"math"

	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/xmath"
)

// playerType is input.Player(n) in scripts: an inline value holding the
// player's slot, with the methods of input.State that scripts call by
// action name: p.JustPressed("jump"). The slot anyPlayer is input.Any(),
// the combined state of every player. A method looks the action up by name
// (a map lookup, no allocation) and reads the state; an unknown action, or
// an action of another kind (Axis for a Button), is a script error.
var playerType = &goscript.Type{Name: "Player", Inline: true}

// anyPlayer is the slot of input.Any().
const anyPlayer = math.MaxUint32

func init() {
	playerType.String = func(v goscript.Value) string {
		bits, _ := playerType.Bits(v)
		if bits == anyPlayer {
			return "Player(any)"
		}
		return fmt.Sprintf("Player(%d)", bits)
	}
	button := func(name string, read func(s *input.State, a input.Action) goscript.Value) func(*goscript.Call) error {
		return func(c *goscript.Call) error {
			s, a, err := playerAction(c, name, input.Button)
			if err != nil {
				return err
			}
			c.Return(read(s, a))
			return nil
		}
	}
	playerType.Methods = map[string]func(*goscript.Call) error{
		"Down": button("Down", func(s *input.State, a input.Action) goscript.Value { return goscript.Bool(s.Down(a)) }),
		"JustPressed": button("JustPressed", func(s *input.State, a input.Action) goscript.Value {
			return goscript.Bool(s.JustPressed(a))
		}),
		"JustReleased": button("JustReleased", func(s *input.State, a input.Action) goscript.Value {
			return goscript.Bool(s.JustReleased(a))
		}),
		"HeldTicks": button("HeldTicks", func(s *input.State, a input.Action) goscript.Value {
			return goscript.Int(int64(s.HeldTicks(a)))
		}),
		"Strength": button("Strength", func(s *input.State, a input.Action) goscript.Value {
			return goscript.Float(float64(s.Strength(a)))
		}),
		"PressedWithin": func(c *goscript.Call) error {
			s, a, err := playerAction(c, "PressedWithin", input.Button)
			if err != nil {
				return err
			}
			ticks, err := c.Int(2)
			if err != nil {
				return err
			}
			c.Return(goscript.Bool(s.PressedWithin(a, uint32(max(ticks, 0)))))
			return nil
		},
		"ConsumePress": func(c *goscript.Call) error {
			p, err := playerOf(c, "ConsumePress")
			if err != nil {
				return err
			}
			if p == nil {
				return fmt.Errorf("Player.ConsumePress: input.Any() has no presses to consume: use input.Player(n)")
			}
			a, err := action(c, "ConsumePress", input.Button)
			if err != nil {
				return err
			}
			p.ConsumePress(a)
			return nil
		},
		"Axis": func(c *goscript.Call) error {
			s, a, err := playerAction(c, "Axis", input.Axis)
			if err != nil {
				return err
			}
			c.Return(goscript.Float(float64(s.Axis(a))))
			return nil
		},
		"Vec2": func(c *goscript.Call) error {
			s, a, err := playerAction(c, "Vec2", input.Vec2)
			if err != nil {
				return err
			}
			x, y := s.Vec2(a)
			c.Return(Vec2Value(xmath.V(x, y)))
			return nil
		},
	}
}

// router returns the input router of the call's runtime. fn and method
// name the call for the error; they are joined only then, because
// building the name on every call would allocate.
func router(c *goscript.Call, fn, method string) (*input.Router, error) {
	rt := runtimeOf(c.VM())
	if rt == nil || rt.engine.Input() == nil {
		return nil, fmt.Errorf("%s%s: the engine has no input", fn, method)
	}
	return rt.engine.Input(), nil
}

// playerOf returns the player the receiver of a Player method holds, nil
// for input.Any().
func playerOf(c *goscript.Call, method string) (*input.Player, error) {
	bits, ok := playerType.Bits(c.Arg(0))
	if !ok {
		return nil, fmt.Errorf("Player.%s: receiver is %s, not a Player", method, kindName(c.Arg(0)))
	}
	r, err := router(c, "Player.", method)
	if err != nil {
		return nil, err
	}
	if bits == anyPlayer {
		return nil, nil
	}
	return r.Player(int(bits)), nil
}

// action returns argument 1, an action name, as the router's action of
// kind want.
func action(c *goscript.Call, method string, want input.Kind) (input.Action, error) {
	name, ok := c.Arg(1).AsString()
	if !ok {
		return 0, fmt.Errorf("Player.%s: argument 1: want an action name, got %s", method, kindName(c.Arg(1)))
	}
	r, err := router(c, "Player.", method)
	if err != nil {
		return 0, err
	}
	acts := r.Actions()
	a, ok := acts.Lookup(name)
	if !ok {
		return 0, fmt.Errorf("Player.%s: unknown action %q", method, name)
	}
	if k := acts.Kind(a); k != want {
		return 0, fmt.Errorf("Player.%s: action %q is %s, not %s", method, name, k, want)
	}
	return a, nil
}

// playerAction returns the state of the receiver and the action of
// argument 1.
func playerAction(c *goscript.Call, method string, want input.Kind) (*input.State, input.Action, error) {
	p, err := playerOf(c, method)
	if err != nil {
		return nil, 0, err
	}
	a, err := action(c, method, want)
	if err != nil {
		return nil, 0, err
	}
	if p == nil {
		r, _ := router(c, "Player.", method)
		return r.Any(), a, nil
	}
	return p.State(), a, nil
}

// addInput registers the Player type and input.Player and input.Any.
func addInput(env *goscript.Env) {
	env.Type(playerType)
	env.Func("input.Player", func(c *goscript.Call) error {
		n, err := c.Int(0)
		if err != nil {
			return err
		}
		r, err := router(c, "input.Player", "")
		if err != nil {
			return err
		}
		if n < 0 || n >= int64(r.Players()) {
			return fmt.Errorf("input.Player: no player %d: the game has %d", n, r.Players())
		}
		c.Return(playerType.Make(uint64(n)))
		return nil
	})
	env.Func("input.Any", func(c *goscript.Call) error {
		c.Return(playerType.Make(anyPlayer))
		return nil
	})
}
