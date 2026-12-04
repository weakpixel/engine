package goscript

import (
	"fmt"
	"go/token"
)

// Module is a [Program] loaded into a [VM]: the program's code with its own
// globals. Loading the same Program twice gives two independent Modules.
type Module struct {
	vm      *VM
	prog    *Program
	globals []Value
}

// Func is a script function of a [Module]. A *Func is also how a function
// value is represented inside the VM.
type Func struct {
	proto *proto
	mod   *Module
}

// Load instantiates prog in vm: it allocates the globals, then runs the
// top-level var initializers (in dependency order) and the init functions
// (in source order). An error is the first initializer's [*RuntimeError];
// the Module is not returned then.
//
// Load panics when the VM is running (a script cannot load a script).
func (vm *VM) Load(prog *Program) (*Module, error) {
	m := &Module{vm: vm, prog: prog, globals: make([]Value, len(prog.globals))}
	for g, p := range prog.funcs {
		if p != nil {
			m.globals[g] = funcValue(&Func{proto: p, mod: m})
		}
	}
	if _, err := (&Func{proto: prog.init, mod: m}).Call(nil, nil); err != nil {
		return nil, err
	}
	for _, p := range prog.inits {
		if _, err := (&Func{proto: p, mod: m}).Call(nil, nil); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// Program returns the Program m was loaded from.
func (m *Module) Program() *Program { return m.prog }

// Func returns the top-level function name, or nil when the script declares
// no function by that name.
func (m *Module) Func(name string) *Func {
	g, ok := m.prog.byName[name]
	if !ok || m.prog.funcs[g] == nil {
		return nil
	}
	return m.globals[g].fn()
}

// Global returns the current value of the top-level var or func name, and
// false when the script declares no such global.
func (m *Module) Global(name string) (Value, bool) {
	g, ok := m.prog.byName[name]
	if !ok {
		return Value{}, false
	}
	return m.globals[g], true
}

// Name returns the function's name as declared.
func (f *Func) Name() string { return f.proto.name }

// Call runs f with args and copies its results into results. It returns
// how many results f returned; results beyond len(results) are dropped, and
// entries past the returned count are left as they were. args and results
// stay owned by the caller and are not retained, so a call allocates
// nothing once the VM's register file is large enough.
//
// A script error is returned as a [*RuntimeError] and leaves the VM usable.
// A wrong number of arguments is such an error too.
//
// Call panics when f is nil and when the VM is already running a call:
// milestone 1 has no host functions, so a call can only start from the
// host's top level.
func (f *Func) Call(args, results []Value) (int, error) {
	if f == nil {
		panic("goscript: Call of a nil *Func")
	}
	vm := f.mod.vm
	if vm.running {
		panic("goscript: Call while the VM is running a call")
	}
	p := f.proto
	if len(args) != p.params {
		return 0, &RuntimeError{
			Pos: token.Position{Filename: p.file},
			Msg: fmt.Sprintf("%s takes %d arguments, got %d", p.name, p.params, len(args)),
		}
	}
	// Lay the call out like a call from script code: register 0 stands
	// for the callee and receives the results, the frame starts at 1 with
	// the arguments in place.
	vm.ensure(1 + p.registers)
	copy(vm.regs[1:], args)
	vm.frames = append(vm.frames, frame{fn: f, base: 1, ret: 0, want: resultsVar})
	if err := vm.run(0); err != nil {
		return 0, err
	}
	n := vm.top
	copy(results, vm.regs[:n])
	return n, nil
}
