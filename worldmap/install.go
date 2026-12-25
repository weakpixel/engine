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
	// ySorted are the bands Install set Y-sort on, by layer index.
	ySorted []int
	// effects are the groups Install added.
	effects []effectGroup
	// bands is the number of the world's layers, whose bands Uninstall
	// shows again.
	bands int
	// hidden are the layers the file hides, by layer index.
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
// groups may be nil (nothing of that kind is installed).
//
// It first checks every effect band with [render.GroupConfig.Free]; if one
// overlaps a group the game added, it returns an error naming the layer
// (`layers[<id>].effect: ...`) and installs nothing.
//
// Cost: 100 bit writes per Y-sorted or hidden band and one Add per effect.
func Install(w *World, layers *render.LayerConfig, groups *render.GroupConfig) (*Installed, error) {
	f := w.File
	in := &Installed{table: w.Layers, layers: layers, groups: groups}
	var effects []effectGroup
	var errs []error
	for i, l := range f.Layers {
		if l.Effect == nil || groups == nil {
			continue
		}
		from, to := bandOf(w.Layers, i)
		if !groups.Free(from, to) {
			errs = append(errs, fmt.Errorf("layers[%s].effect: band %d..%d overlaps a layer group of the game", l.ID, from, to))
			continue
		}
		effects = append(effects, effectGroup{layer: i, start: effectOptions(l.Effect, from, to, w.Effects[i])})
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	for _, fx := range effects {
		fx.id = groups.Add(fx.start)
		in.effects = append(in.effects, fx)
	}
	if layers != nil {
		in.bands = len(f.Layers)
		for i, l := range f.Layers {
			if l.YSort {
				in.ySorted = append(in.ySorted, i)
				setYSort(layers, w.Layers.band(i), true)
			}
			if !l.IsVisible() {
				in.hidden = append(in.hidden, i)
				setHidden(layers, w.Layers.band(i), true)
			}
		}
	}
	return in, nil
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
	for _, fx := range in.effects {
		if fx.layer == i {
			return fx.id, true
		}
	}
	return 0, false
}

// Reset takes back what the game changed since Install: every layer's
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
