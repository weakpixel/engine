package game

import (
	"fmt"

	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/worldmap"
)

// installScreenLayers installs Config.ScreenLayers. Their shaders load into
// the global scope.
func (e *Engine) installScreenLayers() {
	if err := worldmap.CheckScreenLayers(e.cfg.ScreenLayers); err != nil {
		panic(fmt.Sprintf("game: Config.ScreenLayers: %v", err))
	}
	e.screenLayers = worldmap.InstallScreenLayers(e.cfg.ScreenLayers, e.layers, e.groups, func(key string) gfx.ShaderHandle {
		return render.LoadShader(e.assets.Global(), key)
	})
}

// screenLayerBand is prefab.Options.Layer.
func (e *Engine) screenLayerBand(name string) (base int16, ok bool) {
	if _, ok := e.ScreenLayers().Index(name); !ok {
		return 0, false
	}
	return e.ScreenLayers().Base(name), true
}

// ScreenLayers returns the table of Config.ScreenLayers, for code that
// builds an object or a scene on one:
//
//	gfx.Label{Text: "Paused", Layer: e.ScreenLayers().Base("menus")}
func (e *Engine) ScreenLayers() worldmap.LayerTable { return e.screenLayers.Table() }

// SetScreenLayerVisible shows or hides the screen layer id, until it is
// called again. Cost: 100 bit writes.
//
// It panics with `game: SetScreenLayerVisible: unknown layer "<id>"` for an id
// the game does not have.
func (e *Engine) SetScreenLayerVisible(id string, on bool) {
	if !e.screenLayers.SetVisible(id, on) {
		panic(fmt.Sprintf("game: SetScreenLayerVisible: unknown layer %q", id))
	}
}

// ScreenLayerVisible reports whether the screen layer id shows; false for an
// unknown id.
func (e *Engine) ScreenLayerVisible(id string) bool { return e.screenLayers.Visible(id) }

// ScreenLayerGroup returns the layer group of the effect of the screen layer
// id, to change it while the game runs as [Engine.WorldLayerGroup] shows. It
// reports false for an unknown id and a layer without an effect. The group
// lasts as long as the engine; leave its From and To alone.
func (e *Engine) ScreenLayerGroup(id string) (render.GroupID, bool) { return e.screenLayers.Group(id) }

// ResetScreenLayers takes back what the game changed on the screen layers:
// they draw as Config.ScreenLayers says. The level editor calls it when Play
// stops.
func (e *Engine) ResetScreenLayers() { e.screenLayers.Reset() }
