package editor

import (
	"fmt"

	"github.com/weakpixel/engine/render"
	"github.com/weakpixel/engine/runtime/worldmap"
)

// A host can hide a world layer in the editor's view only, to make working
// easier: the layer's band gets the renderer's editor flag
// (render.HideEditor), which the game's own visibility (the world file's
// "visible", game.Engine.SetWorldLayerVisible) never touches, and nothing
// is written to the text. The set of hidden layer ids lasts while the same
// world is open, across rooms, Play and Stop, and follows the bands when
// layers move; another file starts with none.

// worldHidden is the editor's hidden layers of the world key.
type worldHidden struct {
	key string
	ids map[string]bool
}

// SetWorldLayerHidden hides or shows the layer id of the open world in the
// editor's view. It returns an error when no world is open or the world has
// no layer id.
func (s *Session) SetWorldLayerHidden(id string, hidden bool) error {
	if s.world == nil {
		return fmt.Errorf("editor: SetWorldLayerHidden: no world is open")
	}
	if _, ok := s.world.table.Index(id); !ok {
		return fmt.Errorf("editor: SetWorldLayerHidden: the world has no layer %q", id)
	}
	if s.worldHidden.ids == nil {
		s.worldHidden.ids = map[string]bool{}
	}
	if hidden {
		s.worldHidden.ids[id] = true
	} else {
		delete(s.worldHidden.ids, id)
	}
	s.syncWorldHidden()
	return nil
}

// WorldLayerHidden reports whether the editor hides the layer id of the
// open world.
func (s *Session) WorldLayerHidden(id string) bool {
	return s.world != nil && s.worldHidden.ids[id]
}

// syncWorldHidden sets the editor flag on the bands of the hidden layers
// of the open world's current layer table and clears it everywhere else;
// it forgets the ids of another world and of layers the world no longer
// has. It runs after every open and apply, because bands move with the
// layer order. Cost: one bit write per render layer of a world (10,000).
func (s *Session) syncWorldHidden() {
	if s.e == nil {
		return
	}
	cfg := s.e.Layers()
	key := ""
	if s.world != nil {
		key = s.world.key
	}
	if key != s.worldHidden.key {
		s.worldHidden = worldHidden{key: key}
	}
	for l := range worldmap.MaxLayers * worldmap.Stride {
		cfg.SetHidden(int16(l), render.HideEditor, false)
	}
	if s.world == nil {
		return
	}
	for id := range s.worldHidden.ids {
		i, ok := s.world.table.Index(id)
		if !ok {
			delete(s.worldHidden.ids, id)
			continue
		}
		for sub := range worldmap.Stride {
			cfg.SetHidden(int16(i*worldmap.Stride+sub), render.HideEditor, true)
		}
	}
}
