package worldmap

import (
	"errors"
	"fmt"
	"image/color"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// Installed is a world's layers installed into a renderer's configuration:
// the Y-sort of its ySort bands and one layer group per band effect. Undo it
// with [Installed.Uninstall]. One world is installed at a time per
// configuration; game.Engine manages that for rooms it loads.
type Installed struct {
	table  LayerTable
	layers *render.LayerConfig
	groups *render.GroupConfig
	// ySorted are the bands Install set Y-sort on, by layer index.
	ySorted []int
	// added are the groups Install added.
	added []render.GroupID
}

// Install sets Y-sort on every render layer of the bands of w's ySort
// layers and adds a layer group over each band with an effect. layers and
// groups may be nil (nothing of that kind is installed).
//
// It first checks every effect band with [render.GroupConfig.Free]; if one
// overlaps a group the game added, it returns an error naming the layer
// (`layers[<id>].effect: ...`) and installs nothing.
//
// Cost: 100 bit writes per Y-sorted band and one Add per effect.
func Install(w *World, layers *render.LayerConfig, groups *render.GroupConfig) (*Installed, error) {
	f := w.File
	in := &Installed{table: w.Layers, layers: layers, groups: groups}
	var opts []render.GroupOptions
	var errs []error
	for i, l := range f.Layers {
		if l.Effect == nil || groups == nil {
			continue
		}
		from, to := int16(i*Stride), int16(i*Stride+Stride-1)
		if !groups.Free(from, to) {
			errs = append(errs, fmt.Errorf("layers[%s].effect: band %d..%d overlaps a layer group of the game", l.ID, from, to))
			continue
		}
		opts = append(opts, effectOptions(l.Effect, from, to, w.Effects[i]))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	for _, o := range opts {
		in.added = append(in.added, groups.Add(o))
	}
	if layers != nil {
		for i, l := range f.Layers {
			if l.YSort {
				in.ySorted = append(in.ySorted, i)
				setYSort(layers, i, true)
			}
		}
	}
	return in, nil
}

// Table returns the installed world's layer table.
func (in *Installed) Table() LayerTable { return in.table }

// Uninstall clears the Y-sort Install set and removes the groups it added.
// Calling it again does nothing.
func (in *Installed) Uninstall() {
	for _, i := range in.ySorted {
		setYSort(in.layers, i, false)
	}
	for _, id := range in.added {
		in.groups.Remove(id)
	}
	in.ySorted, in.added = nil, nil
}

func setYSort(c *render.LayerConfig, band int, on bool) {
	for s := range Stride {
		c.Set(int16(band*Stride+s), render.LayerOptions{YSort: on})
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
		Clear:       premultiply(c),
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

// premultiply converts a document color (straight alpha, like GOD colors)
// to color.RGBA, which is alpha-premultiplied.
func premultiply(c worldfile.Color) color.RGBA {
	m := func(v uint8) uint8 { return uint8(uint16(v) * uint16(c.A) / 255) }
	return color.RGBA{R: m(c.R), G: m(c.G), B: m(c.B), A: c.A}
}
