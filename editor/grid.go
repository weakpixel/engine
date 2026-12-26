package editor

import (
	"fmt"

	"github.com/weakpixel/engine/gfx"
)

// Grid is a snap grid: cells of CellSize world units whose corners are at
// Origin plus whole multiples of CellSize. [SnapGrid] rounds a position to
// a corner, and the viewport draws the cell edges.
type Grid struct {
	CellSize gfx.Vec2
	Origin   gfx.Vec2
}

// DefaultGrid is the grid a session has until [Session.SetGrid] sets
// another: 16 by 16 world units at the origin.
var DefaultGrid = SquareGrid(16)

// SquareGrid returns the grid of square cells of step world units at the
// origin.
func SquareGrid(step float32) Grid { return Grid{CellSize: gfx.Vec2{X: step, Y: step}} }

// Valid reports whether both cell sides are greater than 0.
func (g Grid) Valid() bool { return g.CellSize.X > 0 && g.CellSize.Y > 0 }

// Snap rounds p to the nearest grid corner on the axes in axes (1 rounds
// that axis, 0 keeps it).
func (g Grid) Snap(p, axes gfx.Vec2) gfx.Vec2 {
	if axes.X != 0 {
		p.X = g.Origin.X + snapTo(p.X-g.Origin.X, g.CellSize.X)
	}
	if axes.Y != 0 {
		p.Y = g.Origin.Y + snapTo(p.Y-g.Origin.Y, g.CellSize.Y)
	}
	return p
}

// pixelGrid is the grid of [SnapPixel]: whole world units.
var pixelGrid = SquareGrid(1)

// SetGrid sets the session's grid: the corners [SnapGrid] rounds to and the
// lines the viewport draws in a document and in a prefab [Stage]. A world uses
// its own grids instead (see [Session.ActiveGrid]). It panics with "editor:
// grid cell size must be positive" when a side of the cell is not greater
// than 0; a host checks its input first (the bridge answers an error
// instead).
func (s *Session) SetGrid(g Grid) {
	if !g.Valid() {
		panic(fmt.Sprintf("editor: grid cell size must be positive, got %v", g.CellSize))
	}
	s.grid = g
}

// Grid returns the grid [Session.SetGrid] set, [DefaultGrid] until then.
func (s *Session) Grid() Grid {
	if !s.grid.Valid() {
		return DefaultGrid
	}
	return s.grid
}

// ActiveGrid returns the grid the viewport snaps to and draws now: in a
// world's overview the document's editor.worldGrid, in a room view the
// editor.layerGrids entry of the dragged object's band, else of the current
// one ([Session.Band]), placed at the room's position, else the world's tile size from the room's corner;
// elsewhere [Session.Grid].
func (s *Session) ActiveGrid() Grid {
	if s.world != nil {
		return s.world.grid(s.world.band(s.Band(), s))
	}
	return s.Grid()
}

// SnapNew returns where a new object asked for at the world position p goes:
// in the mode [SnapGrid] the closest corner of the grid of the layer it goes
// on ([Session.DefaultBand]), or of [Session.Grid] outside a world; p itself
// in the other modes.
func (s *Session) SnapNew(p gfx.Vec2) gfx.Vec2 {
	if s.snap != SnapGrid {
		return p
	}
	g := s.Grid()
	if s.world != nil {
		g = s.world.grid(s.DefaultBand())
	}
	return g.Snap(p, bothAxes)
}

// SetGridShown shows or hides the grid's lines. It does not change what
// [SnapGrid] does. Until it is called the grid shows in a prefab [Stage]
// and not in a document.
func (s *Session) SetGridShown(shown bool) {
	s.gridShownSet, s.gridShown = true, shown
}

// gridDrawn reports whether DrawFinal draws the grid now: when it is shown,
// except that a document's grid belongs to edit mode and a prefab stage keeps
// its grid in Play.
func (s *Session) gridDrawn() bool {
	return s.GridShown() && (s.cfg.Stage != nil || !s.play)
}

// GridShown reports whether the grid's lines are drawn: a document draws them
// in edit mode only, a prefab stage also in Play.
func (s *Session) GridShown() bool {
	if s.gridShownSet {
		return s.gridShown
	}
	return s.cfg.Stage != nil
}
