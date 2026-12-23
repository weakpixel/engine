// Package tilesetedit changes the text of a Tiled tileset (*.tsj or *.tsx):
// text in, text out, with every byte that an edit does not concern kept, so a
// file written by Tiled shows a small diff and still opens there. It is for
// editor hosts and tools; it imports the standard library, package tiled and
// jsonedit only.
//
// The format is told from the content, as [tiled.DecodeTileset] does. A text
// that does not decode, and an edit whose result would not, are errors; the
// text is then unchanged. Errors start with "tilesetedit: ".
package tilesetedit

import (
	"errors"
	"fmt"
	"math"

	"github.com/weakpixel/engine/tiled"
)

// format edits the properties of one tile in one of the two formats. The
// functions get a text that decodes and arguments that were checked.
type format interface {
	// set writes p over the tile's property of that name, or adds it last.
	set(doc []byte, id int, p tiled.Property) ([]byte, error)
	// remove deletes a property the tile has. With the last one goes the
	// tile's list, and the tile's entry if nothing else is in it.
	remove(doc []byte, id int, name string) ([]byte, error)
	// rename changes the name of a property the tile has.
	rename(doc []byte, id int, name, to string) ([]byte, error)
}

// SetTileProp sets a custom property of the tile with the local id. A
// property the tile has keeps its place, a new one goes last; a tile the
// file has no entry for gets one. p.Value must match p.Type as
// [tiled.Property] documents; an empty Type is "string". A "class" value is
// an error: its members carry types the engine does not read.
func SetTileProp(doc []byte, id int, p tiled.Property) ([]byte, error) {
	if p.Type == "" {
		p.Type = "string"
	}
	if p.Name == "" {
		return nil, errors.New("tilesetedit: a property needs a name")
	}
	if err := checkValue(p); err != nil {
		return nil, fmt.Errorf("tilesetedit: property %q: %w", p.Name, err)
	}
	f, _, err := open(doc, id)
	if err != nil {
		return nil, err
	}
	return done(f.set(doc, id, p))
}

// RemoveTileProp removes a custom property of the tile with the local id.
// Removing a missing one changes nothing.
func RemoveTileProp(doc []byte, id int, name string) ([]byte, error) {
	f, props, err := open(doc, id)
	if err != nil {
		return nil, err
	}
	if _, ok := props.Get(name); !ok {
		return doc, nil
	}
	return done(f.remove(doc, id, name))
}

// RenameTileProp gives a custom property of the tile with the local id the
// name to. It keeps its value, of any type, and its place. A missing
// property, an empty name and a name that is taken are errors.
func RenameTileProp(doc []byte, id int, name, to string) ([]byte, error) {
	f, props, err := open(doc, id)
	if err != nil {
		return nil, err
	}
	if _, ok := props.Get(name); !ok {
		return nil, fmt.Errorf("tilesetedit: tile %d has no property %q", id, name)
	}
	if name == to {
		return doc, nil
	}
	if to == "" {
		return nil, errors.New("tilesetedit: a property needs a name")
	}
	if _, ok := props.Get(to); ok {
		return nil, fmt.Errorf("tilesetedit: tile %d already has a property %q", id, to)
	}
	return done(f.rename(doc, id, name, to))
}

// open checks the text and the tile id, and returns the text's format and
// the tile's present properties.
func open(doc []byte, id int) (format, tiled.Properties, error) {
	ts, err := tiled.DecodeTileset(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("tilesetedit: %w", err)
	}
	t, ok := ts.Tile(id)
	if !ok {
		// A collection lists every tile it has, a single image only those
		// with data.
		if ts.IsCollection() || id < 0 || id >= ts.TileCount {
			return nil, nil, fmt.Errorf("tilesetedit: the tileset has no tile %d", id)
		}
		t = &tiled.Tile{}
	}
	if tiled.IsXML(doc) {
		return xmlFormat{}, t.Props, nil
	}
	return jsonFormat{}, t.Props, nil
}

// done checks the result of an edit.
func done(doc []byte, err error) ([]byte, error) {
	if err == nil {
		_, err = tiled.DecodeTileset(doc)
	}
	if err != nil {
		return nil, fmt.Errorf("tilesetedit: %w", err)
	}
	return doc, nil
}

// checkValue reports a value that does not match its type.
func checkValue(p tiled.Property) error {
	ok := false
	switch p.Type {
	case "string", "file":
		_, ok = p.Value.(string)
	case "color":
		_, ok = p.Value.(tiled.Color)
	case "int", "object":
		_, ok = p.Value.(int)
	case "bool":
		_, ok = p.Value.(bool)
	case "float":
		var f float64
		if f, ok = p.Value.(float64); ok && (math.IsNaN(f) || math.IsInf(f, 0)) {
			return fmt.Errorf("%v is not a value a file can hold", f)
		}
	default:
		return fmt.Errorf("a value of type %q cannot be set", p.Type)
	}
	if !ok {
		return fmt.Errorf("the value %v (%T) is not of type %q", p.Value, p.Value, p.Type)
	}
	return nil
}
