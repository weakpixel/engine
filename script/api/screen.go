package api

import (
	"fmt"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
)

// checkScreenLayer returns an error when the game has no screen layer id.
func checkScreenLayer(ctx *game.Context, id string) error {
	if _, ok := ctx.Engine.ScreenLayers().Index(id); !ok {
		return fmt.Errorf("the game has no screen layer %q", id)
	}
	return nil
}

// screenEffect returns the group of the effect of the screen layer id and its
// options.
func screenEffect(ctx *game.Context, id string) (render.GroupID, render.GroupOptions, error) {
	if err := checkScreenLayer(ctx, id); err != nil {
		return 0, render.GroupOptions{}, err
	}
	g, ok := ctx.Engine.ScreenLayerGroup(id)
	if !ok {
		return 0, render.GroupOptions{}, fmt.Errorf("screen layer %q has no effect", id)
	}
	return g, ctx.Engine.Groups().Options(g), nil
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
	g, o, err := screenEffect(ctx, id)
	if err != nil {
		return err
	}
	return setEffectParam(ctx, g, o, i, v)
}

// screenLayerParam returns number i (0 to 3) of the Params of a screen
// layer's effect, to ease from the value it has. The errors are
// SetLayerParam's.
//
// +script:export:ns=screen,name=LayerParam
func screenLayerParam(ctx *game.Context, id string, i int) (float32, error) {
	_, o, err := screenEffect(ctx, id)
	if err != nil {
		return 0, err
	}
	return effectParam(o, i)
}

// screenSetLayerClear sets the color a screen layer with an effect starts
// from in every frame; a zero alpha is transparent. It lasts as long as
// SetLayerParam's value, with the same errors.
//
// +script:export:ns=screen,name=SetLayerClear
func screenSetLayerClear(ctx *game.Context, id string, c gfx.Color) error {
	g, o, err := screenEffect(ctx, id)
	if err != nil {
		return err
	}
	o.Clear = render.ClearColor(c)
	ctx.Engine.Groups().Set(g, o)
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
