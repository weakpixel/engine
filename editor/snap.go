package editor

import "fmt"

// SnapMode says how far a drag rounds the position it moves: the object
// under the cursor, an arrow of the move handle and the end point of a tween
// motion all follow it. The rounding is of the position, not of the
// distance moved, so an object that starts off the grid lands on it.
type SnapMode uint8

const (
	// SnapPixel rounds to whole world units. It is the zero value, so the
	// default: a pixel game's art is at whole positions, and fractions only
	// blur sprites and add noise to the files.
	SnapPixel SnapMode = iota
	// SnapGrid rounds to multiples of the session's grid step ([Session.Grid]),
	// whether or not the grid is drawn.
	SnapGrid
	// SnapFree does not round.
	SnapFree
)

// String returns the mode's name in the protocol and in the project file:
// "pixel", "grid" or "free".
func (m SnapMode) String() string {
	switch m {
	case SnapPixel:
		return "pixel"
	case SnapGrid:
		return "grid"
	case SnapFree:
		return "free"
	}
	return fmt.Sprintf("SnapMode(%d)", uint8(m))
}

// ParseSnapMode returns the mode named s ("pixel", "grid" or "free"); any
// other text is an error that lists the names.
func ParseSnapMode(s string) (SnapMode, error) {
	for _, m := range []SnapMode{SnapPixel, SnapGrid, SnapFree} {
		if m.String() == s {
			return m, nil
		}
	}
	return 0, fmt.Errorf("editor: unknown snap mode %q (want pixel, grid or free)", s)
}

// SetSnap sets the mode drags start in. Holding Alt during a drag makes it
// [SnapFree]; holding Ctrl or Meta makes it [SnapGrid], or [SnapPixel] when
// the mode already is [SnapGrid]. Alt wins over Ctrl and Meta, and the keys
// are read on every tick of the drag. It panics on a mode that does not
// exist.
func (s *Session) SetSnap(m SnapMode) {
	if m > SnapFree {
		panic(fmt.Sprintf("editor: unknown snap mode %d", uint8(m)))
	}
	s.snap = m
}

// Snap returns the mode drags start in, without the held keys.
func (s *Session) Snap() SnapMode { return s.snap }

// snapMode is the mode of the drag in progress: the session's, changed by
// the modifiers held this tick.
func (s *Session) snapMode() SnapMode {
	switch {
	case s.alt:
		return SnapFree
	case s.ctrl && s.snap == SnapGrid:
		return SnapPixel
	case s.ctrl:
		return SnapGrid
	}
	return s.snap
}

// snapStep is the multiple a dragged position is rounded to: 0 for none
// (free), 1 for pixels, else the grid step.
func (s *Session) snapStep() float32 {
	switch s.snapMode() {
	case SnapPixel:
		return 1
	case SnapGrid:
		return s.Grid()
	}
	return 0
}
