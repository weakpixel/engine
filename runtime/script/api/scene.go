package api

import (
	"errors"
	"fmt"
	"math"

	"github.com/weakpixel/engine/game"
)

// sceneByName returns the scene added under name.
func sceneByName(ctx *game.Context, name string) (*game.Scene, error) {
	s := ctx.Engine.Scene(name)
	if s == nil {
		return nil, fmt.Errorf("no scene %q: add it with Engine.AddScene", name)
	}
	return s, nil
}

// scenePush queues pushing the scene added under name. The change applies
// at the start of the next Update.
//
// +script:export:ns=scene,name=Push
func scenePush(ctx *game.Context, name string) error {
	s, err := sceneByName(ctx, name)
	if err != nil {
		return err
	}
	ctx.Engine.Push(s)
	return nil
}

// sceneReplace queues replacing the top scene with the scene added under
// name.
//
// +script:export:ns=scene,name=Replace
func sceneReplace(ctx *game.Context, name string) error {
	s, err := sceneByName(ctx, name)
	if err != nil {
		return err
	}
	if len(ctx.Engine.Scenes()) == 1 {
		return errors.New("only the root scene is on the stack")
	}
	ctx.Engine.Replace(s)
	return nil
}

// scenePop queues popping the top scene. It fails when only the root is on
// the stack (a push queued in the same tick does not count).
//
// +script:export:ns=scene,name=Pop
func scenePop(ctx *game.Context) error {
	if len(ctx.Engine.Scenes()) == 1 {
		return errors.New("only the root scene is on the stack")
	}
	ctx.Engine.Pop()
	return nil
}

// sceneTop returns the name of the top scene of the stack ("root" when
// nothing was pushed).
//
// +script:export:ns=scene,name=Top
func sceneTop(ctx *game.Context) string { return ctx.Engine.Top().Name() }

// sceneName returns the name of the scene whose system runs the script.
//
// +script:export:ns=scene,name=Name
func sceneName(ctx *game.Context) string { return ctx.Scene.Name() }

// renderLayer returns n as a render layer, or an error for a number no layer
// has.
func renderLayer(n int) (int16, error) {
	if n < math.MinInt16 || n > math.MaxInt16 {
		return 0, fmt.Errorf("layer %d is not in %d..%d", n, math.MinInt16, math.MaxInt16)
	}
	return int16(n), nil
}

// scenePushOnLayer is Push for a scene that draws from a render layer on, such
// as a menu on a screen layer of the current world:
// scene.PushOnLayer("pause", room.Layer("menus")). Without DrawBelow in the
// scene's options, nothing on lower layers is drawn while it is open.
//
// +script:export:ns=scene,name=PushOnLayer
func scenePushOnLayer(ctx *game.Context, name string, layer int) error {
	l, err := renderLayer(layer)
	if err != nil {
		return err
	}
	s, err := sceneByName(ctx, name)
	if err != nil {
		return err
	}
	ctx.Engine.PushOnLayer(s, l)
	return nil
}

// sceneReplaceOnLayer is Replace for a scene that draws from a render layer
// on, as PushOnLayer does.
//
// +script:export:ns=scene,name=ReplaceOnLayer
func sceneReplaceOnLayer(ctx *game.Context, name string, layer int) error {
	l, err := renderLayer(layer)
	if err != nil {
		return err
	}
	s, err := sceneByName(ctx, name)
	if err != nil {
		return err
	}
	if len(ctx.Engine.Scenes()) == 1 {
		return errors.New("only the root scene is on the stack")
	}
	ctx.Engine.ReplaceOnLayer(s, l)
	return nil
}

// sceneLayer returns the render layer PushOnLayer or ReplaceOnLayer opened the
// scene of the running script on, to put what the scene spawns there:
// prefab.SpawnOnLayer(menu, scene.Layer()). It is an error in a scene that was
// opened without a layer.
//
// +script:export:ns=scene,name=Layer
func sceneLayer(ctx *game.Context) (int, error) {
	l, ok := ctx.Scene.Layer()
	if !ok {
		return 0, fmt.Errorf("scene %q was not opened on a layer: use scene.PushOnLayer", ctx.Scene.Name())
	}
	return int(l), nil
}
