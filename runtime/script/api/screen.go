package api

import (
	"errors"
	"fmt"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
)

// checkScreenLayer returns an error when the game has no screen layer id.
func checkScreenLayer(ctx *game.Context, id string) error {
	if _, ok := ctx.Engine.ScreenLayers().Index(id); !ok {
		return fmt.Errorf("the game has no screen layer %q", id)
	}
	return nil
}

// checkScreenEffect returns an error when the game has no screen layer id or
// the layer has no effect.
func checkScreenEffect(ctx *game.Context, id string) error {
	if err := checkScreenLayer(ctx, id); err != nil {
		return err
	}
	if _, ok := ctx.Engine.ScreenLayerGroup(id); !ok {
		return fmt.Errorf("screen layer %q has no effect", id)
	}
	return nil
}

// screenLayer returns the first of the 100 render layers of the screen layer
// id ("screenLayers" of game.json), for an object built in code:
// Label{Layer: screen.Layer("menus")}. Add 1 to 99 to order objects within
// it. An unknown layer is an error, as in every function here.
//
// +script:export:ns=screen,name=Layer
func screenLayer(ctx *game.Context, id string) (int, error) {
	if err := checkScreenLayer(ctx, id); err != nil {
		return 0, err
	}
	return int(ctx.Engine.ScreenLayers().Base(id)), nil
}

// screenSetLayerParam sets number i of the Params the shader of a screen
// layer's effect reads: 0 is Params.x, 3 is Params.w. The value stays until
// it is set again, in every room and world. A layer without an effect is an
// error.
//
// +script:export:ns=screen,name=SetLayerParam
func screenSetLayerParam(ctx *game.Context, id string, i int, v float32) error {
	if err := errors.Join(checkScreenEffect(ctx, id), checkParam(i)); err != nil {
		return err
	}
	ctx.Engine.SetScreenLayerParam(id, i, v)
	return nil
}

// screenLayerParam returns number i (0 to 3) of the Params of a screen
// layer's effect, to ease from the value it has. The errors are
// SetLayerParam's.
//
// +script:export:ns=screen,name=LayerParam
func screenLayerParam(ctx *game.Context, id string, i int) (float32, error) {
	if err := errors.Join(checkScreenEffect(ctx, id), checkParam(i)); err != nil {
		return 0, err
	}
	return ctx.Engine.ScreenLayerParam(id, i), nil
}

// screenSetLayerClear sets the color a screen layer with an effect starts
// from in every frame; a zero alpha is transparent. It lasts as long as
// SetLayerParam's value, with the same errors.
//
// +script:export:ns=screen,name=SetLayerClear
func screenSetLayerClear(ctx *game.Context, id string, c gfx.Color) error {
	if err := checkScreenEffect(ctx, id); err != nil {
		return err
	}
	ctx.Engine.SetScreenLayerClear(id, c)
	return nil
}

// screenLayerClear returns the color SetLayerClear sets, to ease from the
// one it has. The errors are SetLayerParam's.
//
// +script:export:ns=screen,name=LayerClear
func screenLayerClear(ctx *game.Context, id string) (gfx.Color, error) {
	if err := checkScreenEffect(ctx, id); err != nil {
		return 0, err
	}
	return ctx.Engine.ScreenLayerClear(id), nil
}

// screenSetLayerGlow sets the strength of the glow of a screen layer with an
// effect; 0 is none. It lasts as long as SetLayerParam's value, with the same
// errors.
//
// +script:export:ns=screen,name=SetLayerGlow
func screenSetLayerGlow(ctx *game.Context, id string, strength float32) error {
	if err := checkScreenEffect(ctx, id); err != nil {
		return err
	}
	ctx.Engine.SetScreenLayerGlow(id, strength)
	return nil
}

// screenLayerGlow returns the strength SetLayerGlow sets, to ease from the one
// it has. The errors are SetLayerParam's.
//
// +script:export:ns=screen,name=LayerGlow
func screenLayerGlow(ctx *game.Context, id string) (float32, error) {
	if err := checkScreenEffect(ctx, id); err != nil {
		return 0, err
	}
	return ctx.Engine.ScreenLayerGlow(id), nil
}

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

// screenResetLayer takes back what the game changed on a screen layer: its
// visibility and its effect are as the game's settings say. An unknown layer
// is an error.
//
// +script:export:ns=screen,name=ResetLayer
func screenResetLayer(ctx *game.Context, id string) error {
	if err := checkScreenLayer(ctx, id); err != nil {
		return err
	}
	ctx.Engine.ResetScreenLayer(id)
	return nil
}

// screenSetLayerVisible shows or hides a screen layer with everything on it.
// An unknown layer is an error.
//
// +script:export:ns=screen,name=SetLayerVisible
func screenSetLayerVisible(ctx *game.Context, id string, on bool) error {
	if err := checkScreenLayer(ctx, id); err != nil {
		return err
	}
	ctx.Engine.SetScreenLayerVisible(id, on)
	return nil
}

// screenLayerVisible reports whether a screen layer shows; false for an
// unknown layer.
//
// +script:export:ns=screen,name=LayerVisible
func screenLayerVisible(ctx *game.Context, id string) bool {
	return ctx.Engine.ScreenLayerVisible(id)
}
