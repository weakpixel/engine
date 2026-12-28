package script

import (
	"fmt"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/room"
	"github.com/weakpixel/engine/formats/tiled"
	"github.com/weakpixel/engine/runtime/tilemap"
	"github.com/weakpixel/engine/xmath"
)

// tileType is the value room.TileAt returns: a tile of a tileset, read-only.
// It points at the tile of the map as it was when the call ran.
var tileType = &goscript.Type{Name: "Tile"}

func init() {
	tileType.Fields = map[string]goscript.Field{
		"Class": {Get: func(_ *goscript.VM, v goscript.Value) (goscript.Value, error) {
			t, _ := goscript.HostPointer[tilemap.Tile](tileType, v)
			return goscript.String(t.Class), nil
		}},
	}
	tileType.Methods = map[string]func(*goscript.Call) error{
		"Prop": func(c *goscript.Call) error {
			name, err := c.String(1)
			if err != nil {
				return fmt.Errorf("Tile.Prop: argument 1: want a property name (string), got %s", kindName(c.Arg(1)))
			}
			t, _ := goscript.HostPointer[tilemap.Tile](tileType, c.Arg(0))
			var value goscript.Value
			if p, ok := t.Props.Get(name); ok {
				value = tilePropValue(p.Value)
			}
			c.Return(value)
			return nil
		},
	}
}

// tilePropValue is the value of a tile's custom property as a script value: a
// number (also the id an object property holds), string, bool or Color, nil for
// a class property.
func tilePropValue(v any) goscript.Value {
	switch v := v.(type) {
	case string:
		return goscript.String(v)
	case bool:
		return goscript.Bool(v)
	case int:
		return goscript.Int(int64(v))
	case float64:
		return goscript.Float(v)
	case tiled.Color:
		return ColorValue(gfx.Color(v))
	}
	return goscript.Value{}
}

// tileValue is t as a script value, nil without a tile.
func tileValue(t *tilemap.Tile, ok bool) goscript.Value {
	if !ok {
		return goscript.Value{}
	}
	return goscript.HostValue(tileType, t)
}

// tileArgs reads the arguments layer and pos of the call of fn, layer being
// argument first.
func tileArgs(c *goscript.Call, fn string, first int) (layer string, pos xmath.Vec2, err error) {
	if layer, err = c.String(first); err != nil {
		return "", pos, fmt.Errorf("%s: argument 1: want a layer id (string), got %s", fn, kindName(c.Arg(first)))
	}
	pos, ok := AsVec2(c.Arg(first + 1))
	if !ok {
		return "", pos, fmt.Errorf("%s: argument 2: want Vec2, got %s", fn, kindName(c.Arg(first+1)))
	}
	return layer, pos, nil
}

// roomTileAt is room.TileAt(layer, pos).
func (rt *Runtime) roomTileAt(c *goscript.Call) error {
	layer, pos, err := tileArgs(c, "room.TileAt", 0)
	if err != nil {
		return err
	}
	var tile goscript.Value
	if r := rt.roomAt(pos); r != nil {
		tile = tileValue(r.TileAt(layer, pos))
	}
	c.Return(tile)
	return nil
}

// roomAt returns the loaded room of the director at pos, or the current room
// where none is.
func (rt *Runtime) roomAt(pos xmath.Vec2) *game.Room {
	if d := ecs.GetResourceOrNil[room.Rooms](rt.world); d != nil {
		if r := d.At(pos); r != nil {
			return r
		}
	}
	return rt.currentRoom()
}

// currentRoom returns the room director's current room. Without a director,
// or with one that has entered no room (the level editor opens rooms itself),
// it is the engine's active room; nil without one.
func (rt *Runtime) currentRoom() *game.Room {
	if d := ecs.GetResourceOrNil[room.Rooms](rt.world); d != nil {
		if r := d.Current(); r != nil {
			return r
		}
	}
	return rt.engine.ActiveRoom()
}
