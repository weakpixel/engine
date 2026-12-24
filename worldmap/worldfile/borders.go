package worldfile

import (
	"slices"
	"strings"
)

// Values of [File.Borders] and [RoomRef.Borders]: whether a traveler walks
// across the edges of a room into the rooms beside it.
const (
	BordersOpen   = "open"
	BordersClosed = "closed"
)

// Borders are the valid values of [File.Borders] and [RoomRef.Borders].
var Borders = []string{BordersOpen, BordersClosed}

// BordersOf returns the setting of the room: its own, else the world's, else
// [BordersClosed]. Two rooms connect when both are open and share an edge.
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
		e.add(path, "unknown value %q, want %s", v, strings.Join(Borders, " or "))
	}
}
