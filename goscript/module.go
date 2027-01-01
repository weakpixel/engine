package goscript

import (
	"fmt"
	"go/token"
	"math"
)

// Module is a [Program] loaded into a [VM]: the program's code with its own
// globals. Loading the same Program twice gives two independent Modules.
type Module struct {
	vm      *VM
	prog    *Program
	globals []Value
	// imports caches where each import ref of prog was found.
	imports []importSlot
}

// Func is a function value: a script function of a [Module], a closure, or
// a host function registered with [Env.Func].
type Func struct {
	proto  *proto
	mod    *Module
	upvals []*cell // a closure's captured variables

	native func(*Call) error // host functions only
	name   string            // host functions only
}

// Load instantiates prog in vm: it allocates the globals, then runs the
// top-level var initializers (in dependency order) and the init functions
// (in source order). An error is the first initializer's [*RuntimeError];
// the Module is not returned then.
func (vm *VM) Load(prog *Program) (*Module, error) {
	m := &Module{vm: vm, prog: prog, globals: make([]Value, len(prog.globals)), imports: make([]importSlot, len(prog.importRefs))}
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

// NewStruct returns a new value of the script struct type typeName, with
// every field at its zero value, and false when the script declares no such
// struct type. The value is a reference, as in a script: it belongs to m,
// and its methods run in m. Types need not be exported.
func (m *Module) NewStruct(typeName string) (Value, bool) {
	st := m.structType(typeName)
	if st == nil {
		return Value{}, false
	}
	return newStruct(st, m), true
}

// Method returns the method name of the struct type typeName, or nil when
// the script declares no such type or method. Call it with the receiver
// (a value from [Module.NewStruct]) as the first argument. A value receiver
// works on a copy of the struct, as in a script.
func (m *Module) Method(typeName, name string) *Func {
	st := m.structType(typeName)
	if st == nil {
		return nil
	}
	id, ok := m.prog.nameIDs[name]
	if !ok || id >= len(st.methods) || st.methods[id] < 0 {
		return nil
	}
	return m.globals[st.methods[id]].fn()
}

// structType returns the struct type declared as typeName, or nil.
func (m *Module) structType(typeName string) *structType {
	for _, st := range m.prog.structs {
		if st.name == typeName {
			return st
		}
	}
	return nil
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

// SetGlobal sets the top-level var name and reports whether the script
// declares it. Functions cannot be replaced.
func (m *Module) SetGlobal(name string, v Value) bool {
	g, ok := m.prog.byName[name]
	if !ok || m.prog.funcs[g] != nil {
		return false
	}
	m.globals[g] = v
	return true
}

// Name returns the function's name as declared ("func" for a closure).
func (f *Func) Name() string {
	if f.native != nil {
		return f.name
	}
	return f.proto.name
}

// NumParams returns how many parameters the script function f declares, a
// variadic one included, so a host can offer more arguments than a script
// has to take. It is 0 for a host function.
func (f *Func) NumParams() int {
	if f.native != nil {
		return 0
	}
	return f.proto.params
}

// Variadic reports whether the last parameter of the script function f
// takes any number of arguments.
func (f *Func) Variadic() bool { return f.native == nil && f.proto.variadic }

// Value returns f as a Value, to pass a function to a script.
func (f *Func) Value() Value {
	if f == nil {
		return Value{}
	}
	return funcValue(f)
}

// AsFunc returns v's function and true when v is a script or host function
// value (not a builtin).
func (v Value) AsFunc() (*Func, bool) {
	if v.kind() != KindFunc {
		return nil, false
	}
	return v.fn(), true
}

// Call runs f with args and copies its results into results. It returns
// how many results f returned; results beyond len(results) are dropped, and
// entries past the returned count are left as they were. args and results
// stay owned by the caller and are not retained, so a call allocates
// nothing once the VM's register file is large enough.
//
// A script error is returned as a [*RuntimeError] and leaves the VM usable.
// A wrong number of arguments is such an error too.
//
// Call may be used from inside a host function ([Call.VM]): the call runs
// on top of the running one and shares its instruction budget.
//
// Call panics when f is nil.
func (f *Func) Call(args, results []Value) (int, error) {
	if f == nil {
		panic("goscript: Call of a nil *Func")
	}
	if f.native != nil {
		return f.callNative(args, results)
	}
	vm := f.mod.vm
	p := f.proto
	if msg := checkArgCount(p, len(args)); msg != "" {
		return 0, &RuntimeError{Pos: token.Position{Filename: p.file}, Msg: msg}
	}
	// Lay the call out like a call from script code, above the registers
	// of a running call: one register for the callee, which receives the
	// results, then the frame with the arguments in place.
	start, depth := 0, len(vm.frames)
	if depth == vm.outer {
		vm.steps = vm.budget
		if vm.budget <= 0 {
			vm.steps = math.MaxInt64
		}
	}
	if depth > 0 {
		top := vm.frames[depth-1]
		start = top.base + top.fn.proto.registers
	}
	vm.ensure(start + 1 + max(p.registers, len(args)+1))
	copy(vm.regs[start+1:], args)
	nargs := len(args)
	if p.variadic {
		nargs = vm.packVariadic(p, start+1, nargs)
	}
	vm.frames = append(vm.frames, frame{fn: f, base: start + 1, ret: start, want: resultsVar})
	if err := vm.run(depth); err != nil {
		return 0, err
	}
	n := vm.top - start
	copy(results, vm.regs[start:start+n])
	return n, nil
}

// callNative calls a host function from the host, through the same Call
// plumbing the VM uses.
func (f *Func) callNative(args, results []Value) (int, error) {
	vm := hostCallVM
	c := &Call{vm: vm, name: f.name, args: args}
	if err := f.native(c); err != nil {
		return 0, err
	}
	copy(results, c.res[:c.nres])
	return c.nres, nil
}

// hostCallVM is the VM of a host function called directly from Go: none.
var hostCallVM *VM

// checkArgCount returns a message when nargs does not fit p's parameters.
func checkArgCount(p *proto, nargs int) string {
	if p.variadic {
		if nargs < p.params-1 {
			return fmt.Sprintf("%s takes at least %d arguments, got %d", p.name, p.params-1, nargs)
		}
		return ""
	}
	if nargs != p.params {
		return fmt.Sprintf("%s takes %d arguments, got %d", p.name, p.params, nargs)
	}
	return ""
}
