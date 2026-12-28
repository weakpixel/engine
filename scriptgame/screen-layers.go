package scriptgame

import (
	"fmt"

	"github.com/weakpixel/engine/runtime/worldmap"
)

// screenLayer returns the first render layer of the screen layer name of
// game.json.
func (d *describer) screenLayer(name string) (int16, error) {
	for i, l := range d.g.screenLayers {
		if l.ID == name {
			from, _ := screenBand(i)
			return from, nil
		}
	}
	return 0, fmt.Errorf("Layer: game.json has no screen layer %q", name)
}

// screenLayerOn returns the first screen layer that owns one of the render
// layers from..to.
func (d *describer) screenLayerOn(from, to int16) (id string, ok bool) {
	for i, l := range d.g.screenLayers {
		if first, last := screenBand(i); from <= last && first <= to {
			return l.ID, true
		}
	}
	return "", false
}

// screenGroups is the number of layer groups the screen layers install.
func (d *describer) screenGroups() int {
	n := 0
	for _, l := range d.g.screenLayers {
		if l.Effect != nil {
			n++
		}
	}
	return n
}

// screenBand returns the first and the last render layer of screen layer i.
func screenBand(i int) (from, to int16) {
	from = int16(worldmap.ScreenBase + i*worldmap.Stride)
	return from, from + worldmap.Stride - 1
}
