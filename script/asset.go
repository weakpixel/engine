package script

import (
	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/asset/library"
	"github.com/weakpixel/engine/goscript"
)

// Suffix is the file suffix of script assets.
const Suffix = ".gs"

// Script is a compiled script file (*.gs): the asset type that [System]
// loads. Compiling happens on an asset worker, so a big script never stalls
// a tick, and hot reload replaces the value when the file changes: a file
// that fails to compile keeps the last good version and reports the error
// (with file:line:col) to game.Config.OnAssetError, like any asset that
// fails to reload.
//
// The placeholder (a missing or failed first load) has a nil Program.
type Script struct {
	// Program is the compiled script. It is immutable and shared by every
	// system that runs the file.
	Program *goscript.Program
}

// scriptLoader compiles a script against its runtime's environment.
type scriptLoader struct{ env *goscript.Env }

func (l scriptLoader) Decode(ctx *asset.DecodeContext, data []byte) (*goscript.Program, error) {
	return goscript.Compile(ctx.Key.Path, data, l.env)
}

func (scriptLoader) Finish(_ *asset.FinishContext, p *goscript.Program) (Script, error) {
	return Script{Program: p}, nil
}

func (scriptLoader) Unload(*Script) {}

// registerAssets registers the Script type on the Engine's asset server
// and its library kind.
func registerAssets(rt *Runtime) {
	asset.Register[Script, *goscript.Program](rt.engine.Assets(), scriptLoader{env: rt.env}, Script{})
	if lib := rt.engine.Library(); lib != nil {
		lib.SetLoader(library.KindScript, func(sc *asset.Scope, key string) { asset.Load[Script](sc, key) })
	}
}
