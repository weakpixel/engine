package worldmap

import (
	"slices"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// look is what a layer's effect looks like: the options of its group but the
// range. The zero look is an effect that changes nothing.
type look struct {
	// off is a layer without an effect; the rest is zero then.
	off         bool
	shader      gfx.ShaderHandle
	params      [4]float32
	blend       render.Blend
	clear       gfx.Color
	sampleBelow bool
	// glow has a strength of 0 for none.
	glow render.Glow
}

// lookOf returns the look of a checked effect, whose shader is loaded as
// shader; nil is no effect.
func lookOf(fx *worldfile.Effect, shader gfx.ShaderHandle) look {
	if fx == nil {
		return look{off: true}
	}
	return look{shader: shader, params: fx.Params, blend: blendOf(fx.Blend), clear: colorOf(fx.Clear),
		sampleBelow: fx.SampleBelow, glow: glowOf(fx.Glow)}
}

// glowOf returns the checked glow g. None is the default one without
// strength, so that a strength the game sets shows a sensible glow.
func glowOf(g *worldfile.Glow) render.Glow {
	if g == nil {
		none := worldfile.DefaultGlow
		none.Strength = 0
		g = &none
	}
	return render.Glow(*g)
}

// options returns the group options of l over the render layers from..to.
func (l look) options(from, to int16) render.GroupOptions {
	if l.glow.Strength <= 0 {
		l.glow = render.Glow{}
	}
	return render.GroupOptions{
		From: from, To: to,
		Off:         l.off,
		Shader:      l.shader,
		Params:      l.params,
		Blend:       l.blend,
		Clear:       render.ClearColor(l.clear),
		SampleBelow: l.sampleBelow,
		Glow:        l.glow,
	}
}

// colorOf converts a checked color of a file.
func colorOf(code string) gfx.Color {
	c, _ := worldfile.ParseColor(code)
	return gfx.RGBA(c.R, c.G, c.B, c.A)
}

// override is what a room sets of a look: the fields of over that has names.
type override struct {
	over look
	has  struct{ shader, params, blend, clear, sampleBelow, glow bool }
}

// overrideOf converts a room's checked entry. A shader that did not load is
// none.
func overrideOf(r worldfile.RoomEffect, shaders map[string]gfx.ShaderHandle) override {
	var o override
	o.over.off = r.Off
	if r.Shader != nil {
		o.over.shader, o.has.shader = shaders[*r.Shader], true
	}
	if r.Params != nil {
		o.over.params, o.has.params = *r.Params, true
	}
	if r.Blend != "" {
		o.over.blend, o.has.blend = blendOf(r.Blend), true
	}
	if r.Clear != "" {
		o.over.clear, o.has.clear = colorOf(r.Clear), true
	}
	if r.SampleBelow != nil {
		o.over.sampleBelow, o.has.sampleBelow = *r.SampleBelow, true
	}
	if r.Glow != nil {
		o.over.glow, o.has.glow = glowOf(r.Glow), true
	}
	return o
}

// apply returns l under o.
func (o *override) apply(l look) look {
	switch {
	case o.over.off:
		return look{off: true}
	case *o == override{}:
		return l
	}
	if l.off {
		l.glow = glowOf(nil)
	}
	l.off = false
	if o.has.shader {
		// The params below are for another shader.
		l.shader, l.params = o.over.shader, [4]float32{}
	}
	if o.has.params {
		l.params = o.over.params
	}
	if o.has.blend {
		l.blend = o.over.blend
	}
	if o.has.clear {
		l.clear = o.over.clear
	}
	if o.has.sampleBelow {
		l.sampleBelow = o.over.sampleBelow
	}
	if o.has.glow {
		l.glow = o.over.glow
	}
	return l
}

// effectGroup is the layer group of one layer's effect. What it shows is
// world, under what the active room sets (room), under what the game changed
// in that room (code).
type effectGroup struct {
	layer    int
	from, to int16
	id       render.GroupID
	// file is the world's effect in the file, off without one; world is what
	// the game made of it.
	file, world look
	room, code  override
	// shadeEmpty runs the shader also while nothing is on the layer.
	shadeEmpty bool
	// ease is on its way to what the active room shows.
	ease ease
	// shown is what the group last got.
	shown look
}

// newEffectGroup returns the effect fx of layer i, nil for none in the
// world, over the render layers from..to, before its group is added.
func newEffectGroup(i int, fx *worldfile.Effect, from, to int16, shader gfx.ShaderHandle) effectGroup {
	l := lookOf(fx, shader)
	return effectGroup{layer: i, from: from, to: to, file: l, world: l, shown: l}
}

// sameLayers reports whether o is the effect of the same layer and covers the
// same render layers.
func (fx effectGroup) sameLayers(o effectGroup) bool {
	return fx.layer == o.layer && fx.from == o.from && fx.to == o.to
}

func (fx *effectGroup) options(l look) render.GroupOptions {
	o := l.options(fx.from, fx.to)
	o.ShadeEmpty = fx.shadeEmpty
	return o
}

// look returns what the layer shall show; shown is on its way there while
// fx.ease runs.
func (fx *effectGroup) look() look {
	l := fx.room.apply(fx.world)
	if l.off {
		return l
	}
	return fx.code.apply(l)
}

// show writes what changed since the last show into the group. An option
// that did not change is left alone, so what a game set through
// render.GroupConfig.Set lasts until a room or a setter replaces it.
func (in *Installed) show(fx *effectGroup) {
	l := fx.ease.step(fx.look())
	if l == fx.shown {
		return
	}
	o, to, was := in.groups.Options(fx.id), fx.options(l), fx.shown
	o.Off = l.off
	if l.shader != was.shader {
		o.Shader = to.Shader
	}
	if l.params != was.params {
		o.Params = to.Params
	}
	if l.blend != was.blend {
		o.Blend = to.Blend
	}
	if l.clear != was.clear {
		o.Clear = to.Clear
	}
	if l.sampleBelow != was.sampleBelow {
		o.SampleBelow = to.SampleBelow
	}
	if l.glow != was.glow {
		o.Glow = to.Glow
	}
	in.groups.Set(fx.id, o)
	fx.shown = l
}

// showParams is show, and writes the params also when they did not change:
// a setter goes over what a game set through render.GroupConfig.Set.
func (in *Installed) showParams(fx *effectGroup) {
	in.show(fx)
	o := in.groups.Options(fx.id)
	o.Params = fx.shown.params
	in.groups.Set(fx.id, o)
}

// showClear is showParams for the clear color.
func (in *Installed) showClear(fx *effectGroup) {
	in.show(fx)
	o := in.groups.Options(fx.id)
	o.Clear = render.ClearColor(fx.shown.clear)
	in.groups.Set(fx.id, o)
}

// showGlow is showParams for the glow.
func (in *Installed) showGlow(fx *effectGroup) {
	in.show(fx)
	o := in.groups.Options(fx.id)
	o.Glow = fx.shown.glow
	in.groups.Set(fx.id, o)
}

// effect returns the world's effect of the layer id, nil for an unknown id
// and a layer that has none in the world.
func (in *Installed) effect(id string) *effectGroup {
	if fx := in.anyEffect(id); fx != nil && !fx.file.off {
		return fx
	}
	return nil
}

// roomEffect returns the effect that the layer id shows now, nil for an
// unknown id and a layer that shows none.
func (in *Installed) roomEffect(id string) *effectGroup {
	if fx := in.anyEffect(id); fx != nil && !fx.look().off {
		return fx
	}
	return nil
}

func (in *Installed) anyEffect(id string) *effectGroup {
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

// SetRoom shows the effects of the active room: effects is its
// [worldfile.Room.Effects], checked, and nil when no room has any. They go
// over the world's, field by field, and [Installed.SetParam] and
// [Installed.SetClear] do not change them.
//
// entered says that the room became the active one: what the game changed in
// the room before ([Installed.SetRoomParam]) is gone. Without it a layer
// keeps that while the room's entry for it is the same, as when the room is
// only shown again, and an [Installed.EaseRoom] goes on. It allocates
// nothing.
func (in *Installed) SetRoom(effects map[string]worldfile.RoomEffect, entered bool) {
	for k := range in.effects {
		fx := &in.effects[k]
		if entered {
			fx.ease = ease{}
		}
		in.setRoom(fx, effects, entered)
	}
}

// EaseRoom is [Installed.SetRoom] for a room that became the active one, and
// lets the params and the clear color of every effect move there from what
// they show now, within the given seconds (more than 0) of
// [Installed.Advance]. A layer that changes to another shader or blend mode
// changes at once, and so does one that gets or loses an effect with a
// shader; without a shader the clear color fades in or out. The methods that
// read a value return the one it moves to. It allocates nothing.
func (in *Installed) EaseRoom(effects map[string]worldfile.RoomEffect, seconds float32) {
	for k := range in.effects {
		fx := &in.effects[k]
		fx.ease = ease{from: fx.shown, left: seconds, total: seconds}
		in.setRoom(fx, effects, true)
	}
}

func (in *Installed) setRoom(fx *effectGroup, effects map[string]worldfile.RoomEffect, entered bool) {
	room := overrideOf(effects[in.table.ids[fx.layer]], in.shaders)
	if entered || room != fx.room {
		fx.room, fx.code = room, override{}
	}
	in.show(fx)
}

// Advance moves what [Installed.EaseRoom] started on by the given seconds.
// Call it once per tick; without an ease it does nothing. It allocates
// nothing.
func (in *Installed) Advance(seconds float32) {
	for k := range in.effects {
		if fx := &in.effects[k]; fx.ease.left > 0 {
			fx.ease.left -= seconds
			in.show(fx)
		}
	}
}

// SetParam sets number i (0 to 3) of the world's Params of the layer id's
// effect. A room that overrides them ([Installed.SetRoom]) keeps showing its
// own. It reports false, and changes nothing, for an unknown id and a layer
// without an effect in the world.
func (in *Installed) SetParam(id string, i int, v float32) bool {
	fx := in.effect(id)
	if fx == nil {
		return false
	}
	fx.world.params[i] = v
	in.showParams(fx)
	return true
}

// Param returns the number that [Installed.SetParam] sets; false for an
// unknown id and a layer without an effect in the world.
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
	in.showClear(fx)
	return true
}

// Clear returns the color that [Installed.SetClear] sets; false for an
// unknown id and a layer without an effect in the world.
func (in *Installed) Clear(id string) (gfx.Color, bool) {
	fx := in.effect(id)
	if fx == nil {
		return 0, false
	}
	return fx.world.clear, true
}

// SetGlow is [Installed.SetParam] for the strength of the layer's glow; 0 is
// none. An effect without a glow in the file gets one of the default
// threshold and radius ([worldfile.DefaultGlow]).
func (in *Installed) SetGlow(id string, strength float32) bool {
	fx := in.effect(id)
	if fx == nil {
		return false
	}
	fx.world.glow.Strength = strength
	in.showGlow(fx)
	return true
}

// Glow returns the strength that [Installed.SetGlow] sets, 0 for no glow;
// false for an unknown id and a layer without an effect in the world.
func (in *Installed) Glow(id string) (float32, bool) {
	fx := in.effect(id)
	if fx == nil {
		return 0, false
	}
	return fx.world.glow.Strength, true
}

// SetRoomParam sets number i (0 to 3) of the Params that the layer id shows
// in the active room, whether its effect is the room's or the world's. The
// world's value stays, and the change is gone when another room becomes the
// active one ([Installed.SetRoom]). It reports false, and changes nothing,
// for an unknown id and a layer that shows no effect. It allocates nothing.
func (in *Installed) SetRoomParam(id string, i int, v float32) bool {
	fx := in.roomEffect(id)
	if fx == nil {
		return false
	}
	params := fx.look().params
	params[i] = v
	fx.code.over.params, fx.code.has.params = params, true
	in.showParams(fx)
	return true
}

// RoomParam returns the number [Installed.SetRoomParam] sets: what the layer
// id shows. It reports false as that does.
func (in *Installed) RoomParam(id string, i int) (float32, bool) {
	fx := in.roomEffect(id)
	if fx == nil {
		return 0, false
	}
	return fx.look().params[i], true
}

// SetRoomClear is [Installed.SetRoomParam] for the color the layer starts
// from in every frame.
func (in *Installed) SetRoomClear(id string, c gfx.Color) bool {
	fx := in.roomEffect(id)
	if fx == nil {
		return false
	}
	fx.code.over.clear, fx.code.has.clear = c, true
	in.showClear(fx)
	return true
}

// RoomClear returns the color [Installed.SetRoomClear] sets: what the layer
// id shows. It reports false as that does.
func (in *Installed) RoomClear(id string) (gfx.Color, bool) {
	fx := in.roomEffect(id)
	if fx == nil {
		return 0, false
	}
	return fx.look().clear, true
}

// SetRoomGlow is [Installed.SetRoomParam] for the strength of the layer's
// glow, as [Installed.SetGlow] sets the world's.
func (in *Installed) SetRoomGlow(id string, strength float32) bool {
	fx := in.roomEffect(id)
	if fx == nil {
		return false
	}
	glow := fx.look().glow
	glow.Strength = strength
	fx.code.over.glow, fx.code.has.glow = glow, true
	in.showGlow(fx)
	return true
}

// RoomGlow returns the strength [Installed.SetRoomGlow] sets: what the layer
// id shows. It reports false as that does.
func (in *Installed) RoomGlow(id string) (float32, bool) {
	fx := in.roomEffect(id)
	if fx == nil {
		return 0, false
	}
	return fx.look().glow.Strength, true
}

// Reset takes back what the game changed: every layer's visibility and
// every effect are the file's again, the active room's own effects included.
// After Uninstall it does nothing.
func (in *Installed) Reset() {
	for i := range in.bands {
		in.resetVisible(i)
	}
	for k := range in.effects {
		in.resetEffect(&in.effects[k])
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
		in.resetEffect(fx)
	}
	return true
}

func (in *Installed) resetVisible(i int) {
	setHidden(in.layers, in.table.band(i), slices.Contains(in.hidden, i))
}

func (in *Installed) resetEffect(fx *effectGroup) {
	fx.code = override{}
	in.start(fx)
}

// start gives the group every option anew: the world's of the file, under
// the active room's.
func (in *Installed) start(fx *effectGroup) {
	fx.world, fx.ease = fx.file, ease{}
	fx.shown = fx.look()
	in.groups.Set(fx.id, fx.options(fx.shown))
}
