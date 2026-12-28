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
	"image"
	"math"

	"github.com/weakpixel/engine/formats/tiled"
)

// tilesetItself is the owner of the tileset's own properties and attributes;
// any other owner is the local id of a tile.
const tilesetItself = -1

// format makes the edits in one of the two formats. The functions get a text
// that decodes and arguments that were checked. An owner is tilesetItself or
// a tile's local id.
type format interface {
	// set writes p over the owner's property of that name, or adds it last.
	set(doc []byte, owner int, p tiled.Property) ([]byte, error)
	// remove deletes a property the owner has. With the last one goes the
	// owner's list, and a tile's entry if nothing else is in it.
	remove(doc []byte, owner int, name string) ([]byte, error)
	// rename changes the name of a property the owner has.
	rename(doc []byte, owner int, name, to string) ([]byte, error)
	// setAttr sets a plain attribute (a string or a number); nil removes it.
	setAttr(doc []byte, owner int, name string, value any) ([]byte, error)
	setImage(doc []byte, source string, size image.Point) ([]byte, error)
	// setOffset sets the tileoffset; a zero one is removed.
	setOffset(doc []byte, p tiled.Point) ([]byte, error)
	// removeTile deletes the entry of a tile that has one.
	removeTile(doc []byte, id int) ([]byte, error)
	// removeAnimation deletes the animation of a tile that has one, and its
	// entry if nothing else is in it.
	removeAnimation(doc []byte, id int) ([]byte, error)
}

// attr is an attribute with its new value (format.setAttr).
type attr struct {
	name  string
	value any
}

// setAttrs sets several attributes of one owner.
func setAttrs(f format, doc []byte, owner int, attrs ...attr) ([]byte, error) {
	for _, a := range attrs {
		var err error
		if doc, err = f.setAttr(doc, owner, a.name, a.value); err != nil {
			return nil, err
		}
	}
	return doc, nil
}

// SetTileProp sets a custom property of the tile with the local id. A
// property the tile has keeps its place, a new one goes last; a tile the
// file has no entry for gets one. p.Value must match p.Type as
// [tiled.Property] documents; an empty Type is "string". A "class" value is
// an error: its members carry types the engine does not read.
func SetTileProp(doc []byte, id int, p tiled.Property) ([]byte, error) {
	f, _, err := openTile(doc, id)
	if err != nil {
		return nil, err
	}
	return setProp(f, doc, id, p)
}

// RemoveTileProp removes a custom property of the tile with the local id.
// Removing a missing one changes nothing.
func RemoveTileProp(doc []byte, id int, name string) ([]byte, error) {
	f, t, err := openTile(doc, id)
	if err != nil {
		return nil, err
	}
	return removeProp(f, doc, id, t.Props, name)
}

// RenameTileProp gives a custom property of the tile with the local id the
// name to. It keeps its value, of any type, and its place. A missing
// property, an empty name and a name that is taken are errors.
func RenameTileProp(doc []byte, id int, name, to string) ([]byte, error) {
	f, t, err := openTile(doc, id)
	if err != nil {
		return nil, err
	}
	return renameProp(f, doc, id, t.Props, name, to)
}

// SetProp sets a custom property of the tileset itself, as [SetTileProp]
// does for a tile.
func SetProp(doc []byte, p tiled.Property) ([]byte, error) {
	f, _, err := open(doc)
	if err != nil {
		return nil, err
	}
	return setProp(f, doc, tilesetItself, p)
}

// RemoveProp removes a custom property of the tileset itself. Removing a
// missing one changes nothing.
func RemoveProp(doc []byte, name string) ([]byte, error) {
	f, ts, err := open(doc)
	if err != nil {
		return nil, err
	}
	return removeProp(f, doc, tilesetItself, ts.Props, name)
}

// RenameProp renames a custom property of the tileset itself, as
// [RenameTileProp] does for a tile.
func RenameProp(doc []byte, name, to string) ([]byte, error) {
	f, ts, err := open(doc)
	if err != nil {
		return nil, err
	}
	return renameProp(f, doc, tilesetItself, ts.Props, name, to)
}

func setProp(f format, doc []byte, owner int, p tiled.Property) ([]byte, error) {
	if p.Type == "" {
		p.Type = "string"
	}
	if p.Name == "" {
		return nil, errNoName
	}
	if err := checkValue(p); err != nil {
		return nil, fmt.Errorf("tilesetedit: property %q: %w", p.Name, err)
	}
	return done(f.set(doc, owner, p))
}

func removeProp(f format, doc []byte, owner int, props tiled.Properties, name string) ([]byte, error) {
	if _, ok := props.Get(name); !ok {
		return doc, nil
	}
	return done(f.remove(doc, owner, name))
}

func renameProp(f format, doc []byte, owner int, props tiled.Properties, name, to string) ([]byte, error) {
	if _, ok := props.Get(name); !ok {
		return nil, fmt.Errorf("tilesetedit: %s has no property %q", ownerText(owner), name)
	}
	if name == to {
		return doc, nil
	}
	if to == "" {
		return nil, errNoName
	}
	if _, ok := props.Get(to); ok {
		return nil, fmt.Errorf("tilesetedit: %s already has a property %q", ownerText(owner), to)
	}
	return done(f.rename(doc, owner, name, to))
}

var errNoName = errors.New("tilesetedit: a property needs a name")

// ownerText names an owner in an error.
func ownerText(owner int) string {
	if owner == tilesetItself {
		return "the tileset"
	}
	return fmt.Sprintf("tile %d", owner)
}

// open checks the text and returns its format and the tileset.
func open(doc []byte) (format, *tiled.Tileset, error) {
	ts, err := tiled.DecodeTileset(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("tilesetedit: %w", err)
	}
	if tiled.IsXML(doc) {
		return xmlFormat{}, ts, nil
	}
	return jsonFormat{}, ts, nil
}

// openTile is open for an edit of the tile with the local id, which it
// returns; a tile without an entry is empty.
func openTile(doc []byte, id int) (format, *tiled.Tile, error) {
	f, ts, err := open(doc)
	if err != nil {
		return nil, nil, err
	}
	if t, ok := ts.Tile(id); ok {
		return f, t, nil
	}
	// A collection lists every tile it has, a single image only those with
	// data.
	if ts.IsCollection() || id < 0 || id >= ts.TileCount {
		return nil, nil, fmt.Errorf("tilesetedit: the tileset has no tile %d", id)
	}
	return f, &tiled.Tile{ID: id}, nil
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
