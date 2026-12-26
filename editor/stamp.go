package editor

import (
	"github.com/weakpixel/engine/worldmap/worldedit"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// Stamp is the tiles a [Brush] paints. It is [worldedit.Stamp], which a host
// makes and flips without the editor.
type Stamp = worldedit.Stamp

// TileStamp returns the stamp of the single tile t.
func TileStamp(t worldfile.Tile) Stamp { return worldedit.TileStamp(t) }
