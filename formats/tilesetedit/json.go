package tilesetedit

import (
	"encoding/json"
	"fmt"
	"image"
	"slices"

	"github.com/weakpixel/engine/formats/tiled"
	"github.com/weakpixel/engine/support/jsonedit"
)

// jsonFormat edits a *.tsj text.
type jsonFormat struct{}

// jsonProperty is a property as Tiled writes it, in its key order.
type jsonProperty struct {
	Name         string `json:"name"`
	PropertyType string `json:"propertytype,omitempty"`
	Type         string `json:"type"`
	Value        any    `json:"value"`
}

// jsonTiles is what the edits need of a tileset: its members, which entry of
// "tiles" is which tile, and what is in it.
type jsonTiles struct {
	root  map[string]json.RawMessage
	Tiles []map[string]json.RawMessage `json:"tiles"`
}

func readJSONTiles(doc []byte) (jsonTiles, error) {
	var t jsonTiles
	if err := json.Unmarshal(doc, &t); err != nil {
		return t, err
	}
	return t, json.Unmarshal(doc, &t.root)
}

// id returns the local id of entry i.
func (t jsonTiles) id(i int) int {
	var id int
	_ = json.Unmarshal(t.Tiles[i]["id"], &id) // the text decoded as a tileset
	return id
}

// index returns the entry of the tile, or where in "tiles", which Tiled
// sorts by id, a new one goes.
func (t jsonTiles) index(id int) (i int, ok bool) {
	at := len(t.Tiles)
	for i := range t.Tiles {
		switch got := t.id(i); {
		case got == id:
			return i, true
		case got > id && at == len(t.Tiles):
			at = i
		}
	}
	return at, false
}

// find returns the members of an owner and the path to it; ok is false for a
// tile without an entry.
func (t jsonTiles) find(owner int) (members map[string]json.RawMessage, path []any, ok bool) {
	if owner == tilesetItself {
		return t.root, nil, true
	}
	i, ok := t.index(owner)
	if !ok {
		return nil, nil, false
	}
	return t.Tiles[i], []any{"tiles", i}, true
}

// propertyIndex returns the place of a property in a list, or the list's
// length.
func propertyIndex(list json.RawMessage, name string) int {
	var props []struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(list, &props)
	for j, p := range props {
		if p.Name == name {
			return j
		}
	}
	return len(props)
}

// at is path with steps added; it never shares path's array.
func at(path []any, steps ...any) []any { return append(slices.Clone(path), steps...) }

func (jsonFormat) set(doc []byte, owner int, p tiled.Property) ([]byte, error) {
	value := p.Value
	if c, ok := value.(tiled.Color); ok {
		value = c.String()
	}
	text, err := json.Marshal(jsonProperty{Name: p.Name, PropertyType: p.PropertyType, Type: p.Type, Value: value})
	if err != nil {
		return nil, err
	}
	t, err := readJSONTiles(doc)
	if err != nil {
		return nil, err
	}
	members, path, ok := t.find(owner)
	if !ok {
		return t.insert(doc, owner, fmt.Sprintf(`"properties":[%s]`, text))
	}
	list, ok := members["properties"]
	if !ok {
		return jsonedit.Set(doc, fmt.Appendf(nil, "[%s]", text), at(path, "properties")...)
	}
	return jsonedit.Set(doc, text, at(path, "properties", propertyIndex(list, p.Name))...)
}

// insert adds an entry for tile id with one member.
func (t jsonTiles) insert(doc []byte, id int, member string) ([]byte, error) {
	entry := fmt.Appendf(nil, `{"id":%d,%s}`, id, member)
	if len(t.Tiles) == 0 {
		return jsonedit.Set(doc, fmt.Appendf(nil, "[%s]", entry), "tiles")
	}
	i, _ := t.index(id)
	return jsonedit.Insert(doc, entry, i, "tiles")
}

func (jsonFormat) remove(doc []byte, owner int, name string) ([]byte, error) {
	t, err := readJSONTiles(doc)
	if err != nil {
		return nil, err
	}
	members, path, _ := t.find(owner)
	var props []json.RawMessage
	if err := json.Unmarshal(members["properties"], &props); err != nil {
		return nil, err
	}
	if len(props) > 1 {
		return jsonedit.Delete(doc, at(path, "properties", propertyIndex(members["properties"], name))...)
	}
	return t.drop(doc, owner, "properties")
}

// drop removes a member of an owner that has it, and the entry of a tile
// that has nothing else.
func (t jsonTiles) drop(doc []byte, owner int, member string) ([]byte, error) {
	members, path, _ := t.find(owner)
	if owner != tilesetItself && len(members) <= 2 { // "id" and the member
		return jsonFormat{}.removeTile(doc, owner)
	}
	return jsonedit.Delete(doc, at(path, member)...)
}

func (jsonFormat) removeTile(doc []byte, id int) ([]byte, error) {
	t, err := readJSONTiles(doc)
	if err != nil {
		return nil, err
	}
	if len(t.Tiles) == 1 {
		return jsonedit.Delete(doc, "tiles")
	}
	i, _ := t.index(id)
	return jsonedit.Delete(doc, "tiles", i)
}

func (jsonFormat) removeAnimation(doc []byte, id int) ([]byte, error) {
	t, err := readJSONTiles(doc)
	if err != nil {
		return nil, err
	}
	return t.drop(doc, id, "animation")
}

func (jsonFormat) rename(doc []byte, owner int, name, to string) ([]byte, error) {
	t, err := readJSONTiles(doc)
	if err != nil {
		return nil, err
	}
	text, err := json.Marshal(to)
	if err != nil {
		return nil, err
	}
	members, path, _ := t.find(owner)
	return jsonedit.Replace(doc, text, at(path, "properties", propertyIndex(members["properties"], name), "name")...)
}

func (jsonFormat) setAttr(doc []byte, owner int, name string, value any) ([]byte, error) {
	t, err := readJSONTiles(doc)
	if err != nil {
		return nil, err
	}
	members, path, ok := t.find(owner)
	_, has := members[name]
	if value == nil {
		if !has {
			return doc, nil
		}
		return t.drop(doc, owner, name)
	}
	text, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if !ok {
		return t.insert(doc, owner, fmt.Sprintf("%q:%s", name, text))
	}
	return jsonedit.Set(doc, text, at(path, name)...)
}

func (f jsonFormat) setImage(doc []byte, source string, size image.Point) ([]byte, error) {
	return setAttrs(f, doc, tilesetItself, attr{"image", source}, attr{"imagewidth", size.X}, attr{"imageheight", size.Y})
}

func (f jsonFormat) setOffset(doc []byte, p tiled.Point) ([]byte, error) {
	if p == (tiled.Point{}) {
		return f.setAttr(doc, tilesetItself, "tileoffset", nil)
	}
	return f.setAttr(doc, tilesetItself, "tileoffset", map[string]float64{"x": p.X, "y": p.Y})
}
