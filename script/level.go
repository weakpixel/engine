package script

import (
	"fmt"
	"unsafe"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/xmath"
)

// levelType is the value level.Load returns: an inline handle into the
// runtime's level table (slot and generation), so a value kept after
// level.Unload, or after the pop of the scene that owned the level, is
// detected instead of reaching an unloaded game.Level. Its methods read
// the level; on a stale handle they return zero values and Loaded is
// false.
var levelType = &goscript.Type{Name: "Level", Inline: true}

// levelSlot is one entry of the level table. gen counts the levels the
// slot held, so an old handle does not match a new level.
type levelSlot struct {
	l   *game.Level
	gen uint32
}

func init() {
	levelType.Methods = map[string]func(*goscript.Call) error{
		"Done":    levelMethod(func(l *game.Level) goscript.Value { return goscript.Bool(l.Done()) }),
		"Spawned": levelMethod(func(l *game.Level) goscript.Value { return goscript.Bool(l.Spawned()) }),
		"Name":    levelMethod(func(l *game.Level) goscript.Value { return goscript.String(l.Name()) }),
		"Path":    levelMethod(func(l *game.Level) goscript.Value { return goscript.String(l.Path()) }),
		"Err": levelMethod(func(l *game.Level) goscript.Value {
			if err := l.Err(); err != nil {
				return goscript.String(err.Error())
			}
			return goscript.String("")
		}),
		"Loaded": func(c *goscript.Call) error {
			_, ok := runtimeOf(c.VM()).levelOf(c.Arg(0))
			c.Return(goscript.Bool(ok))
			return nil
		},
		"Bounds": func(c *goscript.Call) error {
			rt := runtimeOf(c.VM())
			var r xmath.Rect
			if l, ok := rt.levelOf(c.Arg(0)); ok {
				r = l.Bounds()
			}
			c.Return(rt.StructValue(rectRType, unsafe.Pointer(&r)))
			return nil
		},
	}
	levelType.String = func(v goscript.Value) string { return "Level" }
}

// levelMethod is a method that reads a loaded level, or returns nil for a
// stale handle.
func levelMethod(read func(*game.Level) goscript.Value) func(*goscript.Call) error {
	return func(c *goscript.Call) error {
		if l, ok := runtimeOf(c.VM()).levelOf(c.Arg(0)); ok {
			c.Return(read(l))
		} else {
			c.Return(goscript.Value{})
		}
		return nil
	}
}

// levelValue puts l into a free slot of the level table and returns its
// handle.
func (rt *Runtime) levelValue(l *game.Level) goscript.Value {
	slot := -1
	for i, s := range rt.levels {
		if s.l == nil {
			slot = i
			break
		}
	}
	if slot < 0 {
		slot = len(rt.levels)
		rt.levels = append(rt.levels, levelSlot{})
	}
	s := &rt.levels[slot]
	s.l = l
	s.gen++
	return levelType.Make(uint64(slot) | uint64(s.gen)<<32)
}

// levelOf returns the level v is a handle of, and false for another value
// or a stale handle. A level that was unloaded behind the script's back
// (its scene was popped) frees its slot here.
func (rt *Runtime) levelOf(v goscript.Value) (*game.Level, bool) {
	bits, ok := levelType.Bits(v)
	if !ok {
		return nil, false
	}
	slot, gen := int(uint32(bits)), uint32(bits>>32)
	if slot >= len(rt.levels) || rt.levels[slot].gen != gen || rt.levels[slot].l == nil {
		return nil, false
	}
	l := rt.levels[slot].l
	if l.Unloaded() {
		rt.levels[slot].l = nil
		return nil, false
	}
	return l, true
}

// addLevels registers the Level type, level.Load and level.Unload.
func (rt *Runtime) addLevels(env *goscript.Env) {
	env.Type(levelType)
	env.Func("level.Load", func(c *goscript.Call) error {
		path, err := c.String(0)
		if err != nil {
			return fmt.Errorf("level.Load: argument 1: want a path (string), got %s", kindName(c.Arg(0)))
		}
		ctx, err := rt.context("level.Load")
		if err != nil {
			return err
		}
		l, err := ctx.Scene.LoadLevel(path)
		if err != nil {
			return fmt.Errorf("level.Load: %w", err)
		}
		c.Return(rt.levelValue(l))
		return nil
	})
	env.Func("level.Unload", func(c *goscript.Call) error {
		if c.Arg(0).IsNil() {
			return nil
		}
		if _, ok := levelType.Bits(c.Arg(0)); !ok {
			return fmt.Errorf("level.Unload: argument 1: want Level, got %s", kindName(c.Arg(0)))
		}
		l, ok := rt.levelOf(c.Arg(0))
		if !ok {
			return nil // unloaded already
		}
		rt.engine.UnloadLevel(l)
		bits, _ := levelType.Bits(c.Arg(0))
		rt.levels[int(uint32(bits))].l = nil
		return nil
	})
}
