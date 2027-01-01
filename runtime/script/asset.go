package script

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/asset/library"
	"github.com/weakpixel/engine/runtime/script/decl"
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

	// deps holds the assets of the constant keys the script passes to
	// exported functions; nil when it passes none.
	deps *asset.Scope
}

// DepsDone reports whether the assets named by the constant keys the
// script passes to exported functions, sound.Play("sfx/jump.wav"), have
// finished loading (Ready or Failed). Systems and behaviors start a new
// version of a script only then, so such a call finds its asset loaded.
// It is true for a script that passes no constant key.
func (s *Script) DepsDone() bool { return s.deps == nil || s.deps.Done() }

// scriptLoader compiles a script against its runtime's environment.
type scriptLoader struct{ rt *Runtime }

func (l scriptLoader) Decode(ctx *asset.DecodeContext, data []byte) (*goscript.Program, error) {
	if name, _ := LibraryOf(ctx.Key.Path); name != "" {
		return nil, fmt.Errorf("%s is a script library, not a behavior or system: scripts import it", ctx.Key.Path)
	}
	if err := checkNoComponents(ctx.Key.Path, data); err != nil {
		return nil, err
	}
	p, err := goscript.Compile(ctx.Key.Path, data, l.rt.env)
	if err != nil {
		return nil, err
	}
	if err := checkFileKind(ctx.Key.Path, p.Package()); err != nil {
		return nil, err
	}
	l.rt.noteImports(ctx.Key.Path, p)
	return p, nil
}

// Finish starts loading the assets of the script's constant keys. A key
// that cannot be loaded (an unknown asset kind, a malformed key) fails the
// script with the key's position.
func (l scriptLoader) Finish(ctx *asset.FinishContext, p *goscript.Program) (Script, error) {
	deps, err := l.rt.scriptDeps(ctx.Key.Path, p)
	if err != nil {
		return Script{}, err
	}
	return Script{Program: p, deps: deps}, nil
}

func (scriptLoader) Unload(s *Script) {
	if s.deps != nil {
		s.deps.Release()
	}
}

// scriptDeps loads the assets that the constant keys of p name, the string
// arguments of exported functions' handle parameters, into a new scope.
// It returns nil when there are none.
func (rt *Runtime) scriptDeps(key string, p *goscript.Program) (*asset.Scope, error) {
	var sc *asset.Scope
	var errs []error
	for _, c := range p.HostConsts() {
		for _, k := range rt.keyArgs[c.Func] {
			if k.Arg != c.Arg {
				continue
			}
			if sc == nil {
				sc = rt.engine.Assets().NewScope("script " + key)
			}
			if _, err := loadKey(sc, handleTypeOf(k.Handle), c.Value); err != nil {
				errs = append(errs, fmt.Errorf("%s: %s: %w", c.Pos, c.Func, err))
			}
		}
	}
	if len(errs) > 0 {
		if sc != nil {
			sc.Release()
		}
		return nil, errors.Join(errs...)
	}
	return sc, nil
}

// registerAssets registers the Script type on the Engine's asset server
// and its library kind.
func registerAssets(rt *Runtime) {
	asset.Register[Script, *goscript.Program](rt.engine.Assets(), scriptLoader{rt: rt}, Script{})
	asset.Register[librarySource, []byte](rt.engine.Assets(), librarySourceLoader{}, librarySource{})
	if lib := rt.engine.Library(); lib != nil {
		lib.SetLoader(library.KindScript, func(sc *asset.Scope, key string) {
			// Libraries load when their package mounts, and tests are no behaviors.
			if _, inLib := LibraryOf(key); !inLib && !library.IsTestScript(key) {
				asset.Load[Script](sc, key)
			}
		})
	}
}

// checkNoComponents reports a component or a resource declared in a
// behavior: both are declared in script libraries. The file is parsed only
// when it holds a marker.
func checkNoComponents(path string, src []byte) error {
	if !bytes.Contains(src, []byte("+game:component")) && !bytes.Contains(src, []byte("+game:resource")) {
		return nil
	}
	f, err := decl.Parse(path, src)
	if err != nil {
		return nil // syntax errors are the compiler's to report
	}
	what, list := "components", f.Components
	if len(list) == 0 {
		what, list = "resources", f.Resources
	}
	if len(list) == 0 {
		return nil
	}
	return fmt.Errorf("%s: %s are declared in script libraries: move %s to a library in <package>/%s/<name>/", path, what, list[0].TypeName, LibraryDir)
}
