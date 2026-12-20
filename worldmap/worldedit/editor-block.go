package worldedit

import (
	"fmt"

	"github.com/weakpixel/engine/worldmap/worldfile"
)

// SetWorldGrid sets editor.worldGrid, the grid rooms are laid out on in the
// overview; nil removes it. A grid must be [worldfile.Grid.Valid]. A block
// left empty is removed, and a missing one is added.
func SetWorldGrid(doc []byte, g *worldfile.Grid) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	if g == nil {
		return w.dropEditorMember(doc, "worldGrid")
	}
	if !g.Valid() {
		return nil, fmt.Errorf("worldedit: the world grid's cell size must be positive, got %gx%g", g.CellSize.X, g.CellSize.Y)
	}
	return done(set(doc, g, "editor", "worldGrid"))
}

// SetLayerGrid sets editor.layerGrids[layer], the snap grid of a room view
// while the layer is the current band; nil removes it. The layer must be
// one of the world's, and a grid [worldfile.Grid.Valid].
func SetLayerGrid(doc []byte, layer string, g *worldfile.Grid) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	if _, ok := w.f.LayerIndex(layer); !ok {
		return nil, fmt.Errorf("worldedit: the world has no layer %q", layer)
	}
	if g == nil {
		ed, err := worldfile.DecodeEditor(w.f.Editor)
		if err != nil {
			return nil, fmt.Errorf("worldedit: %w", err)
		}
		if _, ok := ed.LayerGrids[layer]; !ok {
			return doc, nil
		}
		if len(ed.LayerGrids) == 1 {
			return w.dropEditorMember(doc, "layerGrids")
		}
		return done(remove(doc, "editor", "layerGrids", layer))
	}
	if !g.Valid() {
		return nil, fmt.Errorf("worldedit: the grid of layer %q must have a positive cell size, got %gx%g", layer, g.CellSize.X, g.CellSize.Y)
	}
	return done(set(doc, g, "editor", "layerGrids", layer))
}

// SetDefaultLayer sets editor.defaultLayer, the layer new objects of a room
// go to; "" removes it. The layer must be one of the world's.
func SetDefaultLayer(doc []byte, layer string) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	if layer == "" {
		return w.dropEditorMember(doc, "defaultLayer")
	}
	if _, ok := w.f.LayerIndex(layer); !ok {
		return nil, fmt.Errorf("worldedit: the world has no layer %q", layer)
	}
	return done(set(doc, layer, "editor", "defaultLayer"))
}

// dropEditorMember removes editor.<key>, and the whole block when that was
// its last member.
func (w *world) dropEditorMember(doc []byte, key string) ([]byte, error) {
	ed, err := w.editor()
	if err != nil {
		return nil, fmt.Errorf("worldedit: %w", err)
	}
	if _, ok := ed[key]; !ok {
		return doc, nil
	}
	if len(ed) == 1 {
		return done(remove(doc, "editor"))
	}
	return done(remove(doc, "editor", key))
}
