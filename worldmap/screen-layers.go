package worldmap

import (
	"errors"
	"fmt"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

const (
	// ScreenBase is the first render layer of the screen layers: right
	// above the last a world can use, so the two never overlap.
	ScreenBase = MaxLayers * Stride
	// MaxScreenLayers is the most screen layers a game may have.
	MaxScreenLayers = worldfile.MaxLayers
)

// ScreenLayer is a layer above every world, such as a dialog box's or a
// minimap's. The engine gives no id a meaning.
type ScreenLayer struct {
	ID string
	// Effect is a layer group over the whole layer, nil for none.
	Effect *worldfile.Effect
}

// CheckScreenLayers reports, joined, what is wrong with a game's list of
// screen layers: missing and repeated ids, too many of them, and bad
// effects.
func CheckScreenLayers(layers []ScreenLayer) error {
	var errs []error
	if len(layers) > MaxScreenLayers {
		errs = append(errs, fmt.Errorf("%d screen layers, at most %d", len(layers), MaxScreenLayers))
	}
	seen := make(map[string]bool, len(layers))
	for i, l := range layers {
		switch {
		case l.ID == "":
			errs = append(errs, fmt.Errorf("screen layer %d: the id is missing", i))
		case seen[l.ID]:
			errs = append(errs, fmt.Errorf("screen layer %q: duplicate id", l.ID))
		}
		seen[l.ID] = true
		if l.Effect == nil {
			continue
		}
		if err := l.Effect.Check(); err != nil {
			errs = append(errs, fmt.Errorf("screen layer %q: effect: %w", l.ID, err))
		}
	}
	return errors.Join(errs...)
}

// InstallScreenLayers installs a game's screen layers, back to front, and one
// layer group per effect, whose shader comes from load. Layer i owns the
// Stride render layers from ScreenBase + i*Stride. The result works as a
// world's does; a game keeps it installed. layers must pass
// [CheckScreenLayers], and no group may be on these render layers yet:
// render.GroupConfig.Add panics otherwise.
func InstallScreenLayers(layers []ScreenLayer, cfg *render.LayerConfig, groups *render.GroupConfig, load func(key string) gfx.ShaderHandle) *Installed {
	ids := make([]string, len(layers))
	for i, l := range layers {
		ids[i] = l.ID
	}
	table := NewLayerTable(ids...)
	table.first = ScreenBase
	in := &Installed{table: table, layers: cfg, groups: groups, bands: len(layers)}
	for i, l := range layers {
		if l.Effect == nil {
			continue
		}
		var shader gfx.ShaderHandle
		if l.Effect.Shader != "" {
			shader = load(l.Effect.Shader)
		}
		from, to := bandOf(table, i)
		fx := newEffectGroup(i, l.Effect, from, to, shader)
		fx.id = groups.Add(fx.options(fx.file))
		in.effects = append(in.effects, fx)
	}
	return in
}

// EffectGroup returns the group options that draw the render layers from..to
// with fx, a checked effect, whose shader is loaded as shader.
func EffectGroup(fx *worldfile.Effect, from, to int16, shader gfx.ShaderHandle) render.GroupOptions {
	return lookOf(fx, shader).options(from, to)
}

// PlaceInBand moves the drawn components (Sprite, NineSlice,
// ParallaxPanel, Label, ParticleEmitter) of en that are on the render layers 0
// to Stride-1 into the band that starts at base. Other layers, and a LayerRelative child,
// whose layers the hierarchy derives from its parent, stay as they are. A
// prefab with a layer calls it for every object it spawns.
func PlaceInBand(w *ecs.World, en ecs.Entity, base int16) {
	if relativeChild(w, en) {
		return
	}
	for _, f := range drawnLayers(w, en) {
		if *f.layer >= 0 && *f.layer < Stride {
			*f.layer += base
		}
	}
}
