package worldmap

import (
	"fmt"
	"slices"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

const (
	// Stride is the number of render layers in one world layer's band:
	// layer i owns [i*Stride, i*Stride+Stride-1].
	Stride = worldfile.Sublayers
	// MaxLayers is the most layers a world may have, so world content uses
	// the render layers [0, MaxLayers*Stride-1].
	MaxLayers = worldfile.MaxLayers
)

// LayerTable maps the layer ids of a world, or of a game's screen layers, to
// render layers. It is a small value
// that shares its id slice with the World it came from; copy it freely and
// do not modify it. The zero LayerTable has no layers.
//
// Game code never writes band numbers: reordering a world's layers moves
// every band by multiples of Stride, and the table follows.
type LayerTable struct {
	// first is the render layer the first band starts at: 0 for a world,
	// ScreenBase for the screen layers.
	first int16
	ids   []string
}

// NewLayerTable returns the table of layer ids, back to front. It copies
// ids. It panics with "worldmap: NewLayerTable: " for more than MaxLayers
// ids or a duplicate id; documents are checked by worldfile first, so this
// is a programmer error.
func NewLayerTable(ids ...string) LayerTable {
	if len(ids) > MaxLayers {
		panic(fmt.Sprintf("worldmap: NewLayerTable: %d layers, at most %d", len(ids), MaxLayers))
	}
	for i, id := range ids {
		if slices.Contains(ids[:i], id) {
			panic(fmt.Sprintf("worldmap: NewLayerTable: duplicate layer %q", id))
		}
	}
	return LayerTable{ids: slices.Clone(ids)}
}

// tableOf returns the table of a decoded world.
func tableOf(f *worldfile.File) LayerTable {
	ids := make([]string, len(f.Layers))
	for i, l := range f.Layers {
		ids[i] = l.ID
	}
	return LayerTable{ids: ids}
}

// Len returns the number of layers.
func (t LayerTable) Len() int { return len(t.ids) }

// ID returns the id of layer i, back to front. It panics like a slice index
// for i outside [0, Len).
func (t LayerTable) ID(i int) string { return t.ids[i] }

// Index returns the position of layer id, and false for an unknown id. It
// scans the ids: look a layer up once, not per entity and tick.
func (t LayerTable) Index(id string) (int, bool) {
	i := slices.Index(t.ids, id)
	return i, i >= 0
}

// Base returns the first render layer of layer id's band (sublayer 0).
//
// Panics with `worldmap: unknown layer "<id>"` for an id the table does not
// have.
func (t LayerTable) Base(id string) int16 {
	i, ok := t.Index(id)
	if !ok {
		panic(fmt.Sprintf("worldmap: unknown layer %q", id))
	}
	return t.band(i)
}

// band returns the first render layer of layer i.
func (t LayerTable) band(i int) int16 { return t.first + int16(i*Stride) }

// Layer returns Base(id) + offset.
//
// Panics like Base, and with "worldmap: sublayer offset <n> outside 0..99"
// for an offset outside the band.
func (t LayerTable) Layer(id string, offset int) int16 {
	if offset < 0 || offset >= Stride {
		panic(fmt.Sprintf("worldmap: sublayer offset %d outside 0..%d", offset, Stride-1))
	}
	return t.Base(id) + int16(offset)
}
