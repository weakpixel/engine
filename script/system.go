package script

import (
	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/goscript"
)

// System returns a game system that runs the script file key. Add it to a
// stage like any runner:
//
//	e.AddRunner(game.StageSimulate, "movement", script.System("systems/movement.gs"))
//
// Its Init loads the file into the scene's asset scope and waits until it is
// compiled and the assets of its constant keys are loaded
// ([Script.DepsDone]), then loads the script (top-level vars and init functions) and
// calls its Init(), if the script defines one. Every Run calls Update(dt)
// with ctx.Time.Dt, if defined. When the file is reloaded, the next Run
// loads the new version, with fresh top-level vars, and calls Init() again.
//
// Errors do not stop the game. A file that fails to load or compile is
// reported to game.Config.OnAssetError, as any asset is, and the system
// does nothing until a version compiles. A runtime error in Init or Update
// goes to Config.OnError, and the system runs Update again on the next
// tick. Init panics with "script: Install was not called for this Engine"
// when the Engine has no runtime.
func System(key string) game.Runner { return &scriptSystem{key: key} }

// scriptSystem is the game.Runner and game.Initializer of a script file.
type scriptSystem struct {
	key     string
	rt      *Runtime
	store   *asset.Store[Script]
	h       asset.Handle[Script]
	version uint32 // of the loaded program; 0: none
	update  *goscript.Func
	args    [1]goscript.Value
}

// Init loads the file and runs the script's Init.
func (s *scriptSystem) Init(ctx *game.Context) {
	s.rt = Of(ctx.World)
	if s.rt == nil {
		panic(errNotInstalled.Error())
	}
	s.store = asset.StoreOf[Script](ctx.Engine.Assets())
	// A failed load is reported to game.Config.OnAssetError like any
	// asset's; the system then waits for a version that compiles.
	s.h, _ = asset.LoadSync[Script](ctx.Scene.Scope(), s.key)
	s.refresh(ctx)
}

// Run calls the script's Update(dt), after loading a new version of the
// file if it changed.
func (s *scriptSystem) Run(ctx *game.Context) {
	if s.rt == nil {
		return
	}
	s.rt.pollLibraries()
	s.refresh(ctx)
	if s.update == nil {
		return
	}
	s.args[0] = goscript.Float(float64(ctx.Time.Dt))
	s.rt.call(ctx, s.update, s.args[:]...)
}

// refresh loads the script when the asset has a version the system has not
// loaded yet: its top-level initializers run and its Init() is called, in
// a script call with ctx.
func (s *scriptSystem) refresh(ctx *game.Context) {
	v := s.store.Version(s.h)
	if v == s.version {
		return
	}
	sc := s.store.Get(s.h)
	if !sc.DepsDone() {
		return // the old version runs until the new one's assets are loaded
	}
	s.version = v
	prog := sc.Program
	s.update = nil
	if prog == nil {
		return
	}
	if err := checkUse(s.key, prog.Package(), PackageSystem); err != nil {
		s.rt.report(err)
		return
	}
	if s.rt.begin(ctx) {
		defer s.rt.end()
	}
	mod, err := s.rt.vm.Load(prog)
	if err != nil {
		s.rt.report(err)
		return
	}
	s.update = mod.Func("Update")
	if f := mod.Func("Init"); f != nil {
		s.rt.call(ctx, f)
	}
}
