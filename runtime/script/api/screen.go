package api

import (
	"errors"
	"fmt"

	"github.com/weakpixel/engine/game"
)

// checkPost returns an error when the game has no post effect name.
func checkPost(ctx *game.Context, name string) error {
	if !ctx.Engine.HasPost(name) {
		return fmt.Errorf("the game has no post effect %q", name)
	}
	return nil
}

// screenSetPost switches a post effect on or off: one of "post" in game.json,
// such as the scanlines a menu lets the player turn off. It lasts until it is
// called again. An unknown effect is an error, as in every function here.
//
// +script:export:ns=screen,name=SetPost
func screenSetPost(ctx *game.Context, name string, on bool) error {
	if err := checkPost(ctx, name); err != nil {
		return err
	}
	ctx.Engine.SetPost(name, on)
	return nil
}

// screenPostOn reports whether a post effect is switched on.
//
// +script:export:ns=screen,name=PostOn
func screenPostOn(ctx *game.Context, name string) (bool, error) {
	if err := checkPost(ctx, name); err != nil {
		return false, err
	}
	return ctx.Engine.PostOn(name), nil
}

// screenSetPostParam sets number i of a post effect: of the Params of its
// shader (0 is Params.x, 3 is Params.w), or of a bloom the threshold (0), the
// strength (1) or the radius (2). It lasts until it is set again.
//
// +script:export:ns=screen,name=SetPostParam
func screenSetPostParam(ctx *game.Context, name string, i int, v float32) error {
	if err := errors.Join(checkPost(ctx, name), checkParam(i)); err != nil {
		return err
	}
	ctx.Engine.SetPostParam(name, i, v)
	return nil
}

// screenPostParam returns the number SetPostParam sets, to ease from the one
// it has.
//
// +script:export:ns=screen,name=PostParam
func screenPostParam(ctx *game.Context, name string, i int) (float32, error) {
	if err := errors.Join(checkPost(ctx, name), checkParam(i)); err != nil {
		return 0, err
	}
	return ctx.Engine.PostParam(name, i), nil
}
