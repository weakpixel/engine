package goscript

import "io"

// Options configures a [VM].
type Options struct {
	// Output receives what the builtin print writes. Nil means io.Discard.
	Output io.Writer
	// MaxCallDepth bounds nested script calls; a deeper call is a runtime
	// error ("stack overflow"). Zero means 1000.
	MaxCallDepth int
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
	// running is set while a Func runs. Host functions (milestone 2) will
	// make reentrant calls possible; until then Call refuses them.
	running bool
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
