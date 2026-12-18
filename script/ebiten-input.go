package script

import (
	"fmt"
	"time"

	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/input"
)

// The raw input calls read the router's frame of this tick, not Ebiten, so
// an editor's input filter, a blurred window, recordings and replays all
// apply to them like to actions. Gamepad ids are the engine's device ids.

// listArg returns argument i as a list the call appends to.
func listArg(c *goscript.Call, i int) (*goscript.List, error) {
	l, ok := c.Arg(i).AsList()
	if !ok {
		return nil, fmt.Errorf("argument %d: want list, got %s", i+1, kindName(c.Arg(i)))
	}
	return l, nil
}

// keyTest evaluates test for argument 0, a key, or for the two keys an
// either-side constant stands for (KeyShift is ShiftLeft or ShiftRight).
func keyTest(c *goscript.Call, test func(k input.Key) bool) (bool, error) {
	k, either, isEither, err := keyArg(c, 0)
	if err != nil {
		return false, err
	}
	if isEither {
		return test(either[0]) || test(either[1]), nil
	}
	return test(k), nil
}

func (r *ebitenReg) input() {
	boolResult := []goscript.ValueType{tBool}
	keyParam := []goscript.ValueType{keyEnum.ValueType()}
	// key registers a bool read of one key.
	key := func(name string, test func(r *input.Router, k input.Key) bool) {
		r.fn(name, keyParam, boolResult, func(c *goscript.Call) error {
			rt, err := ebitenRouter(c)
			if err != nil {
				return err
			}
			v, err := keyTest(c, func(k input.Key) bool { return test(rt, k) })
			c.Return(goscript.Bool(v))
			return err
		})
	}
	key("IsKeyPressed", (*input.Router).KeyDown)
	key("IsKeyJustPressed", (*input.Router).KeyJustPressed)
	key("IsKeyJustReleased", (*input.Router).KeyJustReleased)
	r.fn("KeyPressDuration", keyParam, []goscript.ValueType{tInt}, func(c *goscript.Call) error {
		rt, err := ebitenRouter(c)
		if err != nil {
			return err
		}
		k, either, isEither, err := keyArg(c, 0)
		if err != nil {
			return err
		}
		n := rt.KeyTicks(k)
		if isEither {
			n = max(rt.KeyTicks(either[0]), rt.KeyTicks(either[1]))
		}
		c.Return(goscript.Int(int64(n)))
		return nil
	})
	r.fn("KeyName", keyParam, []goscript.ValueType{tString}, func(c *goscript.Call) error {
		rt, err := ebitenRouter(c)
		if err != nil {
			return err
		}
		k, either, isEither, err := keyArg(c, 0)
		if err != nil {
			return err
		}
		name := ""
		if isEither {
			name = either[0].String()[:len(either[0].String())-len("Left")]
		} else {
			name = rt.Source().KeyName(k)
		}
		c.Return(goscript.String(name))
		return nil
	})
	// keys registers an Append call listing every key whose test holds, in
	// key order.
	keys := func(name string, test func(r *input.Router, k input.Key) bool) {
		r.fn(name, []goscript.ValueType{tList}, []goscript.ValueType{tList}, func(c *goscript.Call) error {
			rt, err := ebitenRouter(c)
			if err != nil {
				return err
			}
			l, err := listArg(c, 0)
			if err != nil {
				return err
			}
			for k := input.Key(1); int(k) <= input.KeyCount; k++ {
				if test(rt, k) {
					l.Append(keyEnum.t.Make(uint64(k)))
				}
			}
			c.Return(l.Value())
			return nil
		})
	}
	keys("AppendPressedKeys", (*input.Router).KeyDown)
	keys("AppendJustPressedKeys", (*input.Router).KeyJustPressed)
	keys("AppendJustReleasedKeys", (*input.Router).KeyJustReleased)

	r.input2()
}

