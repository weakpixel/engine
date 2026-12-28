package script

import (
	"fmt"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/goscript"
)

// libraryWaitTicks is how many ticks a system waits for its library to
// load before it reports that the library is missing. A library loads when
// its package mounts, which can be later than the system's Init, so a
// library that is not there yet is not an error right away.
const libraryWaitTicks = 120

// System returns a game system that runs the struct type typeName of the
// script library at import path lib ("global/lib/moves"). Add it to a stage
// like any runner:
//
//	e.AddRunner(game.StageSimulate, "movement", script.System("global/lib/moves", "Movement"))
//
// The type may have an Init() and an Update(dt) method (at least one),
// with pointer or value receivers. The system makes one value of the type
// (fields at their zero values) when the library is loaded, calls its Init()
// once, and calls its Update(dt) in every Run with ctx.Time.Dt. Two
// systems of one type, say in two scenes, have a value each and share the
// library's functions and top-level vars. The type need not be exported:
// the runtime, not an importer, names it.
//
// A library that is not loaded yet is waited for (it loads when its
// package mounts), as are the assets of the constant keys its code (and the
// code of the libraries it imports) passes to exported functions, such as
// prefab.Spawn("global/prefabs/gem.prefab.json"), so such a call finds its
// asset loaded. A library that is unloaded stops the system until it loads
// again. When a library file changes, the library is loaded
// again: the next Run makes a fresh value and calls Init() again; field
// values are not kept.
//
// Errors do not stop the game. A library that fails to compile is reported
// by the library loader, as any script is, and the system keeps the
// version that ran. A missing library, type or method is reported once to
// Config.OnError. A runtime error in Init or Update goes to
// Config.OnError, and the system runs Update again on the next tick. Init
// panics with "script: Install was not called for this Engine" when the
// Engine has no runtime.
func System(lib, typeName string) game.Runner {
	return &scriptSystem{lib: lib, typ: typeName}
}

// scriptSystem is the game.Runner and game.Initializer of a library's
// struct type.
type scriptSystem struct {
	lib, typ string
	rt       *Runtime
	// mod is the library module self was made in; nil: none is loaded.
	// A different module (a reload, an unmount) starts the system over.
	mod    *goscript.Module
	update *goscript.Func
	args   [2]goscript.Value // self, dt
	// waited counts the ticks without a library; failed is set once the
	// system reported a problem with the loaded module, so it does not
	// report it every tick.
	waited int
	failed bool
}

// Init finds the library and starts the system when it is loaded.
func (s *scriptSystem) Init(ctx *game.Context) {
	s.rt = Of(ctx.World)
	if s.rt == nil {
		panic(errNotInstalled.Error())
	}
	s.refresh(ctx)
}

// Run calls the system's Update(dt), after starting it again when its
// library was loaded again.
func (s *scriptSystem) Run(ctx *game.Context) {
	if s.rt == nil {
		return
	}
	s.rt.pollLibraries()
	s.refresh(ctx)
	if s.update == nil {
		return
	}
	s.args[1] = goscript.Float(float64(ctx.Time.Dt))
	s.rt.call(ctx, s.update, s.args[:]...)
}

// module returns the loaded module of the library, or nil. A library keeps
// its handle across reloads and unmounts, so comparing the module finds
// both.
func (s *scriptSystem) module() *goscript.Module {
	l := s.rt.libs.get(s.lib)
	if l == nil || l.handle == nil {
		return nil
	}
	return l.handle.Module()
}

// refresh starts the system on the library's module when it is not the one
// it runs on.
func (s *scriptSystem) refresh(ctx *game.Context) {
	mod := s.module()
	if mod != s.mod && mod != nil && !s.rt.libraryReady(s.lib, 0) {
		return // the running version goes on until the new one's assets are loaded
	}
	if mod == s.mod {
		// A library the runtime knows (it failed, which was reported, or its
		// package is unmounted) is not missing.
		if mod == nil && !s.failed && s.rt.libs.get(s.lib) == nil {
			if s.waited++; s.waited > libraryWaitTicks {
				s.failed = true
				s.rt.report(fmt.Errorf("script: %s.%s: library %s is not loaded", s.lib, s.typ, s.lib))
			}
		}
		return
	}
	s.mod, s.update, s.failed, s.waited = mod, nil, false, 0
	s.args[0] = goscript.Value{}
	if mod != nil {
		s.start(ctx, mod)
	}
}

// start makes the value in mod and calls its Init.
func (s *scriptSystem) start(ctx *game.Context, mod *goscript.Module) {
	self, ok := mod.NewStruct(s.typ)
	if !ok {
		s.failed = true
		s.rt.report(fmt.Errorf("script: %s.%s: library %s has no struct type %s", s.lib, s.typ, s.lib, s.typ))
		return
	}
	init, update := mod.Method(s.typ, "Init"), mod.Method(s.typ, "Update")
	if init == nil && update == nil {
		s.failed = true
		s.rt.report(fmt.Errorf("script: %s.%s: has no Init or Update method", s.lib, s.typ))
		return
	}
	s.args[0] = self
	s.update = update
	if init != nil {
		s.rt.call(ctx, init, self)
	}
}
