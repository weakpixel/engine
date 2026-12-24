package api

import (
	"errors"
	"fmt"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/room"
)

// rooms returns the director room.Install set up.
func rooms(ctx *game.Context) (*room.Rooms, error) {
	r := ecs.GetResourceOrNil[room.Rooms](ctx.World)
	if r == nil {
		return nil, errors.New("rooms are not installed (room.Install)")
	}
	return r, nil
}

// roomGoTo starts the default transition to room id, placing travelers on
// the spawn point named spawn. It returns false when a transition is
// already running.
//
// +script:export:ns=room,name=GoTo
func roomGoTo(ctx *game.Context, id, spawn string) (bool, error) {
	r, err := rooms(ctx)
	if err != nil {
		return false, err
	}
	return r.GoTo(id, spawn), nil
}

// roomGoToWith is GoTo with the transition named transition ("" for the
// default) and the seconds of covering and uncovering (zero is instant;
// both negative keep the default durations, one negative is zero).
//
// +script:export:ns=room,name=GoToWith
func roomGoToWith(ctx *game.Context, id, spawn, transition string, out, in float32) (bool, error) {
	r, err := rooms(ctx)
	if err != nil {
		return false, err
	}
	opts := make([]room.Option, 0, 2)
	if transition != "" {
		opts = append(opts, room.With(transition))
	}
	if out >= 0 || in >= 0 {
		opts = append(opts, room.Seconds(max(out, 0), max(in, 0)))
	}
	return r.GoTo(id, spawn, opts...), nil
}

// roomRoom returns the id of the current room, "" before the first.
//
// +script:export:ns=room,name=Room
func roomRoom(ctx *game.Context) (string, error) {
	r, err := rooms(ctx)
	if err != nil {
		return "", err
	}
	return r.Room(), nil
}

// roomBusy reports whether a transition runs.
//
// +script:export:ns=room,name=Busy
func roomBusy(ctx *game.Context) (bool, error) {
	r, err := rooms(ctx)
	if err != nil {
		return false, err
	}
	return r.Busy(), nil
}

// roomJustEntered reports whether a room was entered in this tick or the
// previous one. A script in StageSimulate sees it once, in the tick after
// the swap.
//
// +script:export:ns=room,name=JustEntered
func roomJustEntered(ctx *game.Context) (bool, error) {
	r, err := rooms(ctx)
	if err != nil {
		return false, err
	}
	at, ok := r.EnteredTick()
	now := ctx.Engine.Tick()
	return ok && (now == at || now == at+1), nil
}

// roomScrolled reports whether the hero came into the current room across an
// open border, without a transition.
//
// +script:export:ns=room,name=Scrolled
func roomScrolled(ctx *game.Context) (bool, error) {
	r, err := rooms(ctx)
	if err != nil {
		return false, err
	}
	return r.Scrolled(), nil
}

// roomGoToWorld starts the default transition to room id of the
// world document world ("caves.world.json"; id "" is its default room),
// placing travelers on the spawn point named spawn. It returns false when
// a transition is already running.
//
// +script:export:ns=room,name=GoToWorld
func roomGoToWorld(ctx *game.Context, world, id, spawn string) (bool, error) {
	r, err := rooms(ctx)
	if err != nil {
		return false, err
	}
	return r.GoTo(id, spawn, room.InWorld(world)), nil
}

// roomWorld returns the world key of the current room, "" before the first.
//
// +script:export:ns=room,name=World
func roomWorld(ctx *game.Context) (string, error) {
	r, err := rooms(ctx)
	if err != nil {
		return "", err
	}
	return r.World(), nil
}

// roomSetLayerVisible shows or hides the layer id of the current world
// (Engine.SetWorldLayerVisible): its tiles and objects alike. The world
// file's "visible" is the start value. An unknown layer, or no world, is an
// error.
//
// +script:export:ns=room,name=SetLayerVisible
func roomSetLayerVisible(ctx *game.Context, id string, on bool) error {
	if ctx.Engine.WorldLayers().Len() == 0 {
		return errors.New("no world is loaded")
	}
	if _, ok := ctx.Engine.WorldLayers().Index(id); !ok {
		return fmt.Errorf("the world has no layer %q", id)
	}
	ctx.Engine.SetWorldLayerVisible(id, on)
	return nil
}

// roomLayerVisible reports whether the game shows the layer id of the
// current world; false for an unknown layer or no world.
//
// +script:export:ns=room,name=LayerVisible
func roomLayerVisible(ctx *game.Context, id string) bool {
	return ctx.Engine.WorldLayerVisible(id)
}
