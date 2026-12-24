package worldfile

import (
	"slices"
	"strings"
)

// Values of [File.Borders] and [RoomRef.Borders]: whether a traveler walks
// across the edges of a room into the rooms beside it. BordersSlide is open,
// but the view stays inside the room and slides to the next one when the
// traveler goes there, while the game holds.
const (
	BordersOpen   = "open"
	BordersSlide  = "slide"
	BordersClosed = "closed"
)

// Borders are the valid values of [File.Borders] and [RoomRef.Borders].
var Borders = []string{BordersOpen, BordersSlide, BordersClosed}

// BordersOf returns the setting of the room: its own, else the world's, else
// [BordersClosed]. Two rooms connect when neither is closed and they
// share an edge; crossing it slides when either has BordersSlide.
func (f *File) BordersOf(r *RoomRef) string {
	switch {
	case r.Borders != "":
		return r.Borders
	case f.Borders != "":
		return f.Borders
	}
	return BordersClosed
}

// checkBorders reports a value that is neither empty nor one of [Borders].
func checkBorders(e *errs, path, v string) {
	if v != "" && !slices.Contains(Borders, v) {
		e.add(path, "unknown value %q, want one of %s", v, strings.Join(Borders, ", "))
	}
}
