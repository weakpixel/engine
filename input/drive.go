package input

import (
	"fmt"
	"slices"
)

// ControlValue is a raw control with the value it should have: 1 for a key or
// a button that is down, 0..1 for a trigger, -1..1 for half of a stick.
type ControlValue struct {
	Control Control
	Value   float32
}

// ControlsFor returns the controls to move so that action a gets the value
// (x, y) for the player: what a person would press. It is for tests and bots
// that name actions instead of keys; give the result to [Frame.Move] on every
// tick. Button actions take x 1, Axis actions x in -1..1, and Vec2 actions
// both with Y down.
//
// It takes the first binding of a in the active mappings whose device the
// player has, keys before mouse buttons before gamepads, and needs no
// modifier when there is a choice; a gamepad counts for every player. Keys
// give full values only, so a partial one takes an analog stick or trigger
// when one is bound. Processors and interactions of the binding still apply:
// an action that needs a hold goes down after that time.
//
// The error says that no usable binding exists. Panics like the State
// queries for an unknown action.
func (p *Player) ControlsFor(a Action, x, y float32) ([]ControlValue, error) {
	kind := p.r.opts.Actions.Kind(a)
	p.buildOrder()
	var best []ControlValue
	bestRank := 0
	for _, mi := range p.order {
		m := &p.eff.mappings[mi]
		for i := m.lo; i < m.hi; i++ {
			bd := &p.eff.binds[i]
			if bd.action != a || bd.unbound {
				continue
			}
			rank := p.driveRank(bd, partial(x) || partial(y))
			if rank == 0 || best != nil && rank >= bestRank {
				continue
			}
			if cs, ok := bd.drive(kind, x, y); ok {
				best, bestRank = cs, rank
			}
		}
	}
	if best == nil {
		return nil, fmt.Errorf("no active mapping binds action %q to a key, a mouse button or a gamepad control that player %d can use for this value", p.r.opts.Actions.Name(a), p.index)
	}
	return best, nil
}

// partial reports whether v is between the values a key can give.
func partial(v float32) bool { return v != 0 && abs(v) < 1 }

// driveRank orders the bindings ControlsFor can use, lower first; 0 is one it
// cannot use.
func (p *Player) driveRank(bd *binding, analog bool) int {
	rank := 1
	for _, c := range bd.ctrl[:bd.n] {
		switch c.Type {
		case 0:
			continue // an unset part of a composite
		case CtrlKey, CtrlMod:
			if !slices.Contains(p.devices, KeyboardDevice) {
				return 0
			}
		case CtrlMouseButton:
			if !slices.Contains(p.devices, MouseDevice) {
				return 0
			}
			rank = max(rank, 2)
		case CtrlPadButton, CtrlPadStick:
			rank = max(rank, 3)
		default:
			return 0 // wheel, mouse motion, touch and unmapped pads have no value to hold
		}
	}
	if bd.mods != 0 {
		if !slices.Contains(p.devices, KeyboardDevice) {
			return 0
		}
		rank += 10
	}
	if analog && !bd.analog() {
		rank += 100
	}
	return rank
}

// analog reports whether the binding can give values between 0 and 1.
func (bd *binding) analog() bool {
	c := bd.ctrl[0]
	return bd.kind == bindSingle && (c.Type == CtrlPadStick || c.Type == CtrlPadButton && isTrigger(c))
}

func isTrigger(c Control) bool { return c.Code == uint16(PadLT) || c.Code == uint16(PadRT) }

// drive returns the control values that give the binding the value (x, y) of
// an action of kind, and false when its controls cannot.
func (bd *binding) drive(kind Kind, x, y float32) ([]ControlValue, bool) {
	out := []ControlValue{} // not nil: at rest an action needs no control
	down := func(c Control, v float32) bool {
		if v <= 0 {
			return true
		}
		if c.IsZero() {
			return false
		}
		out = append(out, ControlValue{c, v})
		return true
	}
	ok := true
	switch bd.kind {
	case bindSingle:
		c := bd.ctrl[0]
		switch {
		case c.dims() == 2:
			out = []ControlValue{
				{Control{Type: c.Type, Code: c.Code, Part: PartX}, x},
				{Control{Type: c.Type, Code: c.Code, Part: PartY}, y},
			}
		case c.Part == PartX || c.Part == PartY:
			out = []ControlValue{{c, x}}
			ok = y == 0
		default: // a key, a button, half a stick: nothing below zero
			ok = x >= 0 && y == 0 && down(c, x)
		}
	case bindAxis:
		ok = y == 0 && down(bd.ctrl[0], -x) && down(bd.ctrl[1], x)
	case bindDpad:
		ok = down(bd.ctrl[0], -y) && down(bd.ctrl[1], y) && down(bd.ctrl[2], -x) && down(bd.ctrl[3], x)
	case bindChord:
		ok = kind == Button
		for _, c := range bd.ctrl[:bd.n] {
			ok = ok && down(c, x)
		}
	}
	for m := range numMods {
		if bd.mods&(1<<m) != 0 {
			out = append(out, ControlValue{KeyControl(modKeys[m][0]), 1})
		}
	}
	return out, ok
}

// Move gives the control of cv its value in f, on the gamepad pad when it is a
// gamepad control; f then has that pad, with the standard layout. Controls
// that [Player.ControlsFor] does not return are ignored.
func (f *Frame) Move(cv ControlValue, pad DeviceID) {
	c := cv.Control
	switch c.Type {
	case CtrlKey:
		f.Keys.Set(Key(c.Code))
	case CtrlMod:
		f.Keys.Set(modKeys[c.Code][0])
	case CtrlMouseButton:
		f.Mouse.SetDown(MouseButton(c.Code), true)
	case CtrlPadButton:
		p := f.Connect(pad)
		if p == nil {
			return
		}
		if isTrigger(c) {
			p.Triggers[c.Code-uint16(PadLT)] = cv.Value
		}
		p.SetDown(PadButton(c.Code), true)
	case CtrlPadStick:
		p := f.Connect(pad)
		if p == nil {
			return
		}
		axis := &p.Axes[2*c.Code]
		if c.Part == PartY || c.Part == PartYPos || c.Part == PartYNeg {
			axis = &p.Axes[2*c.Code+1]
		}
		*axis = cv.Value
		if c.Part == PartXNeg || c.Part == PartYNeg {
			*axis = -cv.Value
		}
	}
}

// Connect returns the gamepad id of f, adding it with the standard layout and
// nothing pressed when it is not there. It returns nil when f has no room for
// another one. The router knows a gamepad once its source reported it
// ([DeviceChanges]); from then on every frame must have it.
func (f *Frame) Connect(id DeviceID) *PadFrame {
	if p := f.padFrame(id); p != nil {
		return p
	}
	if f.NPads == MaxPads {
		return nil
	}
	p := &f.Pads[f.NPads]
	*p = PadFrame{Device: id, Standard: true}
	f.NPads++
	return p
}
