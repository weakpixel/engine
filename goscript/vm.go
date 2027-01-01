package goscript

import "io"

// Options configures a [VM].
type Options struct {
	// Output receives what the builtin print writes. Nil means io.Discard.
	Output io.Writer
	// MaxCallDepth bounds nested script calls; a deeper call is a runtime
	// error ("stack overflow"). Zero means 1000.
	MaxCallDepth int
	// Budget bounds the work of one call from the host: every loop
	// iteration (backward jump) and every call uses one unit, and a call
	// that runs out stops with a runtime error ("budget exhausted"), so a
	// runaway loop cannot freeze the game. Calls a host function makes
	// from inside a call share its budget. Zero means unlimited.
	Budget int64
}

const defaultMaxCallDepth = 1000

// VM runs compiled scripts. It owns one register file and one frame stack,
// shared by every [Module] loaded into it. Both grow (by doubling) only when
// a call goes deeper than any call before, so steady-state calls allocate
// nothing.
//
// A VM is not safe for concurrent use: use it, and its Modules and Funcs,
// from one goroutine.
type VM struct {
	out      io.Writer
	maxDepth int

	// regs is the register file. Each frame sees the window starting at its
	// base; a callee's window starts right after the caller's callee
	// register, so arguments are passed in place.
	regs   []Value
	frames []frame
	// top is one past the last result of the latest call with resultsVar
	// (absolute index): the extent of `f(g())` arguments and `return g()`
	// results.
	top int
	// outer is the number of frames below a call that counts as outermost:
	// 0, or more while [VM.Outside] runs. Such a call gets a budget of its
	// own.
	outer  int
	budget int64 // Options.Budget
	steps  int64 // what is left of the budget of the running outermost call

	// calls are the Call structs of host functions, one per nesting level
	// of host calls, reused so a host call allocates nothing.
	calls     []*Call
	hostDepth int

	host any // SetHost
}

// SetHost stores the host's own state for this VM, such as the engine
// runtime that loaded its scripts. Host hooks reach it with [VM.Host].
func (vm *VM) SetHost(h any) { vm.host = h }

// Host returns what SetHost stored, or nil.
func (vm *VM) Host() any { return vm.host }

// Outside runs fn from inside a host function as if the running call were
// not there: every script call fn makes is an outermost one with a budget of
// its own, and the running call goes on with what it had left. A host uses it
// for a function that runs many unrelated script calls before it returns,
// such as a test that lets a whole game tick.
func (vm *VM) Outside(fn func()) {
	outer, steps := vm.outer, vm.steps
	defer func() { vm.outer, vm.steps = outer, steps }()
	vm.outer = len(vm.frames)
	fn()
}

// frame is one active call.
type frame struct {
	fn   *Func
	pc   int // the next instruction; saved while the frame calls another
	base int // absolute index of the frame's register 0
	ret  int // absolute index where the caller wants the results
	want int // the caller's result count: exact, resultsVar or resultsDiscard
}

// New returns a VM configured by opts.
func New(opts Options) *VM {
	vm := &VM{
		out:      opts.Output,
		maxDepth: opts.MaxCallDepth,
		budget:   opts.Budget,
		regs:     make([]Value, 256),
		frames:   make([]frame, 0, 16),
	}
	if vm.out == nil {
		vm.out = io.Discard
	}
	if vm.maxDepth <= 0 {
		vm.maxDepth = defaultMaxCallDepth
	}
	return vm
}

// packVariadic replaces the arguments of a variadic function from the
// variadic parameter on (absolute register base+params-1) by one list
// holding them (nil when there are none, as a Go slice would be), and
// returns the new argument count.
func (vm *VM) packVariadic(p *proto, base, nargs int) int {
	first := base + p.params - 1
	var v Value
	if n := base + nargs - first; n > 0 {
		v = NewList(vm.regs[first : first+n]...).Value()
	}
	vm.regs[first] = v
	return p.params
}

// hostCall returns the Call for the next nesting level of host calls.
func (vm *VM) hostCall() *Call {
	if vm.hostDepth == len(vm.calls) {
		vm.calls = append(vm.calls, &Call{vm: vm})
	}
	c := vm.calls[vm.hostDepth]
	vm.hostDepth++
	return c
}

// ensure grows the register file to hold at least n registers. Growth
// doubles, so a deep recursion reallocates only a logarithmic number of
// times, and never again once the depth was reached.
func (vm *VM) ensure(n int) {
	if n <= len(vm.regs) {
		return
	}
	size := 2 * len(vm.regs)
	for size < n {
		size *= 2
	}
	regs := make([]Value, size)
	copy(regs, vm.regs)
	vm.regs = regs
}
