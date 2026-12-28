package script

import (
	"fmt"
	"unsafe"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/room"
	"github.com/weakpixel/engine/runtime/tilemap"
	"github.com/weakpixel/engine/xmath"
)

// roomType is the value room.Load, room.Current and the like return: an inline handle into the
// runtime's room table (slot and generation), so a value kept after
// room.Unload, or after the pop of the scene that owned the room, is
// detected instead of reaching an unloaded game.Room. Its methods read
// the room; on a stale handle they return zero values and Loaded is
// false.
var roomType = &goscript.Type{Name: "Room", Inline: true}

// roomSlot is one entry of the room table. gen counts the rooms the
// slot held, so an old handle does not match a new room.
type roomSlot struct {
	r   *game.Room
	gen uint32
}

func init() {
	roomType.Methods = map[string]func(*goscript.Call) error{
		"Done":    roomMethod(func(r *game.Room) goscript.Value { return goscript.Bool(r.Done()) }),
		"Spawned": roomMethod(func(r *game.Room) goscript.Value { return goscript.Bool(r.Spawned()) }),
		"World":   roomMethod(func(r *game.Room) goscript.Value { return goscript.String(r.World()) }),
		"ID":      roomMethod(func(r *game.Room) goscript.Value { return goscript.String(r.ID()) }),
		"Path":    roomMethod(func(r *game.Room) goscript.Value { return goscript.String(r.Path()) }),
		"Err": roomMethod(func(r *game.Room) goscript.Value {
			if err := r.Err(); err != nil {
				return goscript.String(err.Error())
			}
			return goscript.String("")
		}),
		"TileAt": func(c *goscript.Call) error {
			layer, pos, err := tileArgs(c, "Room.TileAt", 1)
			if err != nil {
				return err
			}
			var tile goscript.Value
			if r, ok := runtimeOf(c.VM()).roomOf(c.Arg(0)); ok {
				tile = tileValue(r.TileAt(layer, pos))
			}
			c.Return(tile)
			return nil
		},
		"Prop": func(c *goscript.Call) error {
			r, _ := runtimeOf(c.VM()).roomOf(c.Arg(0))
			return returnProp(c, "Room.Prop", 1, (*game.Room).Props, r)
		},
		"WorldProp": func(c *goscript.Call) error {
			r, _ := runtimeOf(c.VM()).roomOf(c.Arg(0))
			return returnProp(c, "Room.WorldProp", 1, (*game.Room).WorldProps, r)
		},
		"LayerProp": func(c *goscript.Call) error {
			r, _ := runtimeOf(c.VM()).roomOf(c.Arg(0))
			return returnLayerProp(c, "Room.LayerProp", 1, r)
		},
		"Loaded": func(c *goscript.Call) error {
			_, ok := runtimeOf(c.VM()).roomOf(c.Arg(0))
			c.Return(goscript.Bool(ok))
			return nil
		},
		"Bounds": func(c *goscript.Call) error {
			rt := runtimeOf(c.VM())
			var rect xmath.Rect
			if r, ok := rt.roomOf(c.Arg(0)); ok {
				rect = r.Bounds()
			}
			c.Return(rt.StructValue(rectRType, unsafe.Pointer(&rect)))
			return nil
		},
	}
	roomType.String = func(v goscript.Value) string { return "Room" }
}

// roomMethod is a method that reads a loaded room, or returns nil for a
// stale handle.
func roomMethod(read func(*game.Room) goscript.Value) func(*goscript.Call) error {
	return func(c *goscript.Call) error {
		if r, ok := runtimeOf(c.VM()).roomOf(c.Arg(0)); ok {
			c.Return(read(r))
		} else {
			c.Return(goscript.Value{})
		}
		return nil
	}
}

// roomValue returns the handle of r, nil for a nil r: the one it has, so
// that two handles of a room are equal, or a free slot of the room table.
func (rt *Runtime) roomValue(r *game.Room) goscript.Value {
	if r == nil {
		return goscript.Value{}
	}
	slot := -1
	for i, s := range rt.rooms {
		if s.r == r {
			return roomType.Make(uint64(i) | uint64(s.gen)<<32)
		}
		if slot < 0 && (s.r == nil || s.r.Unloaded()) {
			slot = i
		}
	}
	if slot < 0 {
		slot = len(rt.rooms)
		rt.rooms = append(rt.rooms, roomSlot{})
	}
	s := &rt.rooms[slot]
	s.r = r
	s.gen++
	return roomType.Make(uint64(slot) | uint64(s.gen)<<32)
}

