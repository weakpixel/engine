// Package controls presses a game's actions and keys from code, by the names
// of the actions, on the input source of a game that nobody plays. The tests
// of a script game (t.Press) and a script from outside (auto.Press) share it.
package controls

import (
	"errors"
	"fmt"

	"github.com/weakpixel/engine/input"
)

// ErrNoTick is the error of an action before the first tick.
var ErrNoTick = errors.New("no tick has run yet, so the controls are not there")

// Controls are the keys and sticks that are down. Call BeforeTick and
// AfterTick around every tick of the game.
type Controls struct {
	router *input.Router
	src    *input.ManualSource
	empty  input.Frame // nothing is down
	// held are the actions and keys that are down until released; pressed
	// those of the next tick only.
	held    []held
	pressed []held
	ticked  bool
}

// held is one action or key with the controls that are down for it.
type held struct {
	player int
	name   string // the action, or "key " and the key
	values []input.ControlValue
}

// New returns the controls of the game with the router r, which reads src. It
// connects a gamepad for every player.
func New(r *input.Router, src *input.ManualSource) *Controls {
	for i := range min(r.Players(), input.MaxPads) {
		src.Changes.Connected = append(src.Changes.Connected, input.DeviceInfo{ID: padOf(i), Name: fmt.Sprintf("Test gamepad %d", i+1)})
	}
	return &Controls{router: r, src: src, empty: src.Frame}
}

// padOf is the gamepad of player i.
func padOf(i int) input.DeviceID { return input.FirstPadDevice + input.DeviceID(i) }

// Players is the number of players of the game.
func (c *Controls) Players() int { return c.router.Players() }

// BeforeTick sets what is down in the next tick.
func (c *Controls) BeforeTick() {
	c.src.Frame = c.empty
	for i := range min(c.router.Players(), input.MaxPads) {
		c.src.Frame.Connect(padOf(i))
	}
	for _, list := range [][]held{c.held, c.pressed} {
		for _, h := range list {
			for _, cv := range h.values {
				c.src.Frame.Move(cv, padOf(h.player))
			}
		}
	}
}

// AfterTick lets go of what was pressed for one tick.
func (c *Controls) AfterTick() {
	c.pressed = c.pressed[:0]
	c.ticked = true
}

// Press presses the action name of a player in the next tick.
func (c *Controls) Press(player int, name string) error {
	h, err := c.action(player, name, 1, 0)
	if err != nil {
		return err
	}
	c.pressed = append(c.pressed, h)
	return nil
}

// Hold gives the action name of a player the value x, or x and y for a stick,
// until Release or the next Hold.
func (c *Controls) Hold(player int, name string, x, y float32) error {
	h, err := c.action(player, name, x, y)
	if err != nil {
		return err
	}
	c.letGo(player, name)
	c.held = append(c.held, h)
	return nil
}

// Release lets go of the action name of a player.
func (c *Controls) Release(player int, name string) error {
	if _, err := c.lookup(name); err != nil {
		return err
	}
	c.letGo(player, name)
	return nil
}

// Key holds a key of the keyboard, or lets go of it.
func (c *Controls) Key(name string, down bool) error {
	k, ok := input.ParseKey(name)
	if !ok {
		return fmt.Errorf("no key %q; keys are named like Space, A and ArrowUp", name)
	}
	name = "key " + name // apart from an action of the same name
	c.letGo(0, name)
	if down {
		c.held = append(c.held, held{name: name, values: []input.ControlValue{{Control: input.KeyControl(k), Value: 1}}})
	}
	return nil
}

// player returns player i with a device to play with.
func (c *Controls) player(i int) *input.Player {
	p := c.router.Player(i)
	if len(p.Devices()) == 0 && i < input.MaxPads {
		p.Assign(padOf(i))
	}
	return p
}

// action returns the controls that give action name of a player its value.
func (c *Controls) action(player int, name string, x, y float32) (held, error) {
	if !c.ticked {
		return held{}, ErrNoTick
	}
	a, err := c.lookup(name)
	if err != nil {
		return held{}, err
	}
	values, err := c.player(player).ControlsFor(a, x, y)
	return held{player: player, name: name, values: values}, err
}

func (c *Controls) lookup(name string) (input.Action, error) {
	a, ok := c.router.Actions().Lookup(name)
	if !ok {
		return 0, fmt.Errorf("the game has no action %q", name)
	}
	return a, nil
}

func (c *Controls) letGo(player int, name string) {
	kept := c.held[:0]
	for _, h := range c.held {
		if h.player != player || h.name != name {
			kept = append(kept, h)
		}
	}
	c.held = kept
}
