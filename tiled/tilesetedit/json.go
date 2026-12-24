package tilesetedit

import (
	"encoding/json"
	"fmt"

	"github.com/weakpixel/engine/jsonedit"
	"github.com/weakpixel/engine/tiled"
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

// jsonTiles is what the edits need of a tileset: which entry of "tiles" is
// which tile, what is in it, and the names of its properties.
type jsonTiles struct {
	Tiles []map[string]json.RawMessage `json:"tiles"`
}

func readJSONTiles(doc []byte) (jsonTiles, error) {
	var t jsonTiles
	err := json.Unmarshal(doc, &t)
	return t, err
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

// property returns the place of a property in entry i's list, or the list's
// length.
func (t jsonTiles) property(i int, name string) int {
	var props []struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(t.Tiles[i]["properties"], &props)
	for j, p := range props {
		if p.Name == name {
			return j
		}
	}
	return len(props)
}

func (jsonFormat) set(doc []byte, id int, p tiled.Property) ([]byte, error) {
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
	i, ok := t.index(id)
	if !ok {
		entry := fmt.Appendf(nil, `{"id":%d,"properties":[%s]}`, id, text)
		if len(t.Tiles) == 0 {
			return jsonedit.Set(doc, fmt.Appendf(nil, "[%s]", entry), "tiles")
		}
		return jsonedit.Insert(doc, entry, i, "tiles")
	}
	if _, ok := t.Tiles[i]["properties"]; !ok {
		return jsonedit.Set(doc, fmt.Appendf(nil, "[%s]", text), "tiles", i, "properties")
	}
	return jsonedit.Set(doc, text, "tiles", i, "properties", t.property(i, p.Name))
}

func (jsonFormat) remove(doc []byte, id int, name string) ([]byte, error) {
	t, err := readJSONTiles(doc)
	if err != nil {
		return nil, err
	}
	i, _ := t.index(id)
	var props []json.RawMessage
	if err := json.Unmarshal(t.Tiles[i]["properties"], &props); err != nil {
		return nil, err
	}
	switch {
	case len(props) > 1:
		return jsonedit.Delete(doc, "tiles", i, "properties", t.property(i, name))
	case len(t.Tiles[i]) > 2: // more than "id" and "properties"
		return jsonedit.Delete(doc, "tiles", i, "properties")
	case len(t.Tiles) > 1:
		return jsonedit.Delete(doc, "tiles", i)
	}
	return jsonedit.Delete(doc, "tiles")
}

func (jsonFormat) rename(doc []byte, id int, name, to string) ([]byte, error) {
	t, err := readJSONTiles(doc)
	if err != nil {
		return nil, err
	}
	text, err := json.Marshal(to)
	if err != nil {
		return nil, err
	}
	i, _ := t.index(id)
	return jsonedit.Replace(doc, text, "tiles", i, "properties", t.property(i, name), "name")
}