// input2 registers focus, the mouse, gamepads, touches and vibration.
func (r *ebitenReg) input2() {
	boolResult := []goscript.ValueType{tBool}
	r.fn("IsFocused", nil, boolResult, func(c *goscript.Call) error {
		rt, err := ebitenRouter(c)
		if err != nil {
			return err
		}
		c.Return(goscript.Bool(!rt.Frame().Unfocused))
		return nil
	})

	// Mouse.
	r.fn("CursorPosition", nil, []goscript.ValueType{tInt, tInt}, func(c *goscript.Call) error {
		rt, err := ebitenRouter(c)
		if err != nil {
			return err
		}
		m := &rt.Frame().Mouse
		intsResult(c, int(m.X), int(m.Y))
		return nil
	})
	r.fn("Wheel", nil, []goscript.ValueType{tFloat, tFloat}, func(c *goscript.Call) error {
		rt, err := ebitenRouter(c)
		if err != nil {
			return err
		}
		m := &rt.Frame().Mouse
		c.Return(goscript.Float(float64(m.WheelX)), goscript.Float(float64(m.WheelY)))
		return nil
	})
	mouse := func(name string, test func(r *input.Router, b input.MouseButton) bool) {
		r.fn(name, []goscript.ValueType{mouseEnum.ValueType()}, boolResult, func(c *goscript.Call) error {
			rt, err := ebitenRouter(c)
			if err != nil {
				return err
			}
			b, err := mouseEnum.arg(c, 0)
			if err != nil {
				return err
			}
			c.Return(goscript.Bool(test(rt, input.MouseButton(b))))
			return nil
		})
	}
	mouse("IsMouseButtonPressed", (*input.Router).MouseDown)
	mouse("IsMouseButtonJustPressed", (*input.Router).MouseJustPressed)
	mouse("IsMouseButtonJustReleased", (*input.Router).MouseJustReleased)
	r.fn("MouseButtonPressDuration", []goscript.ValueType{mouseEnum.ValueType()}, []goscript.ValueType{tInt}, func(c *goscript.Call) error {
		rt, err := ebitenRouter(c)
		if err != nil {
			return err
		}
		b, err := mouseEnum.arg(c, 0)
		if err != nil {
			return err
		}
		c.Return(goscript.Int(int64(rt.MouseTicks(input.MouseButton(b)))))
		return nil
	})

	r.gamepads()
	r.touches()
}

// padArg returns argument i as a gamepad id.
func padArg(c *goscript.Call, i int) (input.DeviceID, error) {
	n, err := c.Int(i)
	if err != nil {
		return 0, err
	}
	if n < int64(input.FirstPadDevice) || n > 0xFFFF {
		return 0, nil // not a pad id: reads as a pad that is not connected
	}
	return input.DeviceID(n), nil
}

func (r *ebitenReg) gamepads() {
	boolResult := []goscript.ValueType{tBool}
	idParam := []goscript.ValueType{tInt}
	idButton := []goscript.ValueType{tInt, padEnum.ValueType()}
	ids := func(name string, test func(rt *input.Router, f *input.Frame, d input.DeviceID) bool) {
		r.fn(name, []goscript.ValueType{tList}, []goscript.ValueType{tList}, func(c *goscript.Call) error {
			rt, err := ebitenRouter(c)
			if err != nil {
				return err
			}
			l, err := listArg(c, 0)
			if err != nil {
				return err
			}
			f := rt.Frame()
			for i := range f.Pads[:f.NPads] {
				if d := f.Pads[i].Device; test(rt, f, d) {
					l.Append(goscript.Int(int64(d)))
				}
			}
			c.Return(l.Value())
			return nil
		})
	}
	ids("AppendGamepadIDs", func(*input.Router, *input.Frame, input.DeviceID) bool { return true })
	ids("AppendJustConnectedGamepadIDs", func(rt *input.Router, _ *input.Frame, d input.DeviceID) bool {
		return !rt.PadWasConnected(d)
	})
	r.fn("IsGamepadJustDisconnected", idParam, boolResult, func(c *goscript.Call) error {
		rt, d, err := padCall(c)
		if err != nil {
			return err
		}
		c.Return(goscript.Bool(rt.PadJustDisconnected(d)))
		return nil
	})
	r.fn("GamepadName", idParam, []goscript.ValueType{tString}, func(c *goscript.Call) error {
		rt, d, err := padCall(c)
		if err != nil {
			return err
		}
		name := ""
		if info, ok := rt.Device(d); ok {
			name = info.Name
		}
		c.Return(goscript.String(name))
		return nil
	})
	r.fn("IsStandardGamepadLayoutAvailable", idParam, boolResult, func(c *goscript.Call) error {
		rt, d, err := padCall(c)
		if err != nil {
			return err
		}
		c.Return(goscript.Bool(rt.PadStandard(d)))
		return nil
	})
	button := func(name string, test func(rt *input.Router, d input.DeviceID, b input.PadButton) bool) {
		r.fn(name, idButton, boolResult, func(c *goscript.Call) error {
			rt, d, err := padCall(c)
			if err != nil {
				return err
			}
			b, err := padEnum.arg(c, 1)
			if err != nil {
				return err
			}
			c.Return(goscript.Bool(rt.PadStandard(d) && test(rt, d, input.PadButton(b))))
			return nil
		})
	}
	button("IsStandardGamepadButtonPressed", (*input.Router).PadDown)
	button("IsStandardGamepadButtonJustPressed", (*input.Router).PadJustPressed)
	button("IsStandardGamepadButtonJustReleased", (*input.Router).PadJustReleased)
	r.fn("StandardGamepadButtonPressDuration", idButton, []goscript.ValueType{tInt}, func(c *goscript.Call) error {
		rt, d, err := padCall(c)
		if err != nil {
			return err
		}
		b, err := padEnum.arg(c, 1)
		if err != nil {
			return err
		}
		c.Return(goscript.Int(int64(rt.PadTicks(d, input.PadButton(b)))))
		return nil
	})
	r.fn("StandardGamepadButtonValue", idButton, []goscript.ValueType{tFloat}, func(c *goscript.Call) error {
		rt, d, err := padCall(c)
		if err != nil {
			return err
		}
		b, err := padEnum.arg(c, 1)
		if err != nil {
			return err
		}
		c.Return(goscript.Float(float64(rt.PadValue(d, input.PadButton(b)))))
		return nil
	})
	r.fn("StandardGamepadAxisValue", []goscript.ValueType{tInt, axisEnum.ValueType()}, []goscript.ValueType{tFloat}, func(c *goscript.Call) error {
		rt, d, err := padCall(c)
		if err != nil {
			return err
		}
		a, err := axisEnum.arg(c, 1)
		if err != nil {
			return err
		}
		c.Return(goscript.Float(float64(rt.PadAxis(d, int(a)))))
		return nil
	})
	// VibrateGamepad takes flat arguments, not Ebiten's options struct, which
	// would allocate. It goes straight to the device: the profile's
	// Vibration setting does not scale it (actions' rumble does).
	r.fn("VibrateGamepad", []goscript.ValueType{tInt, tFloat, tFloat, tFloat}, nil, func(c *goscript.Call) error {
		rt, d, err := padCall(c)
		if err != nil {
			return err
		}
		var v [3]float64
		for i := range v {
			if v[i], err = c.Float(i + 1); err != nil {
				return err
			}
		}
		if rt.PadStandard(d) || rt.PadWasConnected(d) {
			rt.Source().Vibrate(d, float32(v[0]), float32(v[1]), time.Duration(v[2]*float64(time.Second)))
		}
		return nil
	})
}

