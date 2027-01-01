package script

import (
	"errors"
	"fmt"
	"io"
	"log"
	"reflect"

	"github.com/weakpixel/asset"

	"github.com/weakpixel/ecs"
	"github.com/weakpixel/engine/game"
	"github.com/weakpixel/engine/gfx"
	"github.com/weakpixel/engine/goscript"
	"github.com/weakpixel/engine/runtime/room"
	"github.com/weakpixel/engine/runtime/script/bind"
)

// Config configures [Install].
type Config struct {
	// OnError receives compile errors of scripts that fail to reload and
	// runtime errors of script calls, with the script position. Nil logs
	// them with the log package.
	OnError func(error)
	// Budget bounds the loop iterations and calls of one script call (see
	// goscript.Options.Budget). 0 means DefaultBudget; a negative value
	// means unlimited.
	Budget int64
	// Output receives print output. Nil discards it.
	Output io.Writer
	// Env, when set, is called with the script environment after the
	// engine's own functions and types are in it, so a game can add its own
	// (env.Func("game.Score", ...)). It runs once, in Install.
	Env func(env *goscript.Env)
	// Tests, when set, is the package whose tests this runtime runs: the
	// import path of a script library, whose test files (*_test.gs) are then
	// compiled with it, or library.TestPackage (see [Runtime.LoadTests]). The
	// Engine's library must be opened with library.WithTests. Package
	// scripttest sets it.
	Tests string
}

// DefaultBudget is the budget of one script call when Config.Budget is 0:
// about a million loop iterations and calls.
const DefaultBudget = 1_000_000

// Runtime is the script runtime of one Engine: the script environment, the
// VM every script of the Engine runs on, and the per-call state. Get it
// from [Install] or [Of]. Like the Engine it is single-goroutine.
type Runtime struct {
	engine *game.Engine
	world  *ecs.World
	env    *goscript.Env
	vm     *goscript.VM
	onErr  func(error)

	entityType *goscript.Type
	worldType  *goscript.Type
	// byScriptType maps the script types of components and resources back
	// to their Go side.
	byScriptType map[*goscript.Type]*structType
	worldValue   goscript.Value
	queryType    *goscript.Type
	// resType is the type of the res global. resources are the resources
	// that script libraries declared, by key (script-resource.go).
	resType   *goscript.Type
	resources map[string]*scriptResource

	// ctx is the context of the running script call; nil between calls.
	ctx *game.Context
	// cbCtx is the context of script callbacks that Go code runs outside a
	// script call (a tween's OnDone); reused so a callback allocates
	// nothing for it.
	cbCtx game.Context
	// epoch numbers the outermost script calls. Component references carry
	// the epoch of the call that made them, so one kept until a later call
	// is detected instead of read through a pointer that a structural
	// change may have moved. It skips 0, which marks values that never go
	// stale (literals).
	epoch uint32

	queries map[queryKey]*query
	// cursors are the query cursors of the running call's range loops,
	// reused across calls so a query loop allocates nothing.
	cursors []ecs.QueryCursor
	ncursor int
	// hits are the result lists of the running call's collision queries,
	// reused the same way (collision.go).
	hits  [][]hit
	nhits int
	// rooms is the table behind the Room handles that room.Load returns
	// (room-handle.go).
	rooms []roomSlot

	// outside counts the calls of Outside that ran (loopState).
	outside uint32
	// ticking is set while Outside runs ticks.
	ticking bool

	// pending are the bags created this tick on entities without one.
	pending pendingBags

	// behaviors are the scripts behavior runners run, by handle.
	behaviors map[gfx.ScriptHandle]*behaviorScript
	// keyScope holds the assets that asset parameters and keys passed to
	// exported functions name, loaded once per type and key into
	// keyAssets.
	keyScope  *asset.Scope
	keyAssets map[assetKey]asset.Ref

	// goStructs are the script types of the structs exported functions
	// pass by value, by Go type.
	goStructs map[reflect.Type]*structType
	// keyArgs are the asset handle arguments of exported functions, by
	// script name: the constant keys scripts pass there are loaded with
	// the script (see scriptDeps).
	keyArgs map[string][]bind.Key

	// director is the room director whose BeforeLeave runs roomLeave, and
	// behaviorQuery the entities that asks (behavior-rooms.go).
	director      *room.Rooms
	behaviorQuery ecs.Query

	// disabled stops the behavior runners (SetEnabled).
	disabled bool

	// tests is Config.Tests.
	tests string
	// libs are the script libraries loaded so far.
	libs libraries
	// importers are the importers of each library, for hot reload.
	importers importGraph
	// polled is the tick pollLibraries last ran in; pollDone is set once
	// it ran.
	polled   uint64
	pollDone bool
}

