package tilesetedit

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/weakpixel/engine/formats/tiled"
)

// Lost is the data of tiles a changed grid took with it.
type Lost struct {
	// Tiles are the local ids past the new last tile that had a class,
	// properties, an animation or collision shapes.
	Tiles []int
	// Animations are the local ids of kept tiles that lost their animation,
	// because one of its frames is past the new last tile.
	Animations []int
}

// Any reports whether something was lost.
func (l Lost) Any() bool { return len(l.Tiles)+len(l.Animations) > 0 }

var errCollection = errors.New("tilesetedit: an image collection has an image per tile and no grid")

// New returns the text of a new *.tsj tileset named name that cuts the image
// source, a path relative to the tileset file, with g into as many tiles as
// size, the image's size in pixels, has room for.
func New(name, source string, size image.Point, g tiled.Grid) ([]byte, error) {
	if source == "" {
		return nil, errors.New("tilesetedit: a tileset needs an image")
	}
	columns, rows, err := g.Count(size.X, size.Y)
	if err != nil {
		return nil, fmt.Errorf("tilesetedit: %w", err)
	}
	// Tiled writes the keys in this order.
	text, err := json.MarshalIndent(struct {
		Columns     int    `json:"columns"`
		Image       string `json:"image"`
		ImageHeight int    `json:"imageheight"`
		ImageWidth  int    `json:"imagewidth"`
		Margin      int    `json:"margin"`
		Name        string `json:"name"`
		Spacing     int    `json:"spacing"`
		TileCount   int    `json:"tilecount"`
		TileHeight  int    `json:"tileheight"`
		TileWidth   int    `json:"tilewidth"`
		Type        string `json:"type"`
		Version     string `json:"version"`
	}{
		columns, source, size.Y, size.X, g.Margin, name, g.Spacing, columns * rows, g.TileHeight, g.TileWidth, "tileset", "1.10",
	}, "", " ")
	return done(append(text, '\n'), err)
}

// SetGrid cuts the tileset's image with g; size is the image's size in
// pixels, which the caller reads from the file. The columns and the tile
// count follow from both ([tiled.Grid.Count]). Tiles keep their local ids, so
// with another number of columns an id shows another part of the image. Data
// of ids past the new last tile is removed, and so are animations that show
// one. The grid and size the file already has change nothing. An image
// collection is an error.
func SetGrid(doc []byte, g tiled.Grid, size image.Point) ([]byte, Lost, error) {
	f, ts, err := open(doc)
	if err != nil {
		return nil, Lost{}, err
	}
	if ts.IsCollection() {
		return nil, Lost{}, errCollection
	}
	return setGrid(f, doc, ts, ts.Image, g, size)
}

// SetImage gives a single-image tileset the image source, a path relative to
// the tileset file, of size pixels, and cuts it with the present grid as
// [SetGrid] does.
func SetImage(doc []byte, source string, size image.Point) ([]byte, Lost, error) {
	f, ts, err := open(doc)
	if err != nil {
		return nil, Lost{}, err
	}
	if ts.IsCollection() {
		return nil, Lost{}, errCollection
	}
	if source == "" {
		return nil, Lost{}, errors.New("tilesetedit: a tileset needs an image")
	}
	return setGrid(f, doc, ts, source, ts.Grid(), size)
}

func setGrid(f format, doc []byte, ts *tiled.Tileset, source string, g tiled.Grid, size image.Point) ([]byte, Lost, error) {
	columns, rows, err := g.Count(size.X, size.Y)
	if err != nil {
		return nil, Lost{}, fmt.Errorf("tilesetedit: %w", err)
	}
	next := doc
	sameSize := size == image.Pt(ts.ImageWidth, ts.ImageHeight)
	if source != ts.Image || !sameSize {
		if next, err = f.setImage(next, source, size); err != nil {
			return nil, Lost{}, fmt.Errorf("tilesetedit: %w", err)
		}
	}
	if g == ts.Grid() && sameSize {
		// The columns and tile count stay as the file has them: they may
		// leave out empty cells at the end on purpose.
		next, err = done(next, nil)
		return next, Lost{}, err
	}
	count := columns * rows
	next, lost, err := removePast(f, next, ts, count)
	if err != nil {
		return nil, Lost{}, fmt.Errorf("tilesetedit: %w", err)
	}
	var attrs []attr
	change := func(name string, from, to int) {
		if from != to {
			attrs = append(attrs, attr{name, to})
		}
	}
	change("tilewidth", ts.TileWidth, g.TileWidth)
	change("tileheight", ts.TileHeight, g.TileHeight)
	change("margin", ts.Margin, g.Margin)
	change("spacing", ts.Spacing, g.Spacing)
	change("tilecount", ts.TileCount, count)
	change("columns", ts.Columns, columns)
	next, err = done(setAttrs(f, next, tilesetItself, attrs...))
	if err != nil {
		return nil, Lost{}, err
	}
	return next, lost, nil
}

