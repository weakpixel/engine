package worldedit

import (
	"errors"
	"fmt"
	"strings"

	"github.com/weakpixel/engine/jsonedit"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// AddTileset appends ts to the world's tilesets. The id must be new and not
// empty, and Source is the asset key of a .tsj tileset; the file is not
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
		return nil, fmt.Errorf("worldedit: tileset %q needs a source (a .tsj asset key)", ts.ID)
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

// RemoveTileset removes the tileset id. It is refused while a tile layer of
// a room uses it; the error names each such layer as room/layer.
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
	err = w.eachTileLayer(id, func(room string, _, _ int, l worldfile.MapLayer) error {
		users = append(users, room+"/"+l.ID)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(users) > 0 {
		return nil, fmt.Errorf("worldedit: tileset %q is used by the tile layers %s", id, strings.Join(users, ", "))
	}
	return done(jsonedit.Delete(doc, "tilesets", i))
}

// RenameTileset changes the id of the tileset id to newID, which must be new
// and not empty, and rewrites the "tileset" of every tile layer that uses
// it. Rooms that do not use it keep every byte.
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
	err = w.eachTileLayer(id, func(_ string, ri, li int, _ worldfile.MapLayer) error {
		next, err = set(next, newID, "rooms", ri, "mapLayers", li, "tileset")
		return err
	})
	return done(next, err)
}

// eachTileLayer calls f for every tile layer of every room that uses the
// tileset id, with the room's and the layer's index.
func (w *world) eachTileLayer(id string, f func(room string, ri, li int, l worldfile.MapLayer) error) error {
	for ri, ref := range w.f.Rooms {
		r, err := w.f.Room(ref.ID)
		if err != nil {
			return fmt.Errorf("worldedit: %w", err)
		}
		for li, l := range r.MapLayers {
			if l.Kind != worldfile.KindTiles || l.Tileset != id {
				continue
			}
			if err := f(ref.ID, ri, li, l); err != nil {
				return err
			}
		}
	}
	return nil
}
