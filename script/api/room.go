package api

import (
	"errors"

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

// roomGoTo starts the transition to the room id, placing the travelers on
// the spawn point named spawn, with the default transition; it returns
// false when a transition runs already (room.Rooms.GoTo). Errors of the
// transition go to room.Config.OnError.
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
// previous one, as long as the room.Entered event is readable: a script in
// StageSimulate sees it once, in the tick after the swap.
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