// Install builds the script runtime of e and returns it. It registers the
// script asset type on e's asset server and on e's library (when it has
// one), and builds the script environment from the Game Object components
// registered at this point ([god.Components]) and the resource types
// registered with [RegisterResource]: register game types before calling
// it, as with every Install.
//
// Panics with "script: Install called twice for this Engine".
func Install(e *game.Engine, cfg Config) *Runtime {
	w := e.World()
	if ecs.HasResource[Runtime](w) {
		panic("script: Install called twice for this Engine")
	}
	budget := cfg.Budget
	switch {
	case budget == 0:
		budget = DefaultBudget
	case budget < 0:
		budget = 0
	}
	output := cfg.Output
	if output == nil {
		output = io.Discard
	}
	rt := &Runtime{
		engine:  e,
		world:   w,
		vm:      goscript.New(goscript.Options{Output: output, Budget: budget}),
		onErr:   cfg.OnError,
		queries: map[queryKey]*query{},
		tests:   cfg.Tests,
	}
	if rt.onErr == nil {
		rt.onErr = func(err error) { log.Printf("script: %v", err) }
	}
	rt.vm.SetHost(rt)
	rt.env = rt.buildEnv()
	if cfg.Env != nil {
		cfg.Env(rt.env)
	}
	registerAssets(rt)
	if !ecs.HasResource[Data](w) {
		ecs.SetResource(w, &Data{dict: goscript.NewDict()})
	}
	ecs.SetResource(w, rt)
	if run := e.AutoRun(); run != nil {
		rt.installAuto(run) // first, so that it hears of a library that fails
	}
	rt.installLibraries()
	rt.installWorldScripts()
	return rt
}

// Of returns the runtime installed on the Engine that owns w, or nil.
func Of(w *ecs.World) *Runtime { return ecs.GetResourceOrNil[Runtime](w) }

// Env returns the script environment. Scripts compiled against it can run
// on this runtime only. Do not change it after the first script compiled.
func (rt *Runtime) Env() *goscript.Env { return rt.env }

// VM returns the VM every script of the runtime runs on.
func (rt *Runtime) VM() *goscript.VM { return rt.vm }

// SetEnabled turns script execution on (the default) or off. While off,
// every runner of [Behaviors] skips its Run: no Spawn, Update, Despawn or
// collision handler is called, and the collision and physics events of
// those ticks are dropped. Turned on again, the runners go on where they
// stopped (entities that appeared meanwhile get their Spawn, those that
// went get their Despawn). Other script calls (a tween's OnDone, a game's
// own calls) are not affected. An editor uses it to play a level or a
// prefab without its scripts.
func (rt *Runtime) SetEnabled(on bool) { rt.disabled = !on }

// Enabled reports what [Runtime.SetEnabled] set last.
func (rt *Runtime) Enabled() bool { return !rt.disabled }

// runtimeOf returns the runtime of the VM a host hook runs on.
func runtimeOf(vm *goscript.VM) *Runtime {
	rt, _ := vm.Host().(*Runtime)
	return rt
}

// begin starts an outermost script call with ctx and returns false when one
// is already running (a nested call keeps the outer call's context).
func (rt *Runtime) begin(ctx *game.Context) bool {
	if rt.ctx != nil {
		return false
	}
	rt.ctx = ctx
	rt.epoch++
	if rt.epoch == 0 {
		rt.epoch = 1
	}
	rt.ncursor, rt.nhits = 0, 0
	return true
}

// end finishes the call begin started.
func (rt *Runtime) end() { rt.ctx = nil }

// call calls f with args as an outermost call with ctx and reports an
// error to OnError. It returns the error too.
func (rt *Runtime) call(ctx *game.Context, f *goscript.Func, args ...goscript.Value) error {
	if rt.begin(ctx) {
		defer rt.end()
	}
	var res [1]goscript.Value
	_, err := f.Call(args, res[:])
	if err != nil {
		rt.onErr(err)
	}
	return err
}

// report sends err to OnError.
func (rt *Runtime) report(err error) { rt.onErr(err) }

// AlsoReport makes fn receive every error that goes to Config.OnError, after
// it: the level editor passes the errors of a game's own runtime on to its
// host this way. Call it before the first Update.
//
// Panics with "script: AlsoReport: nil func" for a nil fn.
func (rt *Runtime) AlsoReport(fn func(error)) {
	if fn == nil {
		panic("script: AlsoReport: nil func")
	}
	first := rt.onErr
	rt.onErr = func(err error) {
		first(err)
		fn(err)
	}
}

// commands returns the context of the running call, or an error naming the
// operation when no call runs (a host function called outside a script).
func (rt *Runtime) context(op string) (*game.Context, error) {
	if rt.ctx == nil {
		return nil, fmt.Errorf("%s outside a script call", op)
	}
	return rt.ctx, nil
}

var errNotInstalled = errors.New("script: Install was not called for this Engine")
