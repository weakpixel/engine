package game

import (
	"fmt"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/worldmap"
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

// ResetWorldLayer is [Engine.ResetWorldLayers] for the layer id alone. It
// panics with `game: ResetWorldLayer: unknown layer "<id>"` when no world is
// installed or it has no layer id.
func (e *Engine) ResetWorldLayer(id string) {
	knownLayer(e.worldLayers(), "ResetWorldLayer", id).ResetLayer(id)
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

// ResetScreenLayer is [Engine.ResetScreenLayers] for the layer id alone. It
// panics with `game: ResetScreenLayer: unknown layer "<id>"` for an id the
// game does not have.
func (e *Engine) ResetScreenLayer(id string) {
	knownLayer(e.screenLayers, "ResetScreenLayer", id).ResetLayer(id)
}
