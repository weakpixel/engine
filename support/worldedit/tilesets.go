package worldedit

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/support/jsonedit"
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

// TilesetUse is where a world uses a tileset: what [RemoveTileset] takes
// with it.
type TilesetUse struct {
	// Layers are the ids of the tile layers that list the tileset, in the
	// world's order.
	Layers []string
	// Cells counts the cells of those layers, in every room, that show a
	// tile of the tileset.
	Cells int
	// MaxID is the highest local tile id those cells show, -1 for none. A
	// tileset with fewer tiles than that breaks the rooms that show it.
	MaxID int
	// Only are the layers among Layers that list no other tileset: a
	// tileset they need cannot be removed.
	Only []string
}

// TilesetUsage returns where the world uses the tileset id. It reads the
// rooms' cells: its cost grows with the world's tile layers.
func TilesetUsage(doc []byte, id string) (TilesetUse, error) {
	w, err := open(doc)
	if err != nil {
		return TilesetUse{}, err
	}
	if _, ok := w.f.TilesetIndex(id); !ok {
		return TilesetUse{}, fmt.Errorf("worldedit: the world has no tileset %q", id)
	}
	return w.tilesetUse(id)
}

// tilesetUse is TilesetUsage on an open world.
func (w *world) tilesetUse(id string) (TilesetUse, error) {
	u := TilesetUse{MaxID: -1}
	for _, l := range w.f.Layers {
		if !slices.Contains(l.Tilesets, id) {
			continue
		}
		u.Layers = append(u.Layers, l.ID)
		if len(l.Tilesets) == 1 {
			u.Only = append(u.Only, l.ID)
		}
		for _, ref := range w.f.Rooms {
			r, err := w.f.Room(ref.ID)
			if err != nil {
				return TilesetUse{}, fmt.Errorf("worldedit: %w", err)
			}
			for _, t := range r.Layers[l.ID].Tiles {
				if !t.Empty && l.TilesetOf(t) == id {
					u.Cells++
					u.MaxID = max(u.MaxID, t.ID)
				}
			}
		}
	}
	return u, nil
}

// RemoveTileset removes the tileset id, also from the tile layers that list
// it: the cells of its tiles become empty, and every other cell keeps its
// tile (when the layer's first tileset changes, a cell without a set names
// the old first one and a cell of the new first one loses its set). It is
// refused while a tile layer lists no other tileset, since a tile layer
// needs one; the error names those layers. See [TilesetUsage] for what it
// takes with it.
func RemoveTileset(doc []byte, id string) ([]byte, error) {
	w, err := open(doc)
	if err != nil {
		return nil, err
	}
	i, ok := w.f.TilesetIndex(id)
	if !ok {
		return nil, fmt.Errorf("worldedit: the world has no tileset %q", id)
	}
	u, err := w.tilesetUse(id)
	if err != nil {
		return nil, err
	}
	if len(u.Only) > 0 {
		return nil, fmt.Errorf("worldedit: tileset %q is the only tileset of the tile layers %s: give them another tileset or delete them first", id, strings.Join(u.Only, ", "))
	}
	next := doc
	for li, l := range w.f.Layers {
		j := slices.Index(l.Tilesets, id)
		if j < 0 {
			continue
		}
		kept := slices.Delete(slices.Clone(l.Tilesets), j, j+1)
		if next, err = set(next, kept, "layers", li, "tilesets"); err != nil {
			return done(nil, err)
		}
		next, err = w.eachTiles(next, l.ID, func(t worldfile.Tile) worldfile.Tile {
			ts := l.TilesetOf(t)
			if ts == id {
				return worldfile.Tile{Empty: true}
			}
			if ts == kept[0] {
				ts = ""
			}
			t.Set = ts
			return t
		})
		if err != nil {
			return nil, err
		}
	}
	return done(jsonedit.Delete(next, "tilesets", i))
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
