package script

import (
	"fmt"

	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/goscript"
)

// CallFunc calls the top-level function name of the script library at
// import path lib ("global/lib/rooms") with args, for Go code that runs a
// script function as a callback outside a system, such as a room hook. It
// is an outermost call with a context of the root scene at the engine's
// current tick, or a nested call when a script call is running (a hook that
// a script's room.GoTo ran at once). The script's host calls work as in any
// system.
//
// It returns an error, without calling, when the library is not loaded or
// has no function name, and the script's error when the call fails (a
// wrong number of arguments is one). It does not send errors to
// Config.OnError: the caller adds what it knows (where the callback was
// set) and passes them to [Runtime.Report].
func (rt *Runtime) CallFunc(lib, name string, args ...goscript.Value) error {
	mod, err := rt.libraryModule(lib)
	if err != nil {
		return err
	}
	f := mod.Func(name)
	if f == nil {
		return fmt.Errorf("%s has no function %s", lib, name)
	}
	return rt.callFrom(rt.engine.Root(), f, args...)
}

// libraryModule returns the loaded code of the library at import path lib.
func (rt *Runtime) libraryModule(lib string) (*goscript.Module, error) {
	rt.pollLibraries()
	l := rt.libs.get(lib)
	if l == nil || l.state != libraryLoaded || l.handle.Module() == nil {
		return nil, fmt.Errorf("library %s is not loaded", lib)
	}
	return l.handle.Module(), nil
}

// callFrom calls f from Go code with a context of scene and returns the
// script's error.
func (rt *Runtime) callFrom(scene *game.Scene, f *goscript.Func, args ...goscript.Value) error {
	if rt.begin(rt.callbackContext(scene)) {
		defer rt.end()
	}
	var res [1]goscript.Value
	_, err := f.Call(args, res[:])
	return err
}

// Report sends err to Config.OnError (a log line when it is nil), for Go
// code that runs scripts and reports their problems the way the runtime
// does.
func (rt *Runtime) Report(err error) { rt.report(err) }
