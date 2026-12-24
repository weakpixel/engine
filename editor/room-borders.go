package editor

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/engine/gfx"
)

// Two rooms with open borders connect where they share an edge: the hero
// walks from one into the other without an exit (package room). The overview
// marks these edges, so that it shows where a world is open.

// openBorderColor marks a shared edge of two open rooms, slideBorderColor
// one where the view slides, and openBorderWidth is the width of the mark in
// gizmo pixels.
var (
	openBorderColor  = color.RGBA{R: 110, G: 230, B: 140, A: 255}
	slideBorderColor = color.RGBA{R: 110, G: 180, B: 255, A: 255}
)

const openBorderWidth = 3

// openBorder is an edge that two open rooms share, as a rectangle without a
// width or without a height, in world pixels.
type openBorder struct {
	edge   gfx.Rect
	slides bool
}

// openBorders returns the edges that open rooms share. Overlapping rooms
// share none.
func openBorders(rooms []Room) []openBorder {
	var out []openBorder
	for i, a := range rooms {
		for _, b := range rooms[:i] {
			if !a.Open || !b.Open || overlaps(a.Rect(), b.Rect()) {
				continue
			}
			// Rooms that touch share a line, up to a rounding error on the
			// axis they are apart on.
			edge := gfx.Rect{Min: a.Position.Max(b.Position), Max: a.Rect().Max.Min(b.Rect().Max)}
			w, h := edge.W(), edge.H()
			if min(w, h) >= -overlapTolerance && max(w, h) > overlapTolerance {
				out = append(out, openBorder{edge: edge, slides: a.Slides || b.Slides})
			}
		}
	}
	return out
}

// drawOpenBorders draws the marks of the open borders over the outlines.
func (s *Session) drawOpenBorders(screen ebiten.FinalScreen) {
	for _, b := range openBorders(s.world.rooms) {
		c := openBorderColor
		if b.slides {
			c = slideBorderColor
		}
		r := s.windowRect(b.edge).Grow(openBorderWidth * s.gizmoPx() / 2)
		s.fillRect(screen, r.Min.X, r.Min.Y, r.W(), r.H(), c)
	}
}
