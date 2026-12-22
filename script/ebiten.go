package script

import (
	"fmt"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/input"
)

// The ebiten namespace gives scripts the Ebiten fundamentals that are not
// actions: the window, the cursor, raw keys, mouse buttons, gamepads and
// touches, and timing. The names, arguments and results are Ebiten's (plus
// inpututil's edge helpers), so Ebiten's documentation applies; deprecated
// Ebiten API is never offered. The design is
// doc/design/script-engine-api.md#ebiten-in-scripts.
//
// The calls are written by hand here, not exported from script/api, because
// their arguments are enum types that `bind` has no kind for.

var (
	tInt    = goscript.ValueType{Kind: goscript.KindInt}
	tFloat  = goscript.ValueType{Kind: goscript.KindFloat}
	tBool   = goscript.ValueType{Kind: goscript.KindBool}
	tString = goscript.ValueType{Kind: goscript.KindString}
	tList   = goscript.ValueType{Kind: goscript.KindList}
)

// ebitenFunc registers ebiten.<name> with its doc, which syms collects for
// tools (nil collects nothing). A host error carries the position of the
// call but not what was called, so errors get the name.
func ebitenFunc(env *goscript.Env, syms *ebitenSymbols, name, doc string, params, results []goscript.ValueType, fn func(c *goscript.Call) error) {
	full := "ebiten." + name
	sig := goscript.Signature{Params: params, Results: results}
	syms.fn(name, doc, sig)
	env.TypedFunc(full, sig, func(c *goscript.Call) error {
		if err := fn(c); err != nil {
			return fmt.Errorf("%s: %w", full, err)
		}
		return nil
	})
}

// ebitenEngine returns the engine of the running game.
func ebitenEngine(c *goscript.Call) (*game.Engine, error) {
	rt := runtimeOf(c.VM())
	if rt == nil || rt.engine == nil {
		return nil, fmt.Errorf("no running game")
	}
	return rt.engine, nil
}

// ebitenRouter returns the input router of the running game.
func ebitenRouter(c *goscript.Call) (*input.Router, error) {
	e, err := ebitenEngine(c)
	if err != nil {
		return nil, err
	}
	if e.Input() == nil {
		return nil, fmt.Errorf("the engine has no input")
	}
	return e.Input(), nil
}

// addEbiten registers the whole namespace for a running game.
func addEbiten(env *goscript.Env) {
	addEbitenSetup(env, applyWindowOp, nil)
	r := &ebitenReg{env: env}
	r.window()
	r.input()
}

// applyWindowOp is the sink of the setters in a running game: the op goes to
// the engine's window at once.
func applyWindowOp(c *goscript.Call, op WindowOp) error {
	e, err := ebitenEngine(c)
	if err != nil {
		return err
	}
	op.Apply(e.Window())
	return nil
}