// roomOf returns the room v is a handle of, and false for another value
// or a stale handle. A room that was unloaded behind the script's back
// (its scene was popped) frees its slot here.
func (rt *Runtime) roomOf(v goscript.Value) (*game.Room, bool) {
	bits, ok := roomType.Bits(v)
	if !ok {
		return nil, false
	}
	slot, gen := int(uint32(bits)), uint32(bits>>32)
	if slot >= len(rt.rooms) || rt.rooms[slot].gen != gen || rt.rooms[slot].r == nil {
		return nil, false
	}
	r := rt.rooms[slot].r
	if r.Unloaded() {
		rt.rooms[slot].r = nil
		return nil, false
	}
	return r, true
}

// addRoomQueries registers the functions that return the rooms of the
// director. They return nil, or an empty list, without one.
func (rt *Runtime) addRoomQueries(env *goscript.Env) {
	director := func() *room.Rooms { return ecs.GetResourceOrNil[room.Rooms](rt.world) }
	env.Func("room.Current", func(c *goscript.Call) error {
		c.Return(rt.roomValue(rt.currentRoom()))
		return nil
	})
	env.Func("room.At", func(c *goscript.Call) error {
		pos, ok := AsVec2(c.Arg(0))
		if !ok {
			return fmt.Errorf("room.At: argument 1: want Vec2, got %s", kindName(c.Arg(0)))
		}
		var r *game.Room
		if d := director(); d != nil {
			r = d.At(pos)
		}
		c.Return(rt.roomValue(r))
		return nil
	})
	env.Func("room.Of", func(c *goscript.Call) error {
		e, ok := rt.Entity(c.Arg(0))
		if !ok {
			return fmt.Errorf("room.Of: argument 1: want Entity, got %s", kindName(c.Arg(0)))
		}
		var r *game.Room
		if d := director(); d != nil {
			r = d.Of(e)
		}
		c.Return(rt.roomValue(r))
		return nil
	})
	env.Func("room.Loaded", func(c *goscript.Call) error {
		list := goscript.NewList()
		if d := director(); d != nil {
			for _, r := range d.Loaded() {
				list.Append(rt.roomValue(r))
			}
		}
		c.Return(list.Value())
		return nil
	})
}

// addRooms registers the Room and Tile types, room.Load, room.Unload and
// the functions that read the current room.
func (rt *Runtime) addRooms(env *goscript.Env) {
	env.Type(roomType)
	env.Type(tileType)
	env.Func("room.TileAt", rt.roomTileAt)
	env.Func("room.Prop", func(c *goscript.Call) error {
		return returnProp(c, "room.Prop", 0, (*game.Room).Props, rt.currentRoom())
	})
	env.Func("room.WorldProp", func(c *goscript.Call) error {
		return returnProp(c, "room.WorldProp", 0, (*game.Room).WorldProps, rt.currentRoom())
	})
	env.Func("room.LayerProp", func(c *goscript.Call) error {
		return returnLayerProp(c, "room.LayerProp", 0, rt.currentRoom())
	})
	rt.addRoomQueries(env)
	env.Func("room.Load", func(c *goscript.Call) error {
		world, err := c.String(0)
		if err != nil {
			return fmt.Errorf("room.Load: argument 1: want a world key (string), got %s", kindName(c.Arg(0)))
		}
		id, err := c.String(1)
		if err != nil {
			return fmt.Errorf("room.Load: argument 2: want a room id (string), got %s", kindName(c.Arg(1)))
		}
		ctx, err := rt.context("room.Load")
		if err != nil {
			return err
		}
		r, err := ctx.Scene.LoadRoom(world, id, tilemap.SpawnOptions{})
		if err != nil {
			return fmt.Errorf("room.Load: %w", err)
		}
		c.Return(rt.roomValue(r))
		return nil
	})
	env.Func("room.Unload", func(c *goscript.Call) error {
		if c.Arg(0).IsNil() {
			return nil
		}
		if _, ok := roomType.Bits(c.Arg(0)); !ok {
			return fmt.Errorf("room.Unload: argument 1: want Room, got %s", kindName(c.Arg(0)))
		}
		r, ok := rt.roomOf(c.Arg(0))
		if !ok {
			return nil // unloaded already
		}
		if d := ecs.GetResourceOrNil[room.Rooms](rt.world); d != nil && d.Owns(r) {
			return fmt.Errorf("room.Unload: room %q belongs to the room director, which unloads it", r.ID())
		}
		rt.engine.UnloadRoom(r)
		bits, _ := roomType.Bits(c.Arg(0))
		rt.rooms[int(uint32(bits))].r = nil
		return nil
	})
}
