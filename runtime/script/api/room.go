package api

import (
	"errors"
	"fmt"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/room"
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
// both negative keep the transition's own durations, one negative is zero).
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
// placing travelers on the spawn point named spawn. Another world than the
// current one starts empty: everything of the old one is deleted, the hero
// too, and the new world's script or its default room brings a hero. Scenes
// above the rooms' scene, such as a pause menu, close. It returns false when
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

// roomRestartWorld leaves the current world and enters it again, as if the game
// came from another one: everything in it is deleted, the world's script runs
// its Leave and its Enter, and the travelers arrive in room id ("" is the
// default room) on the spawn point named spawn. Variables of script libraries
// keep their values. It returns false when a transition is already running,
// and before the first world.
//
// +script:export:ns=room,name=RestartWorld
func roomRestartWorld(ctx *game.Context, id, spawn string) (bool, error) {
	r, err := rooms(ctx)
	if err != nil {
		return false, err
	}
	return r.RestartWorld(id, spawn), nil
}

// roomForget makes every room forget what its objects with a Remember component
// were like, for a new game. The rooms that are loaded do not save their state
// until they load again.
//
// +script:export:ns=room,name=Forget
func roomForget(ctx *game.Context) error {
	r, err := rooms(ctx)
	if err != nil {
		return err
	}
	r.Forget()
	return nil
}

// roomForgetRoom is Forget for the room id of the current world.
//
// +script:export:ns=room,name=ForgetRoom
func roomForgetRoom(ctx *game.Context, id string) error {
	r, err := rooms(ctx)
	if err != nil {
		return err
	}
	r.ForgetRoom(id)
	return nil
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

// checkLayer returns an error when the current world has no layer id.
func checkLayer(ctx *game.Context, id string) error {
	if ctx.Engine.WorldLayers().Len() == 0 {
		return errors.New("no world is loaded")
	}
	if _, ok := ctx.Engine.WorldLayers().Index(id); !ok {
		return fmt.Errorf("the world has no layer %q", id)
	}
	return nil
}

// roomLayer returns the first of the 100 render layers of the layer id of the
// current world, for an object a script spawns:
// ParticleEmitter{Layer: room.Layer("lights")}. Add 1 to 99 to order objects
// within it. Look it up when you spawn, because another world has its layers
// in other places. An unknown layer, or no world, is an error.
//
// +script:export:ns=room,name=Layer
func roomLayer(ctx *game.Context, id string) (int, error) {
	if err := checkLayer(ctx, id); err != nil {
		return 0, err
	}
	return int(ctx.Engine.WorldLayers().Base(id)), nil
}

// checkLayerEffect returns an error when the current world has no layer id
// or the layer has no effect.
func checkLayerEffect(ctx *game.Context, id string) error {
	if err := checkLayer(ctx, id); err != nil {
		return err
	}
	if _, ok := ctx.Engine.WorldLayerGroup(id); !ok {
		return fmt.Errorf("layer %q has no effect in the world file", id)
	}
	return nil
}

// checkParam returns an error when i is not a number of a shader's Params.
func checkParam(i int) error {
	if i < 0 || i > 3 {
		return fmt.Errorf("param %d is not in 0..3 (Params.x to Params.w)", i)
	}
	return nil
}

// roomSetLayerParam sets number i of the Params the shader of a layer's
// effect reads: 0 is Params.x, 3 is Params.w. It is the world's value: it
// stays while the world does, across its rooms, and starts from the world file
// again with another world. A room with Params of its own for the layer keeps
// showing those. An unknown layer, a layer without an effect, or no world,
// is an error.
//
// +script:export:ns=room,name=SetLayerParam
func roomSetLayerParam(ctx *game.Context, id string, i int, v float32) error {
	if err := errors.Join(checkLayerEffect(ctx, id), checkParam(i)); err != nil {
		return err
	}
	ctx.Engine.SetWorldLayerParam(id, i, v)
	return nil
}

// roomLayerParam returns number i (0 to 3) of the Params SetLayerParam sets,
// to ease from the value it has: the world's, also in a room that shows its
// own. The errors are SetLayerParam's.
//
// +script:export:ns=room,name=LayerParam
func roomLayerParam(ctx *game.Context, id string, i int) (float32, error) {
	if err := errors.Join(checkLayerEffect(ctx, id), checkParam(i)); err != nil {
		return 0, err
	}
	return ctx.Engine.WorldLayerParam(id, i), nil
}

// roomSetLayerClear sets the color a layer with an effect starts from in
// every frame, such as the ambient light of a light map; a zero alpha is
// transparent. It is the world's value as SetLayerParam's is, with the same
// errors.
//
// +script:export:ns=room,name=SetLayerClear
func roomSetLayerClear(ctx *game.Context, id string, c gfx.Color) error {
	if err := checkLayerEffect(ctx, id); err != nil {
		return err
	}
	ctx.Engine.SetWorldLayerClear(id, c)
	return nil
}

// roomLayerClear returns the color SetLayerClear sets: the world's, also in
// a room that shows its own. The errors are SetLayerParam's.
//
// +script:export:ns=room,name=LayerClear
func roomLayerClear(ctx *game.Context, id string) (gfx.Color, error) {
	if err := checkLayerEffect(ctx, id); err != nil {
		return 0, err
	}
	return ctx.Engine.WorldLayerClear(id), nil
}

// roomSetLayerGlow sets the strength of the glow of a layer with an effect; 0 is
// none. An effect without a glow in the world file glows with the default
// threshold and radius. It is the world's value as SetLayerParam's is, with
// the same errors.
//
// +script:export:ns=room,name=SetLayerGlow
func roomSetLayerGlow(ctx *game.Context, id string, strength float32) error {
	if err := checkLayerEffect(ctx, id); err != nil {
		return err
	}
	ctx.Engine.SetWorldLayerGlow(id, strength)
	return nil
}

// roomLayerGlow returns the strength SetLayerGlow sets: the world's, also in a
// room that shows its own. The errors are SetLayerParam's.
//
// +script:export:ns=room,name=LayerGlow
func roomLayerGlow(ctx *game.Context, id string) (float32, error) {
	if err := checkLayerEffect(ctx, id); err != nil {
		return 0, err
	}
	return ctx.Engine.WorldLayerGlow(id), nil
}

// checkOwnEffect returns an error when the current world has no layer id or
// the layer shows no effect in the active room.
func checkOwnEffect(ctx *game.Context, id string) error {
	if err := checkLayer(ctx, id); err != nil {
		return err
	}
	if !ctx.Engine.RoomLayerEffect(id) {
		return fmt.Errorf("layer %q has no effect in the active room", id)
	}
	return nil
}

// roomSetOwnLayerParam sets number i of the Params the shader of a layer's
// effect reads (0 is Params.x, 3 is Params.w) for the active room only,
// such as a storm that grows in one room. The effect may be the room's own or
// the world's. The change is gone when another room becomes the active one;
// SetLayerParam changes the world's value instead. An unknown layer, a
// layer without an effect in the room, or no world, is an error.
//
// +script:export:ns=room,name=SetOwnLayerParam
func roomSetOwnLayerParam(ctx *game.Context, id string, i int, v float32) error {
	if err := errors.Join(checkOwnEffect(ctx, id), checkParam(i)); err != nil {
		return err
	}
	ctx.Engine.SetRoomLayerParam(id, i, v)
	return nil
}

// roomOwnLayerParam returns number i (0 to 3) of the Params the active room
// shows, to ease from it with SetOwnLayerParam. The errors are
// SetOwnLayerParam's.
//
// +script:export:ns=room,name=OwnLayerParam
func roomOwnLayerParam(ctx *game.Context, id string, i int) (float32, error) {
	if err := errors.Join(checkOwnEffect(ctx, id), checkParam(i)); err != nil {
		return 0, err
	}
	return ctx.Engine.RoomLayerParam(id, i), nil
}

// roomSetOwnLayerClear sets the color a layer starts from in every frame,
// for the active room only; a zero alpha is transparent. It lasts as long as
// SetOwnLayerParam's change, with the same errors.
//
// +script:export:ns=room,name=SetOwnLayerClear
func roomSetOwnLayerClear(ctx *game.Context, id string, c gfx.Color) error {
	if err := checkOwnEffect(ctx, id); err != nil {
		return err
	}
	ctx.Engine.SetRoomLayerClear(id, c)
	return nil
}

// roomOwnLayerClear returns the color the active room shows. The errors are
// SetOwnLayerParam's.
//
// +script:export:ns=room,name=OwnLayerClear
func roomOwnLayerClear(ctx *game.Context, id string) (gfx.Color, error) {
	if err := checkOwnEffect(ctx, id); err != nil {
		return 0, err
	}
	return ctx.Engine.RoomLayerClear(id), nil
}

// roomSetOwnLayerGlow sets the strength of the glow of a layer for the active
// room only; 0 is none. It lasts as long as SetOwnLayerParam's change, with
// the same errors.
//
// +script:export:ns=room,name=SetOwnLayerGlow
func roomSetOwnLayerGlow(ctx *game.Context, id string, strength float32) error {
	if err := checkOwnEffect(ctx, id); err != nil {
		return err
	}
	ctx.Engine.SetRoomLayerGlow(id, strength)
	return nil
}

// roomOwnLayerGlow returns the strength of the glow the active room shows, to
// ease from it. The errors are SetOwnLayerParam's.
//
// +script:export:ns=room,name=OwnLayerGlow
func roomOwnLayerGlow(ctx *game.Context, id string) (float32, error) {
	if err := checkOwnEffect(ctx, id); err != nil {
		return 0, err
	}
	return ctx.Engine.RoomLayerGlow(id), nil
}

// roomResetLayer takes back what the game changed on a layer: its visibility
// and its effect are the world file's again, in the active room too. An unknown layer, or no world,
// is an error.
//
// +script:export:ns=room,name=ResetLayer
func roomResetLayer(ctx *game.Context, id string) error {
	if err := checkLayer(ctx, id); err != nil {
		return err
	}
	ctx.Engine.ResetWorldLayer(id)
	return nil
}

// roomSetLayerVisible shows or hides the layer id of the current world
// (Engine.SetWorldLayerVisible): its tiles and objects alike. The world
// file's "visible" is the start value. An unknown layer, or no world, is an
// error.
//
// +script:export:ns=room,name=SetLayerVisible
func roomSetLayerVisible(ctx *game.Context, id string, on bool) error {
	if err := checkLayer(ctx, id); err != nil {
		return err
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
