package game

import (
	"fmt"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/runtime/worldmap"
)

// This file changes the effects of world layers and screen layers while the
// game runs. Both are a [worldmap.Installed].

// effectLayer returns the installed layers in, after checking that the layer
// id has an effect. It panics as method of the engine; in is nil when no
// world is installed.
func effectLayer(in *worldmap.Installed, method, id string) *worldmap.Installed {
	in = knownLayer(in, method, id)
	if _, ok := in.Group(id); !ok {
		panic(fmt.Sprintf("game: %s: layer %q has no effect", method, id))
	}
	return in
}

// knownLayer is effectLayer for a layer with or without an effect.
func knownLayer(in *worldmap.Installed, method, id string) *worldmap.Installed {
	if in != nil {
		if _, ok := in.Table().Index(id); ok {
			return in
		}
	}
	panic(fmt.Sprintf("game: %s: unknown layer %q", method, id))
}

func checkParam(method string, i int) {
	if i < 0 || i > 3 {
		panic(fmt.Sprintf("game: %s: param %d is not in 0..3", method, i))
	}
}

// worldLayers returns the installed world's layers, nil without one.
func (e *Engine) worldLayers() *worldmap.Installed {
	if e.installed == nil {
		return nil
	}
	return e.installed.in
}

// SetWorldLayerParam sets number i of the Params that the shader of the
// effect of the installed world's layer id reads: 0 is Params.x, 3 is
// Params.w. It is the world's value: it lasts across the rooms of the world,
// until another world installs or a hot reload changes the layer's "effect".
// A room with Params of its own for the layer ("effects" in the world file)
// keeps showing those while it is the active one. It allocates nothing.
//
// It panics with `game: SetWorldLayerParam: ` and `unknown layer "<id>"`
// (also when no world is installed), `layer "<id>" has no effect`, or
// `param <i> is not in 0..3`.
func (e *Engine) SetWorldLayerParam(id string, i int, v float32) {
	const method = "SetWorldLayerParam"
	in := effectLayer(e.worldLayers(), method, id)
	checkParam(method, i)
	in.SetParam(id, i, v)
}

// WorldLayerParam returns the number [Engine.SetWorldLayerParam] sets, to
// ease from it: the world's value, also in a room that shows its own. It
// panics as SetWorldLayerParam does.
func (e *Engine) WorldLayerParam(id string, i int) float32 {
	const method = "WorldLayerParam"
	in := effectLayer(e.worldLayers(), method, id)
	checkParam(method, i)
	v, _ := in.Param(id, i)
	return v
}

// SetWorldLayerClear sets the color that the installed world's layer id
// starts from in every frame, such as the ambient light of a light map; a
// zero alpha is transparent. It is the world's value, as
// [Engine.SetWorldLayerParam]'s is, and panics as that does.
func (e *Engine) SetWorldLayerClear(id string, c gfx.Color) {
	effectLayer(e.worldLayers(), "SetWorldLayerClear", id).SetClear(id, c)
}

// WorldLayerClear returns the color [Engine.SetWorldLayerClear] sets: the
// world's value, also in a room that shows its own. It panics as
// SetWorldLayerParam does.
func (e *Engine) WorldLayerClear(id string) gfx.Color {
	c, _ := effectLayer(e.worldLayers(), "WorldLayerClear", id).Clear(id)
	return c
}

// SetWorldLayerGlow sets the strength of the glow of the installed world's
// layer id; 0 is none. An effect without "glow" in the world file glows with
// the default threshold and radius. It is the world's value, as
// [Engine.SetWorldLayerParam]'s is, and panics as that does.
func (e *Engine) SetWorldLayerGlow(id string, strength float32) {
	effectLayer(e.worldLayers(), "SetWorldLayerGlow", id).SetGlow(id, strength)
}

// WorldLayerGlow returns the strength [Engine.SetWorldLayerGlow] sets: the
// world's value, also in a room that shows its own. It panics as
// SetWorldLayerParam does.
func (e *Engine) WorldLayerGlow(id string) float32 {
	v, _ := effectLayer(e.worldLayers(), "WorldLayerGlow", id).Glow(id)
	return v
}

// roomEffectLayer returns the installed world's layers, after checking that
// the layer id shows an effect in the active room. It panics as method.
func (e *Engine) roomEffectLayer(method, id string) *worldmap.Installed {
	in := knownLayer(e.worldLayers(), method, id)
	if _, ok := in.RoomClear(id); !ok {
		panic(fmt.Sprintf("game: %s: layer %q has no effect in the active room", method, id))
	}
	return in
}

// SetRoomLayerParam sets number i of the Params that the shader of the
// installed world's layer id reads in the active room: 0 is Params.x, 3 is
// Params.w. The effect may be the room's own or the world's. Only this room
// shows the change, and only until another room becomes the active one or this
// one starts again ([Engine.ApplyRoomEffects]); a hot reload that changes the
// room's entry for the layer and [Engine.ResetWorldLayer] take it back too.
// It allocates nothing.
//
// It panics with `game: SetRoomLayerParam: ` and `unknown layer "<id>"` (also
// when no world is installed), `layer "<id>" has no effect in the active
// room`, or `param <i> is not in 0..3`.
func (e *Engine) SetRoomLayerParam(id string, i int, v float32) {
	const method = "SetRoomLayerParam"
	in := e.roomEffectLayer(method, id)
	checkParam(method, i)
	in.SetRoomParam(id, i, v)
}

