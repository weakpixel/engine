package worldmap

import (
	"errors"
	"fmt"
	"slices"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
)

// Installed is the layers of a world, installed into a renderer's configuration:
// the Y-sort of its ySort bands, the hidden bands of its invisible layers
// and one layer group per band effect. Undo it with [Installed.Uninstall]. One world is installed at a time per
// configuration; game.Engine manages that for rooms it loads.
type Installed struct {
	table  LayerTable
	file   *worldfile.File
	layers *render.LayerConfig
	groups *render.GroupConfig
	// ySorted are the layers with Y-sort in the file, by index.
	ySorted []int
	// effects are the layers with an effect in the world or in a room.
	effects []effectGroup
	// shaders are the shaders of the rooms' effects ([World.RoomShaders]).
	shaders map[string]gfx.ShaderHandle
	// bands is the number of the world's layers, whose bands Uninstall
	// shows again.
	bands int
	// hidden are the layers the file hides, by index.
	hidden []int
}

// Install sets Y-sort on every render layer of the bands of w's ySort
// layers, hides the bands of layers with "visible": false (owner
// [render.HideGame]) and adds a layer group over each band, or the bands from
// its "effectFrom" on, with an effect in the world or in one of its rooms. The group of a layer that only rooms give an
// effect is off until [Installed.SetRoom] shows such a room. layers and
// groups may be nil (nothing of that kind is installed). [Installed.Update]
// takes a new version of w.
//
// It first checks every effect band with [render.GroupConfig.Free]; if one
// overlaps a group the game added, it returns an error naming the layer
// (`layers[<id>].effect: ...`) and installs nothing.
//
// Cost: 100 bit writes per Y-sorted or hidden band and one Add per effect.
func Install(w *World, layers *render.LayerConfig, groups *render.GroupConfig) (*Installed, error) {
	in := &Installed{table: w.Layers, file: w.File, layers: layers, groups: groups}
	if layers != nil {
		in.bands = len(w.File.Layers)
	}
	if err := in.apply(w); err != nil {
		return nil, err
	}
	return in, nil
}

// Update takes over w, a new version of the installed world, in place. A
// layer whose "visible", "ySort" or "effect" differs from the version before
// starts from w; the others keep what the game changed since. A layer that
// keeps an effect keeps its group and the group's image.
//
// It reports false, and changes nothing, when w has other layer ids or
// another order, because spawned entities are in the bands of the old ones:
// use [Installed.Uninstall] and [Install] then. The error is Install's for an
// effect that overlaps a group of the game; nothing is changed then either.
func (in *Installed) Update(w *World) (bool, error) {
	// Only the layers count here. worldchange.Compare would also decode and
	// compare every changed room, on every edit of a world in the editor.
	if !sameLayers(in.file.Layers, w.File.Layers) || !slices.Equal(in.table.ids, w.Layers.ids) {
		return false, nil
	}
	if err := in.apply(w); err != nil {
		return false, err
	}
	in.table, in.file = w.Layers, w.File
	return true, nil
}

// sameLayers reports whether a and b have the same layers in the same order,
// by id and kind.
func sameLayers(a, b []worldfile.Layer) bool {
	return slices.EqualFunc(a, b, func(x, y worldfile.Layer) bool { return x.ID == y.ID && x.Kind == y.Kind })
}

// apply makes the render configuration follow w, whose layer ids are those
// of in.table, by what differs from what is installed (nothing yet for
// Install). It changes nothing when it returns an error.
func (in *Installed) apply(w *World) error {
	effects, err := in.effectsOf(w)
	if err != nil {
		return err
	}
	// A group whose range changed goes too, before any is added: its new
	// range may be that of another old one.
	for _, old := range in.effects {
		if !slices.ContainsFunc(effects, old.sameLayers) {
			in.groups.Remove(old.id)
		}
	}
	for i := range effects {
		fx := &effects[i]
		old := in.effectAt(fx.layer)
		switch {
		case old == nil || !old.sameLayers(*fx):
			fx.id = in.groups.Add(fx.options(fx.file))
		case old.file != fx.file || old.shadeEmpty != fx.shadeEmpty:
			fx.id, fx.room, fx.code = old.id, old.room, old.code
			in.start(fx)
		default:
			*fx = *old
		}
	}
	in.effects, in.shaders = effects, w.RoomShaders
	if in.layers == nil {
		return nil
	}
	var ySorted, hidden []int
	for i, l := range w.File.Layers {
		if l.YSort {
			ySorted = append(ySorted, i)
		}
		if !l.IsVisible() {
			hidden = append(hidden, i)
		}
		if l.YSort != slices.Contains(in.ySorted, i) {
			setYSort(in.layers, in.table.band(i), l.YSort)
		}
		if l.IsVisible() == slices.Contains(in.hidden, i) {
			setHidden(in.layers, in.table.band(i), !l.IsVisible())
		}
	}
	in.ySorted, in.hidden = ySorted, hidden
	return nil
}

