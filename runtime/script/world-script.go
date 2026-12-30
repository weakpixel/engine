package script

import (
	"fmt"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/room"
)

// The script of a world is a library with a function Enter(from, spawn), which
// spawns what is in the world, and a function Leave(to), which saves what the
// next worlds need. Both are optional. They run as calls of the room
// director's scene, so what they spawn belongs to that scene and to the world.

// installWorldScripts makes the room director run the scripts of worlds.
func (rt *Runtime) installWorldScripts() {
	ecs.SetResource(rt.world, &room.WorldScripts{
		Ready: func(lib string) bool { return rt.libraryReady(lib, 0) },
		Enter: func(s *game.Scene, lib string, ev room.WorldEntered) {
			rt.callWorldScript(s, ev.To, lib, "Enter", goscript.String(ev.From), goscript.String(ev.Spawn))
		},
		Leave: func(s *game.Scene, lib string, ev room.WorldLeft) {
			rt.callWorldScript(s, ev.From, lib, "Leave", goscript.String(ev.To))
		},
	})
}

// callWorldScript calls the function name of the script lib of the world key,
// if the script has it. A library that is not loaded is reported when the
// world is entered, not again when it is left. Without scripts (SetEnabled)
// nothing is called.
func (rt *Runtime) callWorldScript(s *game.Scene, key, lib, name string, args ...goscript.Value) {
	if rt.disabled {
		return
	}
	mod, err := rt.libraryModule(lib)
	if err != nil {
		if name == "Enter" {
			rt.report(fmt.Errorf("script of world %s: %w", key, err))
		}
		return
	}
	f := mod.Func(name)
	if f == nil {
		return
	}
	if err := rt.callFrom(s, f, args...); err != nil {
		rt.report(fmt.Errorf("script of world %s: %s: %w", key, name, err))
	}
}
