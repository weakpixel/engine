package editor

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/gfx"
)

// The colours are premultiplied (color.RGBA), so a translucent white has
// R=G=B=A; a component above A would saturate to opaque.
var (
	gridColor      = color.RGBA{R: 18, G: 18, B: 18, A: 18}
	gridMajorColor = color.RGBA{R: 40, G: 40, B: 40, A: 40}
	// A world's lines are stronger: they lie over painted tiles, not on a
	// stage's plain background.
	worldGridColor      = color.RGBA{R: 40, G: 40, B: 40, A: 40}
	worldGridMajorColor = color.RGBA{R: 80, G: 80, B: 80, A: 80}
	axisXColor          = color.RGBA{R: 172, G: 52, B: 52, A: 190}
	axisYColor          = color.RGBA{R: 60, G: 149, B: 67, A: 190}
)

const (
	// gridMajorEvery makes every n-th grid line brighter.
	gridMajorEvery = 8
	// minGridPixels is the smallest grid step in window pixels that is
	// drawn; a denser grid would only be noise, so it shows every
	// gridMajorEvery-th line instead (coarseGridStep).
	minGridPixels = 4
)

// drawGrid draws the lines of the active grid ([Session.ActiveGrid]) in
// window pixels over the game's picture. Every gridMajorEvery-th line is
// brighter. Zoomed out so far that cells are under minGridPixels, it draws
// fewer lines ([coarseGridStep]).
func (s *Session) drawGrid(screen ebiten.FinalScreen) {
	b := screen.Bounds()
	w, h := float32(b.Dx()), float32(b.Dy())
	// The window position of the world origin and the grid step in pixels
	// come from mapping one grid cell.
	g := s.ActiveGrid()
	cell := s.windowRect(gfx.Rect{Min: g.Origin, Max: g.Origin.Add(g.CellSize)})
	ox, oy := cell.Min.X, cell.Min.Y
	px, py := cell.Max.X-cell.Min.X, cell.Max.Y-cell.Min.Y
	if px <= 0 || py <= 0 {
		return
	}
	line, major := gridColor, gridMajorColor
	if s.world != nil {
		line, major = worldGridColor, worldGridMajorColor
	}
	lines := func(origin, size, length float32, vertical bool) {
		first := int(math.Floor(float64(-origin / size)))
		last := int(math.Ceil(float64((length - origin) / size)))
		for k := first; k <= last; k++ {
			c := line
			if k%gridMajorEvery == 0 {
				c = major
			}
			at := origin + float32(k)*size
			if vertical {
				s.fillRect(screen, at, 0, 1, h, c)
			} else {
				s.fillRect(screen, 0, at, w, 1, c)
			}
		}
	}
	lines(ox, coarseGridStep(px), w, true)
	lines(oy, coarseGridStep(py), h, false)
}

// coarseGridStep returns the distance between the drawn lines, in window
// pixels, of a grid whose cells are step (greater than 0) window pixels: step
// itself, or times gridMajorEvery as often as needed to reach minGridPixels.
// So a whole world on screen still shows a grid, and its lines stay on cell
// edges.
func coarseGridStep(step float32) float32 {
	for step < minGridPixels {
		step *= gridMajorEvery
	}
	return step
}

// drawAxes draws the origin axes of a [Stage] in window pixels: X red, Y
// green, crossing at the world origin.
func (s *Session) drawAxes(screen ebiten.FinalScreen) {
	b := screen.Bounds()
	w, h := float32(b.Dx()), float32(b.Dy())
	o := s.windowRect(gfx.Rect{})
	s.fillRect(screen, 0, o.Min.Y, w, 1, axisXColor)
	s.fillRect(screen, o.Min.X, 0, 1, h, axisYColor)
}

// InStage reports whether the session is a prefab [Stage].
func (s *Session) InStage() bool { return s.cfg.Stage != nil }
