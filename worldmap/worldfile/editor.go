package worldfile

import (
	"encoding/json"
	"fmt"
)

// Grid is a snap grid of the "editor" block: cells of CellSize pixels whose
// corners are at Origin plus whole multiples of CellSize.
type Grid struct {
	CellSize Vec `json:"cellSize"`
	Origin   Vec `json:"origin"`
}

// Valid reports whether both cell sides are greater than 0. Editors ignore
// (and warn about) a grid that is not valid.
func (g Grid) Valid() bool { return g.CellSize.X > 0 && g.CellSize.Y > 0 }

// Editor is the decoded "editor" block ([File.Editor]): data only editors
// read. The runtime never decodes it.
type Editor struct {
	// WorldGrid is the grid rooms are laid out on in the overview, nil for
	// none.
	WorldGrid *Grid `json:"worldGrid,omitempty"`
	// DefaultLayer is the layer id new objects go to, "" for none.
	DefaultLayer string `json:"defaultLayer,omitempty"`
	// LayerGrids are the snap grids of a room view, by layer id.
	LayerGrids map[string]Grid `json:"layerGrids,omitempty"`
}

// DecodeEditor decodes the editor block raw (absent or empty is the zero
// Editor). It checks the shape only: a grid that is not [Grid.Valid] or a
// layer the world does not have is left for the editor to warn about, since
// the block never stops a world from loading. Errors start with "editor: ".
func DecodeEditor(raw json.RawMessage) (Editor, error) {
	var e Editor
	if len(raw) == 0 {
		return e, nil
	}
	if err := json.Unmarshal(raw, &e); err != nil {
		return Editor{}, fmt.Errorf("editor: %w", err)
	}
	return e, nil
}
