package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/weakpixel/engine/formats/fileformat"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/game/scriptgame"
)

// checkStartFlags checks the flags --world, --room and --spawn by
// themselves.
func checkStartFlags(s scriptgame.Start) error {
	switch {
	case s.World == "" && (s.Room != "" || s.Spawn != ""):
		return errors.New("--room and --spawn need --world")
	case s.World != "" && !fileformat.HasSuffix(s.World, worldfile.Suffix):
		return fmt.Errorf("--world %q is not a *%s file", s.World, worldfile.Suffix)
	}
	return nil
}

// checkStart checks that the chosen world and room exist, before a window
// opens. An exported game keeps its worlds in packs, so there the engine
// reports a missing one.
func checkStart(l layout, s scriptgame.Start) error {
	if s.World == "" || l.Exported {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(l.Assets, filepath.FromSlash(s.World)))
	if err != nil {
		return fmt.Errorf("--world %s: want an asset key, relative to %s: %w", s.World, l.Assets, err)
	}
	f, err := worldfile.Decode(data)
	if err != nil {
		return fmt.Errorf("--world %s: %w", s.World, err)
	}
	if _, ok := f.RoomRef(s.Room); !ok {
		ids := make([]string, len(f.Rooms))
		for i, r := range f.Rooms {
			ids[i] = r.ID
		}
		return fmt.Errorf("--room %q: %s has the rooms %s", s.Room, s.World, strings.Join(ids, ", "))
	}
	return nil
}
