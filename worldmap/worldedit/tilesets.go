package worldedit

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/weakpixel/engine/jsonedit"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// AddTileset appends ts to the world's tilesets. The id must be new and not
// empty, and Source is the asset key of a .tsj or .tsx tileset; the file is not
// read here (the world's loader reports a missing one).
func AddTileset(doc []byte, ts worldfile.Tileset) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	switch {
	case ts.ID == "":
		return nil, errors.New("worldedit: a tileset needs an id")
	case ts.Source == "":
		return nil, fmt.Errorf("worldedit: tileset %q needs a source (a .tsj or .tsx asset key)", ts.ID)
	}
	if _, ok := w.f.TilesetIndex(ts.ID); ok {
		return nil, fmt.Errorf("worldedit: the world already has a tileset %q", ts.ID)
	}
	text, err := marshal(ts)
	if err != nil {
		return nil, err
	}
	return done(jsonedit.Insert(doc, text, -1, "tilesets"))
}

// RemoveTileset removes the tileset id. It is refused while a tile layer
// lists it; the error names each such layer.
func RemoveTileset(doc []byte, id string) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	i, ok := w.f.TilesetIndex(id)
	if !ok {
		return nil, fmt.Errorf("worldedit: the world has no tileset %q", id)
	}
	var users []string
	for _, l := range w.f.Layers {
		if slices.Contains(l.Tilesets, id) {
			users = append(users, l.ID)
		}
	}
	if len(users) > 0 {
		return nil, fmt.Errorf("worldedit: tileset %q is used by the tile layers %s", id, strings.Join(users, ", "))
	}
	return done(jsonedit.Delete(doc, "tilesets", i))
}

// RenameTileset changes the id of the tileset id to newID, which must be new
// and not empty, and rewrites the tilesets of every tile layer that lists it
// and the "set" of every cell that names it. Rooms without such a cell keep
// every byte.
func RenameTileset(doc []byte, id, newID string) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	i, ok := w.f.TilesetIndex(id)
	if !ok {
		return nil, fmt.Errorf("worldedit: the world has no tileset %q", id)
	}
	switch {
	case newID == "":
		return nil, errors.New("worldedit: a tileset needs an id")
	case newID == id:
		return doc, nil
	}
	if _, taken := w.f.TilesetIndex(newID); taken {
		return nil, fmt.Errorf("worldedit: the world already has a tileset %q", newID)
	}
	next, err := set(doc, newID, "tilesets", i, "id")
	if err != nil {
		return done(nil, err)
	}
	for li, l := range w.f.Layers {
		j := slices.Index(l.Tilesets, id)
		if j < 0 {
			continue
		}
		if next, err = set(next, newID, "layers", li, "tilesets", j); err != nil {
			return done(nil, err)
		}
		next, err = w.eachTiles(next, l.ID, func(t worldfile.Tile) worldfile.Tile {
			if t.Set == id {
				t.Set = newID
			}
			return t
		})
		if err != nil {
			return nil, err
		}
	}
	return done(next, nil)
}
