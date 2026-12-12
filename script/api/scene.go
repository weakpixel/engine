package api

import (
	"errors"
	"fmt"

	"github.com/weakpixel/engine/game"
)

// sceneByName returns the scene added under name with game.Engine.AddScene.
func sceneByName(ctx *game.Context, name string) (*game.Scene, error) {
	s := ctx.Engine.Scene(name)
	if s == nil {
		return nil, fmt.Errorf("no scene %q: add it with Engine.AddScene", name)
	}
	return s, nil
}

// scenePush queues pushing the scene added under name, as
// game.Engine.Push: the change applies at the start of the next Update.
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
// name, as game.Engine.Replace.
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

// scenePop queues popping the top scene, as game.Engine.Pop. It fails
// when only the root is on the stack (a push queued in the same tick does
// not count).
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