// removePast removes the data of the tiles from count on, and the animations
// with a frame there.
func removePast(f format, doc []byte, ts *tiled.Tileset, count int) ([]byte, Lost, error) {
	var lost Lost
	var err error
	for _, t := range ts.Tiles {
		past := false
		for _, frame := range t.Animation {
			past = past || frame.TileID >= count
		}
		switch {
		case t.ID >= count:
			lost.Tiles = append(lost.Tiles, t.ID)
			doc, err = f.removeTile(doc, t.ID)
		case past:
			lost.Animations = append(lost.Animations, t.ID)
			doc, err = f.removeAnimation(doc, t.ID)
		}
		if err != nil {
			return nil, Lost{}, err
		}
	}
	return doc, lost, nil
}

// Settings are the settings of a tileset beside its image and grid.
type Settings struct {
	Name  string
	Class string
	// ScaleToCell is tilerendersize "grid": a map scales the tiles to its
	// own cells.
	ScaleToCell bool
	// Offset is the tileoffset: it moves every tile when drawn, in pixels.
	Offset tiled.Point
}

// SettingsOf returns the settings of a decoded tileset.
func SettingsOf(ts *tiled.Tileset) Settings {
	return Settings{Name: ts.Name, Class: ts.Class, ScaleToCell: ts.TileRenderSize == "grid", Offset: ts.TileOffset}
}

// SetSettings writes the settings that differ from the file's. No class, no
// scaling and no offset are Tiled's defaults and leave the file.
func SetSettings(doc []byte, s Settings) ([]byte, error) {
	f, ts, err := open(doc)
	if err != nil {
		return nil, err
	}
	for _, v := range []float64{s.Offset.X, s.Offset.Y} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("tilesetedit: %v is not an offset", v)
		}
	}
	old := SettingsOf(ts)
	var attrs []attr
	if s.Name != old.Name {
		attrs = append(attrs, attr{"name", s.Name})
	}
	if s.Class != old.Class {
		attrs = append(attrs, attr{"class", orNil(s.Class)})
	}
	if s.ScaleToCell != old.ScaleToCell {
		size := ""
		if s.ScaleToCell {
			size = "grid"
		}
		attrs = append(attrs, attr{"tilerendersize", orNil(size)})
	}
	next, err := setAttrs(f, doc, tilesetItself, attrs...)
	if err == nil && s.Offset != old.Offset {
		next, err = f.setOffset(next, s.Offset)
	}
	return done(next, err)
}

// SetTileClass sets the class of the tile with the local id; "" removes it.
// It is written where the file has it, "class" or "type", and as "type" when
// it has neither, as Tiled does since 1.10.
func SetTileClass(doc []byte, id int, class string) ([]byte, error) {
	f, t, err := openTile(doc, id)
	if err != nil {
		return nil, err
	}
	if class == t.Class {
		return doc, nil
	}
	// A tile may have both, and "class" wins when it is not empty: setting
	// "type" alone would then change nothing.
	next, err := setAttrs(f, doc, id, attr{"type", orNil(class)})
	if err != nil || class == "" {
		if err == nil {
			next, err = setAttrs(f, next, id, attr{"class", nil})
		}
		return done(next, err)
	}
	if ts, err := tiled.DecodeTileset(next); err == nil {
		if got, ok := ts.Tile(id); ok && got.Class == class {
			return next, nil
		}
	}
	return done(setAttrs(f, doc, id, attr{"class", class}))
}

// orNil is the value of an attribute that is left out when it is empty.
func orNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}