// effectsOf returns the effects of w's layers, without their group ids. The
// error names every layer whose new effect overlaps a group of the game.
func (in *Installed) effectsOf(w *World) ([]effectGroup, error) {
	if in.groups == nil {
		return nil, nil
	}
	var effects []effectGroup
	var errs []error
	for i, l := range w.File.Layers {
		if l.Effect == nil && !roomEffect(w.File, l.ID) {
			continue
		}
		first := w.File.EffectRange(i)
		from, _ := bandOf(in.table, first)
		_, to := bandOf(in.table, i)
		if !in.freeOfGame(first, i) {
			errs = append(errs, fmt.Errorf("layers[%s].effect: band %d..%d overlaps a layer group of the game", l.ID, from, to))
			continue
		}
		fx := newEffectGroup(i, l.Effect, from, to, w.Effects[i])
		// Fog on a layer without tiles still shows. A layer fixed to the
		// screen is not like that: the blur of a menu comes and goes with
		// the menu.
		fx.shadeEmpty = !l.Screen
		effects = append(effects, fx)
	}
	return effects, errors.Join(errs...)
}

// freeOfGame reports whether no group of the game is on the layers first to
// last. A band in one of the groups of in is free: only one group can be
// there.
func (in *Installed) freeOfGame(first, last int) bool {
	for i := first; i <= last; i++ {
		from, to := bandOf(in.table, i)
		own := slices.ContainsFunc(in.effects, func(fx effectGroup) bool { return fx.from <= from && to <= fx.to })
		if !own && !in.groups.Free(from, to) {
			return false
		}
	}
	return true
}

// roomEffect reports whether a room gives the layer id, which has no effect
// in the world, one of its own.
func roomEffect(f *worldfile.File, id string) bool {
	return slices.ContainsFunc(f.Rooms, func(r worldfile.RoomRef) bool {
		_, ok := r.Effects[id].Over(nil)
		return ok
	})
}

// SetVisible shows or hides the band of the layer id for the game (owner
// [render.HideGame]); a level editor's own toggle is kept apart. It
// reports false, and changes nothing, for an id the world does not have
// or when Install was given no layer configuration. Uninstall shows every
// band again.
func (in *Installed) SetVisible(id string, on bool) bool {
	i, ok := in.table.Index(id)
	if !ok || in.layers == nil {
		return false
	}
	setHidden(in.layers, in.table.band(i), !on)
	return true
}

// Visible reports whether the game shows the band of the layer id (the
// editor's own toggle aside); false for an unknown id.
func (in *Installed) Visible(id string) bool {
	i, ok := in.table.Index(id)
	if !ok || in.layers == nil {
		return false
	}
	return !in.layers.HiddenBy(in.table.band(i), render.HideGame)
}

// Group returns the layer group of the layer id's effect. It reports false
// for an unknown id, a layer without an effect in the world and when Install
// was given no group configuration. The group is valid until Uninstall.
func (in *Installed) Group(id string) (render.GroupID, bool) {
	fx := in.effect(id)
	if fx == nil {
		return 0, false
	}
	return fx.id, true
}

// Table returns the installed world's layer table.
func (in *Installed) Table() LayerTable { return in.table }

// Uninstall clears the Y-sort Install set, shows every band the game hid
// and removes the groups it added. Calling it again does nothing.
func (in *Installed) Uninstall() {
	for _, i := range in.ySorted {
		setYSort(in.layers, in.table.band(i), false)
	}
	for i := range in.bands {
		setHidden(in.layers, in.table.band(i), false)
	}
	for _, fx := range in.effects {
		in.groups.Remove(fx.id)
	}
	in.ySorted, in.effects, in.bands = nil, nil, 0
}

// bandOf returns the first and the last render layer of layer i of t.
func bandOf(t LayerTable, i int) (from, to int16) { return t.band(i), t.band(i) + Stride - 1 }

func setHidden(c *render.LayerConfig, band int16, on bool) {
	for s := range Stride {
		c.SetHidden(band+int16(s), render.HideGame, on)
	}
}

func setYSort(c *render.LayerConfig, band int16, on bool) {
	for s := range Stride {
		c.Set(band+int16(s), render.LayerOptions{YSort: on})
	}
}

// blendOf maps a worldfile blend name to the renderer's mode.
func blendOf(name string) render.Blend {
	switch name {
	case "additive":
		return render.BlendAdditive
	case "multiply":
		return render.BlendMultiply
	case "screen":
		return render.BlendScreen
	case "subtract":
		return render.BlendSubtract
	case "lighten":
		return render.BlendLighten
	case "erase":
		return render.BlendErase
	}
	return render.BlendNormal
}
