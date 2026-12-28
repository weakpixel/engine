// Package tilecheck checks that the worlds of an asset library keep their
// tiles on the tile grid: rooms sit on whole tiles, and the tiles of every
// tileset a layer uses fill exactly one cell.
package tilecheck

import (
	"fmt"
	"io/fs"

	"github.com/weakpixel/engine/formats/tiled"
	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/runtime/asset/library"
)

// Findings returns a warning for every room and world grid of a world in the
// library fsys that is off the tile grid, and for every tileset of a tile
// layer that does not fit the world's tile size ([tiled.Tileset.FitsCell]).
// They are warnings, not errors, because a game loads and draws such a world.
// Files that are missing or do not parse are left to [library.Scan].
func Findings(fsys fs.FS) ([]library.Finding, error) {
	var out []library.Finding
	sets := tilesets{fsys: fsys, loaded: map[string]*tiled.Tileset{}}
	err := fs.WalkDir(fsys, ".", func(key string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || library.KindOf(key) != library.KindWorld {
			return err
		}
		data, err := fs.ReadFile(fsys, key)
		if err != nil {
			return err
		}
		f, err := worldfile.Decode(data)
		if err != nil {
			return nil
		}
		for _, err := range append(f.OffTiles(), misfits(f, sets)...) {
			out = append(out, library.Finding{Severity: library.Warning, Path: key, Msg: err.Error()})
		}
		return nil
	})
	return out, err
}

// misfits returns an error for each tileset of each tile layer of f whose
// tiles do not fill exactly one cell.
func misfits(f *worldfile.File, sets tilesets) []error {
	sources := map[string]string{}
	for _, t := range f.Tilesets {
		sources[t.ID] = t.Source
	}
	var out []error
	for _, l := range f.Layers {
		for _, id := range l.Tilesets {
			ts := sets.load(sources[id])
			if ts == nil {
				continue
			}
			if err := ts.FitsCell(f.TileSize.X, f.TileSize.Y); err != nil {
				out = append(out, fmt.Errorf("layers[%s].tilesets: %q does not fit: %w", l.ID, id, err))
			}
		}
	}
	return out
}

// tilesets reads the tilesets of a library, each one once.
type tilesets struct {
	fsys   fs.FS
	loaded map[string]*tiled.Tileset
}

// load returns the tileset key, nil when it cannot be read or decoded.
func (s tilesets) load(key string) *tiled.Tileset {
	ts, ok := s.loaded[key]
	if ok {
		return ts
	}
	if data, err := fs.ReadFile(s.fsys, key); err == nil {
		if decoded, err := tiled.DecodeTileset(data); err == nil {
			ts = decoded
		}
	}
	s.loaded[key] = ts
	return ts
}
