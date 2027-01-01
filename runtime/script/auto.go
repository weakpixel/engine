package script

import (
	"errors"
	"fmt"
	"os"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/ecs/system"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/internal/controls"
	"github.com/weakpixel/engine/runtime/script/decl"
)

// errAutoStopped ends a run whose script, or a script of the game, had an
// error; the error itself went to Config.OnError.
var errAutoStopped = errors.New("script: the run ended because a script failed")

// autoScript runs the script from outside that the environment names
// (WPIX_SCRIPT, set by wpix run --script): a file that is not part of the
// game, with a function Update(dt) for every tick and optional functions
// Init() and Close(). It has the whole script API, and the namespace auto
// that takes pictures, presses controls and ends the run.
//
// It is an audio runner, because those run in every tick after the systems of
// the game, also while a scene pauses them or a room change holds them.
type autoScript struct {
	rt       *Runtime
	run      *game.AutoRun
	controls *controls.Controls // nil when the game has an input source of its own

	prog *goscript.Program // nil until the game's first room is there
	// deps holds the assets that the constant keys of the script name, nil
	// without any.
	deps    *asset.Scope
	started bool
	update  *goscript.Func
	closing *goscript.Func
	args    [1]goscript.Value
}

// installAuto makes the runtime run the script of run.
func (rt *Runtime) installAuto(run *game.AutoRun) {
	a := &autoScript{rt: rt, run: run}
	if src := run.Input(); src != nil {
		a.controls = controls.New(rt.engine.Input(), src)
	}
	rt.AlsoReport(func(error) { run.End(errAutoStopped) })
	run.OnEnd(a.end)
	rt.engine.AddAudioRunner(a)
}

// Run runs the script for this tick.
func (a *autoScript) Run(*system.Context) {
	if a.controls != nil {
		a.controls.AfterTick()
		defer a.controls.BeforeTick()
	}
	if !a.run.Ready() {
		return
	}
	if !a.started {
		if err := a.start(); err != nil {
			a.rt.report(err)
			return
		}
	}
	if a.started && a.update != nil {
		a.args[0] = goscript.Float(float64(a.rt.callbackContext(a.rt.engine.Root()).Time.Dt))
		a.call(a.update, a.args[:]...)
	}
}

// start compiles the script, which then sees the libraries of the first room,
// and runs it when the assets it names are loaded.
func (a *autoScript) start() error {
	if a.prog == nil {
		if err := a.compile(); err != nil {
			return err
		}
	}
	if a.deps != nil && !a.deps.Done() {
		return nil
	}
	mod, err := a.rt.loadModule(a.prog)
	if err != nil {
		return err
	}
	a.started = true
	init := mod.Func("Init")
	a.update, a.closing = mod.Func("Update"), mod.Func("Close")
	if init == nil && a.update == nil {
		return fmt.Errorf("%s: the script has no func Update(dt) and no func Init()", a.run.File())
	}
	if init != nil {
		a.call(init)
	}
	return nil
}

func (a *autoScript) call(f *goscript.Func, args ...goscript.Value) {
	a.rt.call(a.rt.callbackContext(a.rt.engine.Root()), f, args...)
}

// compile reads the file and compiles it.
func (a *autoScript) compile() error {
	file := a.run.File()
	src, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("script: %w", err)
	}
	a.rt.pollLibraries()
	prog, err := goscript.Compile(file, src, a.env())
	if err != nil {
		return errors.Join(err, checkAutoDeclarations(file, src))
	}
	if err := checkAutoDeclarations(file, src); err != nil {
		return err
	}
	if prog.Package() != packageMain {
		return fmt.Errorf("%s: package %s: a script from outside starts with package %s", file, prog.Package(), packageMain)
	}
	if a.deps, err = a.rt.scriptDeps(file, prog); err != nil {
		return err
	}
	a.prog = prog
	return nil
}

// checkAutoDeclarations reports the components and resources that the script
// declares: the game it joins is made already.
func checkAutoDeclarations(file string, src []byte) error {
	found, err := decl.Parse(file, src)
	if err != nil {
		return nil // the compiler reports what it cannot read
	}
	var errs []error
	for _, list := range [][]decl.Component{found.Components, found.Resources} {
		for _, d := range list {
			errs = append(errs, fmt.Errorf("%s: a script from outside cannot declare components or resources: %s", file, d.TypeName))
		}
	}
	return errors.Join(errs...)
}

// end runs the script's Close once at the end of the run.
func (a *autoScript) end() error {
	if a.closing == nil {
		return nil
	}
	return a.rt.callFrom(a.rt.engine.Root(), a.closing)
}

// env is the environment of the script: the runtime's with the namespace auto,
// which the scripts of the game must not see, because it is not there when a
// player starts the game.
func (a *autoScript) env() *goscript.Env {
	env := a.rt.env.Extend()
	text := goscript.ValueType{Kind: goscript.KindString}
	env.Hook(packageMain, "Update", goscript.ValueType{Kind: goscript.KindFloat})
	for name, f := range map[string]struct {
		call   func(*goscript.Call) error
		params []goscript.ValueType
	}{
		"Shot":    {a.shot, []goscript.ValueType{text}},
		"Exit":    {a.exit, nil},
		"Fail":    {a.fail, []goscript.ValueType{text}},
		"Press":   {a.press, []goscript.ValueType{text}},
		"Hold":    {a.hold, []goscript.ValueType{text, {}}},
		"Release": {a.release, []goscript.ValueType{text}},
	} {
		name = "auto." + name
		env.TypedFunc(name, goscript.Signature{Params: f.params}, func(c *goscript.Call) error {
			if got, want := len(c.Args()), len(f.params); got != want {
				return fmt.Errorf("%s: got %d arguments, want %d", name, got, want)
			}
			if err := f.call(c); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			return nil
		})
	}
	return env
}

func (a *autoScript) shot(c *goscript.Call) error {
	name, err := c.String(0)
	if err != nil {
		return err
	}
	return a.run.Shot(name)
}

func (a *autoScript) exit(*goscript.Call) error {
	a.run.End(nil)
	return nil
}

func (a *autoScript) fail(c *goscript.Call) error {
	msg, err := c.String(0)
	if err != nil {
		return err
	}
	a.run.End(fmt.Errorf("%s: %s", c.Pos(), msg))
	return nil
}

var errOwnInput = errors.New("the game has an input source of its own, which a script cannot press")

func (a *autoScript) press(c *goscript.Call) error {
	name, err := c.String(0)
	if err != nil {
		return err
	}
	if a.controls == nil {
		return errOwnInput
	}
	return a.controls.Press(0, name)
}

func (a *autoScript) hold(c *goscript.Call) error {
	name, err := c.String(0)
	if err != nil {
		return err
	}
	x, y, err := AsControl(c.Arg(1))
	if err != nil {
		return err
	}
	if a.controls == nil {
		return errOwnInput
	}
	return a.controls.Hold(0, name, x, y)
}

func (a *autoScript) release(c *goscript.Call) error {
	name, err := c.String(0)
	if err != nil {
		return err
	}
	if a.controls == nil {
		return errOwnInput
	}
	return a.controls.Release(0, name)
}
