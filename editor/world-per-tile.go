package editor

import (
	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs"

	"github.com/weakpixel/engine/runtime/tilemap"
)

// WorldLayersChanged reports that [WorldLayer.PerTile] of a layer changed:
// the open room's map spawned or reloaded, or a layer's tint changed. Read
// the layers with [Session.WorldLayerList].
type WorldLayersChanged struct{}

func (WorldLayersChanged) event() {}

// roomPerTile holds the reasons of one room, by layer id. A layer without an
// entry has none.
type roomPerTile struct {
	room    string
	reasons map[string]tilemap.PerTile
}

// of returns the reason of a layer in room; those of another room do not
// count.
func (p *roomPerTile) of(room, layer string) tilemap.PerTile {
	if room == "" || p.room != room {
		return tilemap.PerTileNone
	}
	return p.reasons[layer]
}

// set stores a layer's reason and reports whether it changed.
func (p *roomPerTile) set(room, layer string, why tilemap.PerTile) bool {
	if p.room != room {
		p.room, p.reasons = room, map[string]tilemap.PerTile{}
	}
	if p.reasons[layer] == why {
		return false
	}
	p.reasons[layer] = why
	return true
}

// watchPerTile reads the reasons of the open room's tile layers and emits
// WorldLayersChanged when one changed. It runs every tick, because a room's
// map spawns and reloads some ticks after the text that asked for it, and
// allocates nothing without a change. While the map is replaced, the last
// reasons stay.
func (s *Session) watchPerTile() {
	r := s.spawnedOpenRoom()
	if r == nil {
		return
	}
	w, maps := s.e.World(), s.e.Stores().Maps()
	changed := false
	for _, en := range r.Map().Layers {
		tl := ecs.GetCompOrNil[tilemap.TileLayer](w, en)
		if tl == nil {
			continue
		}
		m, state := maps.Lookup(tl.Map)
		if state != asset.Ready || int(tl.Index) >= len(m.Layers) {
			continue
		}
		l := &m.Layers[tl.Index]
		changed = s.world.perTile.set(s.world.room, l.Name, l.PerTile(tl.Tint)) || changed
	}
	if changed {
		s.emit(WorldLayersChanged{})
	}
}
