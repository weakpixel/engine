package worldmap

import (
	"slices"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// effectValues are the two options of a layer's effect that a room can
// override and game code changes one by one.
type effectValues struct {
	clear  gfx.Color
	params [4]float32
}

// effectOverride is what a room sets of them.
type effectOverride struct {
	effectValues
	hasClear, hasParams bool
}

// valuesOf returns the values a checked effect of a file starts with.
func valuesOf(fx *worldfile.Effect) effectValues {
	return effectValues{clear: colorOf(fx.Clear), params: fx.Params}
}

// colorOf converts a checked color of a file.
func colorOf(code string) gfx.Color {
	c, _ := worldfile.ParseColor(code)
	return gfx.RGBA(c.R, c.G, c.B, c.A)
}

// overrideOf converts a room's checked entry.
func overrideOf(r worldfile.RoomEffect) effectOverride {
	var o effectOverride
	if r.Clear != "" {
		o.clear, o.hasClear = colorOf(r.Clear), true
	}
	if r.Params != nil {
		o.params, o.hasParams = *r.Params, true
	}
	return o
}

// values returns what shows: the room's where it sets something, else the
// world's.
func (fx *effectGroup) values() effectValues {
	v := fx.world
	if fx.room.hasClear {
		v.clear = fx.room.clear
	}
	if fx.room.hasParams {
		v.params = fx.room.params
	}
	return v
}

// show writes the values that changed since the last show into the group. A
// value that did not change is left alone, so what a game set through
// render.GroupConfig.Set lasts until a room or a setter replaces it.
func (in *Installed) show(fx *effectGroup) {
	v := fx.values()
	in.write(fx, v, v.clear != fx.shown.clear, v.params != fx.shown.params)
}

// write puts the clear color and the params of v into the group, each if
// asked to.
func (in *Installed) write(fx *effectGroup, v effectValues, clear, params bool) {
	if !clear && !params {
		return
	}
	o := in.groups.Options(fx.id)
	if clear {
		o.Clear = render.ClearColor(v.clear)
	}
	if params {
		o.Params = v.params
	}
	in.groups.Set(fx.id, o)
	fx.shown = v
}

// effect returns the installed effect of the layer id, nil for an unknown
// id and a layer without an effect.
func (in *Installed) effect(id string) *effectGroup {
	i, ok := in.table.Index(id)
	if !ok {
		return nil
	}
	return in.effectAt(i)
}

// effectAt returns the installed effect of layer i, or nil.
func (in *Installed) effectAt(i int) *effectGroup {
	for k := range in.effects {
		if in.effects[k].layer == i {
			return &in.effects[k]
		}
	}
	return nil
}

// SetRoom shows the effect values of the active room: effects is its
// [worldfile.Room.Effects], checked, and nil when no room overrides
// anything. They go over the world's values, field by field, and
// [Installed.SetParam] and [Installed.SetClear] do not change them. It
// allocates nothing.
func (in *Installed) SetRoom(effects map[string]worldfile.RoomEffect) {
	for k := range in.effects {
		fx := &in.effects[k]
		fx.room = overrideOf(effects[in.table.ids[fx.layer]])
		in.show(fx)
	}
}

// SetParam sets number i (0 to 3) of the world's Params of the layer id's
// effect. A room that overrides them ([Installed.SetRoom]) keeps showing its
// own. It reports false, and changes nothing, for an unknown id and a layer
// without an effect.
func (in *Installed) SetParam(id string, i int, v float32) bool {
	fx := in.effect(id)
	if fx == nil {
		return false
	}
	fx.world.params[i] = v
	in.write(fx, fx.values(), false, true)
	return true
}

// Param returns the number that [Installed.SetParam] sets; false for an
// unknown id and a layer without an effect.
func (in *Installed) Param(id string, i int) (float32, bool) {
	fx := in.effect(id)
	if fx == nil {
		return 0, false
	}
	return fx.world.params[i], true
}

// SetClear is [Installed.SetParam] for the color the layer starts from in
// every frame; a zero alpha is transparent.
func (in *Installed) SetClear(id string, c gfx.Color) bool {
	fx := in.effect(id)
	if fx == nil {
		return false
	}
	fx.world.clear = c
	in.write(fx, fx.values(), true, false)
	return true
}

// Clear returns the color that [Installed.SetClear] sets; false for an
// unknown id and a layer without an effect.
func (in *Installed) Clear(id string) (gfx.Color, bool) {
	fx := in.effect(id)
	if fx == nil {
		return 0, false
	}
	return fx.world.clear, true
}

// Reset takes back what the game changed: every layer's visibility and
// every effect's options are the file's again, under the active room's
// values. After Uninstall it does nothing.
func (in *Installed) Reset() {
	for i := range in.bands {
		in.resetVisible(i)
	}
	for k := range in.effects {
		in.start(&in.effects[k])
	}
}

// ResetLayer is [Installed.Reset] for the layer id alone. It reports false
// for an unknown id.
func (in *Installed) ResetLayer(id string) bool {
	i, ok := in.table.Index(id)
	if !ok {
		return false
	}
	if i < in.bands {
		in.resetVisible(i)
	}
	if fx := in.effectAt(i); fx != nil {
		in.start(fx)
	}
	return true
}

func (in *Installed) resetVisible(i int) {
	setHidden(in.layers, in.table.band(i), slices.Contains(in.hidden, i))
}

// start gives the group the file's options, and the active room's values
// over them.
func (in *Installed) start(fx *effectGroup) {
	in.groups.Set(fx.id, fx.start)
	fx.world, fx.shown = fx.file, fx.file
	in.show(fx)
}
