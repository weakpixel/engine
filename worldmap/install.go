package worldmap

import (
	"errors"
	"fmt"
	"slices"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// Installed is the layers of a world, or a game's screen layers
// ([InstallScreenLayers]), installed into a renderer's configuration:
// the Y-sort of its ySort bands, the hidden bands of its invisible layers
// and one layer group per band effect. Undo it with [Installed.Uninstall]. One world is installed at a time per
// configuration; game.Engine manages that for rooms it loads.
type Installed struct {
	table  LayerTable
	layers *render.LayerConfig
	groups *render.GroupConfig
	// ySorted are the layers with Y-sort in the file, by index.
	ySorted []int
	// effects are the groups in added.
	effects []effectGroup
	// bands is the number of the world's layers, whose bands Uninstall
	// shows again.
	bands int
	// hidden are the layers the file hides, by index.
	hidden []int
}

// effectGroup is the layer group of one layer's effect.
type effectGroup struct {
	layer int
	id    render.GroupID
	// start are the options of the file, for [Installed.Reset].
	start render.GroupOptions
}

// Install sets Y-sort on every render layer of the bands of w's ySort
// layers, hides the bands of layers with "visible": false (owner
// [render.HideGame]) and adds a layer group over each band with an effect. layers and
// groups may be nil (nothing of that kind is installed). [Installed.Update]
// takes a new version of w.
//
// It first checks every effect band with [render.GroupConfig.Free]; if one
// overlaps a group the game added, it returns an error naming the layer
// (`layers[<id>].effect: ...`) and installs nothing.
//
// Cost: 100 bit writes per Y-sorted or hidden band and one Add per effect.
func Install(w *World, layers *render.LayerConfig, groups *render.GroupConfig) (*Installed, error) {
	in := &Installed{table: w.Layers, layers: layers, groups: groups}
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
	if !slices.Equal(in.table.ids, w.Layers.ids) {
		return false, nil
	}
	if err := in.apply(w); err != nil {
		return false, err
	}
	return true, nil
}

// apply makes the render configuration follow w, whose layer ids are those
// of in.table, by what differs from what is installed (nothing yet for
// Install). It changes nothing when it returns an error.
func (in *Installed) apply(w *World) error {
	effects, err := in.effectsOf(w)
	if err != nil {
		return err
	}
	for _, old := range in.effects {
		if !slices.ContainsFunc(effects, func(fx effectGroup) bool { return fx.layer == old.layer }) {
			in.groups.Remove(old.id)
		}
	}
	for i := range effects {
		fx := &effects[i]
		old, had := in.effectOf(fx.layer)
		switch {
		case !had:
			fx.id = in.groups.Add(fx.start)
		case old.start != fx.start:
			fx.id = old.id
			in.groups.Set(fx.id, fx.start)
		default:
			fx.id = old.id
		}
	}
	in.effects = effects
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
		if l.Effect == nil {
			continue
		}
		from, to := bandOf(in.table, i)
		if _, had := in.effectOf(i); !had && !in.groups.Free(from, to) {
			errs = append(errs, fmt.Errorf("layers[%s].effect: band %d..%d overlaps a layer group of the game", l.ID, from, to))
			continue
		}
		effects = append(effects, effectGroup{layer: i, start: effectOptions(l.Effect, from, to, w.Effects[i])})
	}
	return effects, errors.Join(errs...)
}

// effectOf returns the installed effect of layer i.
func (in *Installed) effectOf(i int) (effectGroup, bool) {
	for _, fx := range in.effects {
		if fx.layer == i {
			return fx, true
		}
	}
	return effectGroup{}, false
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
// for an unknown id, a layer without an effect and when Install was given no
// group configuration. The group is valid until Uninstall.
func (in *Installed) Group(id string) (render.GroupID, bool) {
	i, ok := in.table.Index(id)
	if !ok {
		return 0, false
	}
	fx, ok := in.effectOf(i)
	return fx.id, ok
}

// Reset takes back what the game changed: every layer's
// visibility and every effect's options are the world file's again. After
// Uninstall it does nothing.
func (in *Installed) Reset() {
	for i := range in.bands {
		setHidden(in.layers, in.table.band(i), slices.Contains(in.hidden, i))
	}
	for _, fx := range in.effects {
		in.groups.Set(fx.id, fx.start)
	}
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

// effectOptions turns a band effect into group options. The effect was
// checked by worldfile, so its blend name and color parse.
func effectOptions(fx *worldfile.Effect, from, to int16, shader gfx.ShaderHandle) render.GroupOptions {
	c, _ := worldfile.ParseColor(fx.Clear)
	return render.GroupOptions{
		From: from, To: to,
		Shader:      shader,
		Params:      fx.Params,
		Blend:       blendOf(fx.Blend),
		Clear:       render.ClearColor(gfx.RGBA(c.R, c.G, c.B, c.A)),
		SampleBelow: fx.SampleBelow,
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