// padCall returns the router and the gamepad id of argument 0.
func padCall(c *goscript.Call) (*input.Router, input.DeviceID, error) {
	rt, err := ebitenRouter(c)
	if err != nil {
		return nil, 0, err
	}
	d, err := padArg(c, 0)
	return rt, d, err
}

func (r *ebitenReg) touches() {
	idParam := []goscript.ValueType{tInt}
	touchIDs := func(name string, from func(f *input.Frame) []input.TouchFrame, test func(rt *input.Router, id int32) bool) {
		r.fn(name, []goscript.ValueType{tList}, []goscript.ValueType{tList}, func(c *goscript.Call) error {
			rt, err := ebitenRouter(c)
			if err != nil {
				return err
			}
			l, err := listArg(c, 0)
			if err != nil {
				return err
			}
			for _, t := range from(rt.Frame()) {
				if test(rt, t.ID) {
					l.Append(goscript.Int(int64(t.ID)))
				}
			}
			c.Return(l.Value())
			return nil
		})
	}
	active := func(f *input.Frame) []input.TouchFrame { return f.Touches[:f.NTouches] }
	touchIDs("AppendTouchIDs", active, func(*input.Router, int32) bool { return true })
	touchIDs("AppendJustPressedTouchIDs", active, func(rt *input.Router, id int32) bool { return !rt.TouchWasActive(id) })
	// A released touch is no longer in this tick's frame, so its id comes
	// from the previous one.
	r.fn("AppendJustReleasedTouchIDs", []goscript.ValueType{tList}, []goscript.ValueType{tList}, func(c *goscript.Call) error {
		rt, err := ebitenRouter(c)
		if err != nil {
			return err
		}
		l, err := listArg(c, 0)
		if err != nil {
			return err
		}
		p := rt.Prev()
		for _, t := range p.Touches[:p.NTouches] {
			if rt.TouchJustReleased(t.ID) {
				l.Append(goscript.Int(int64(t.ID)))
			}
		}
		c.Return(l.Value())
		return nil
	})
	r.fn("IsTouchJustReleased", idParam, []goscript.ValueType{tBool}, func(c *goscript.Call) error {
		rt, id, err := touchCall(c)
		if err != nil {
			return err
		}
		c.Return(goscript.Bool(rt.TouchJustReleased(id)))
		return nil
	})
	r.fn("TouchPosition", idParam, []goscript.ValueType{tInt, tInt}, func(c *goscript.Call) error {
		rt, id, err := touchCall(c)
		if err != nil {
			return err
		}
		x, y, _ := rt.TouchPos(id)
		intsResult(c, int(x), int(y))
		return nil
	})
	r.fn("TouchPressDuration", idParam, []goscript.ValueType{tInt}, func(c *goscript.Call) error {
		rt, id, err := touchCall(c)
		if err != nil {
			return err
		}
		c.Return(goscript.Int(int64(rt.TouchTicks(id))))
		return nil
	})
}

// touchCall returns the router and the touch id of argument 0.
func touchCall(c *goscript.Call) (*input.Router, int32, error) {
	rt, err := ebitenRouter(c)
	if err != nil {
		return nil, 0, err
	}
	n, err := c.Int(0)
	return rt, int32(n), err
}
