package script

import "errors"

// errOutside is the error of [Runtime.Outside] in a call that the engine's
// schedule made.
var errOutside = errors.New("the game cannot run ticks from inside a tick: call this from the test function, not from a system, a behavior or a hook")

// Outside runs fn from inside a host function as if no script call were
// running, so fn can update the Engine: the systems and behaviors of those
// ticks get their own context and budget. It is how a test written in
// goscript lets the game run (package scripttest). The running call goes on
// afterwards at the engine's new tick.
//
// The running call must be one that Go code made with [Runtime.CallFunc]
// outside the schedule; in any other Outside returns an error without
// calling fn. Component and resource references the call took before are
// stale afterwards, and so are its open query loops, because the ticks may
// have moved what they point to: using one is a script error.
func (rt *Runtime) Outside(fn func()) error {
	ctx := rt.ctx
	if ctx != &rt.cbCtx || rt.ticking {
		return errOutside
	}
	scene := ctx.Scene
	rt.ctx, rt.ticking = nil, true
	defer func() {
		rt.ticking = false
		rt.outside++
		rt.begin(rt.callbackContext(scene))
	}()
	rt.vm.Outside(fn)
	return nil
}