// RoomLayerParam returns the number [Engine.SetRoomLayerParam] sets, to ease
// from it: what the active room shows. It panics as SetRoomLayerParam does.
func (e *Engine) RoomLayerParam(id string, i int) float32 {
	const method = "RoomLayerParam"
	in := e.roomEffectLayer(method, id)
	checkParam(method, i)
	v, _ := in.RoomParam(id, i)
	return v
}

// SetRoomLayerClear is [Engine.SetRoomLayerParam] for the color that the
// layer starts from in every frame; a zero alpha is transparent.
func (e *Engine) SetRoomLayerClear(id string, c gfx.Color) {
	e.roomEffectLayer("SetRoomLayerClear", id).SetRoomClear(id, c)
}

// RoomLayerClear returns the color [Engine.SetRoomLayerClear] sets: what the
// active room shows. It panics as SetRoomLayerParam does.
func (e *Engine) RoomLayerClear(id string) gfx.Color {
	c, _ := e.roomEffectLayer("RoomLayerClear", id).RoomClear(id)
	return c
}

// RoomLayerEffect reports whether the installed world's layer id shows an
// effect in the active room, the room's own or the world's; false without a
// world and for an unknown id. The methods for the room's value panic
// without one.
func (e *Engine) RoomLayerEffect(id string) bool {
	in := e.worldLayers()
	if in == nil {
		return false
	}
	_, ok := in.RoomClear(id)
	return ok
}

// ResetWorldLayer is [Engine.ResetWorldLayers] for the layer id alone. It
// panics with `game: ResetWorldLayer: unknown layer "<id>"` when no world is
// installed or it has no layer id.
func (e *Engine) ResetWorldLayer(id string) {
	knownLayer(e.worldLayers(), "ResetWorldLayer", id).ResetLayer(id)
}

// SetRoomLayerGlow is [Engine.SetRoomLayerParam] for the strength of the
// layer's glow; 0 is none.
func (e *Engine) SetRoomLayerGlow(id string, strength float32) {
	e.roomEffectLayer("SetRoomLayerGlow", id).SetRoomGlow(id, strength)
}

// RoomLayerGlow returns the strength [Engine.SetRoomLayerGlow] sets: what the
// active room shows. It panics as SetRoomLayerParam does.
func (e *Engine) RoomLayerGlow(id string) float32 {
	v, _ := e.roomEffectLayer("RoomLayerGlow", id).RoomGlow(id)
	return v
}

// SetScreenLayerParam sets number i (0 to 3) of the Params that the shader
// of the effect of the screen layer id reads, until it is set again. It
// allocates nothing.
//
// It panics with `game: SetScreenLayerParam: ` and `unknown layer "<id>"`,
// `layer "<id>" has no effect`, or `param <i> is not in 0..3`.
func (e *Engine) SetScreenLayerParam(id string, i int, v float32) {
	const method = "SetScreenLayerParam"
	in := effectLayer(e.screenLayers, method, id)
	checkParam(method, i)
	in.SetParam(id, i, v)
}

// ScreenLayerParam returns the number [Engine.SetScreenLayerParam] sets. It
// panics as that does.
func (e *Engine) ScreenLayerParam(id string, i int) float32 {
	const method = "ScreenLayerParam"
	in := effectLayer(e.screenLayers, method, id)
	checkParam(method, i)
	v, _ := in.Param(id, i)
	return v
}

// SetScreenLayerClear sets the color that the screen layer id starts from in
// every frame, until it is set again; a zero alpha is transparent. It panics
// as [Engine.SetScreenLayerParam] does.
func (e *Engine) SetScreenLayerClear(id string, c gfx.Color) {
	effectLayer(e.screenLayers, "SetScreenLayerClear", id).SetClear(id, c)
}

// ScreenLayerClear returns the color [Engine.SetScreenLayerClear] sets. It
// panics as SetScreenLayerParam does.
func (e *Engine) ScreenLayerClear(id string) gfx.Color {
	c, _ := effectLayer(e.screenLayers, "ScreenLayerClear", id).Clear(id)
	return c
}

// SetScreenLayerGlow sets the strength of the glow of the screen layer id,
// until it is set again; 0 is none. It panics as [Engine.SetScreenLayerParam]
// does.
func (e *Engine) SetScreenLayerGlow(id string, strength float32) {
	effectLayer(e.screenLayers, "SetScreenLayerGlow", id).SetGlow(id, strength)
}

// ScreenLayerGlow returns the strength [Engine.SetScreenLayerGlow] sets. It
// panics as SetScreenLayerParam does.
func (e *Engine) ScreenLayerGlow(id string) float32 {
	v, _ := effectLayer(e.screenLayers, "ScreenLayerGlow", id).Glow(id)
	return v
}

// ResetScreenLayer is [Engine.ResetScreenLayers] for the layer id alone. It
// panics with `game: ResetScreenLayer: unknown layer "<id>"` for an id the
// game does not have.
func (e *Engine) ResetScreenLayer(id string) {
	knownLayer(e.screenLayers, "ResetScreenLayer", id).ResetLayer(id)
}
