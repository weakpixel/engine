package script

import (
	"fmt"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/worldmap/worldfile"
)

// returnProp returns the property named by argument first of the call of fn
// from what read gives for r; nil for no room and for a missing property.
func returnProp(c *goscript.Call, fn string, first int, read func(*game.Room) worldfile.Props, r *game.Room) error {
	name, err := c.String(first)
	if err != nil {
		return fmt.Errorf("%s: argument 1: want a property name (string), got %s", fn, kindName(c.Arg(first)))
	}
	var props worldfile.Props
	if r != nil {
		props = read(r)
	}
	c.Return(propValue(props, name))
	return nil
}

// returnLayerProp is returnProp for a layer id and a property name.
func returnLayerProp(c *goscript.Call, fn string, first int, r *game.Room) error {
	layer, err := c.String(first)
	if err != nil {
		return fmt.Errorf("%s: argument 1: want a layer id (string), got %s", fn, kindName(c.Arg(first)))
	}
	name, err := c.String(first + 1)
	if err != nil {
		return fmt.Errorf("%s: argument 2: want a property name (string), got %s", fn, kindName(c.Arg(first+1)))
	}
	var props worldfile.Props
	if r != nil {
		props = r.LayerProps(layer)
	}
	c.Return(propValue(props, name))
	return nil
}

// propValue is the property name as a script value, nil when it is missing.
func propValue(p worldfile.Props, name string) goscript.Value {
	v, _ := p.Get(name)
	switch v := v.(type) {
	case string:
		return goscript.String(v)
	case bool:
		return goscript.Bool(v)
	case int:
		return goscript.Int(int64(v))
	case float64:
		return goscript.Float(v)
	}
	return goscript.Value{}
}
