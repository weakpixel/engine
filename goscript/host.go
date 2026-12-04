package goscript

import (
	"fmt"
	"strings"
	"sync"
	"unsafe"
)

// Type is a value type defined by the host, such as a vector, a color or a
// handle to a Go object. Register it with [Env.Type] before compiling a
// script that names it.
//
// An inline type keeps its whole value in 64 bits (two float32, a packed
// color): making, copying and passing its values never allocates. A heap
// type points at a Go value of the host ([HostValue], [HostPointer]).
//
// The hooks are optional. They run on the VM's goroutine and must not keep
// the Values of a [Call] beyond it.
type Type struct {
	// Name is how scripts write the type in annotations and how errors
	// name it. It must be a Go identifier.
	Name string
	// Inline selects the 64-bit inline representation ([Type.Make],
	// [Type.Bits]); otherwise values are pointers ([HostValue]).
	Inline bool
	// Fields are read as v.Name and written as v.Name = x.
	Fields map[string]Field
	// Methods are called as v.Name(args); the receiver is argument 0.
	Methods map[string]func(*Call) error
	// Binary implements the arithmetic operators where one operand has
	// this type (the other may be any value, as in v * 2). It returns an
	// error for an operand it does not support.
	Binary func(op Op, a, b Value) (Value, error)
	// Equal replaces bitwise (inline) or pointer (heap) equality.
	Equal func(a, b Value) bool
	// String formats a value for print; nil prints the type's name.
	String func(v Value) string

	index       int              // in hostTypes, from 1; 0 until registered
	methodFuncs map[string]*Func // Methods as function values, made once
}

// Field is a field of a host [Type].
type Field struct {
	// Get returns the field of v.
	Get func(v Value) Value
	// Set returns v with the field set to x: a new value for an inline
	// type, the same pointer after storing for a heap type. Nil makes the
	// field read-only.
	Set func(v, x Value) (Value, error)
}

// Op is an arithmetic operator handed to [Type.Binary].
type Op uint8

// The operators a host type can implement.
const (
	OpAdd Op = iota
	OpSub
	OpMul
	OpDiv
	OpMod
	OpNeg // unary minus: b is nil
)

var hostOpNames = [...]string{"+", "-", "*", "/", "%", "-"}

// String returns the operator as scripts write it, such as "+".
func (o Op) String() string {
	if int(o) < len(hostOpNames) {
		return hostOpNames[o]
	}
	return fmt.Sprintf("Op(%d)", o)
}

// maxHostTypes bounds the host types of a process: their index must fit in
// 8 bits of a heap Value's u word, and each needs a sentinel in hostTags.
const maxHostTypes = 255

var (
	// hostTags are the sentinels of inline host values: &hostTags[i] marks
	// type i. Like scalarTags they are never read or written.
	hostTags     [maxHostTypes + 1]byte
	hostTypes    [maxHostTypes + 1]*Type
	hostTypesMu  sync.Mutex
	numHostTypes int
)

func hostTagIndex(p unsafe.Pointer) (int, bool) {
	off := uintptr(p) - uintptr(unsafe.Pointer(&hostTags[0]))
	if off < uintptr(len(hostTags)) {
		return int(off), true
	}
	return 0, false
}

// hostTypeOf returns the type of a KindHost value.
func hostTypeOf(v Value) *Type {
	if i, ok := hostTagIndex(v.p); ok {
		return hostTypes[i]
	}
	return hostTypes[(v.u>>8)&0xFF]
}

// register gives t its index once; types are process-wide because their
// sentinels are.
func (t *Type) register() {
	hostTypesMu.Lock()
	defer hostTypesMu.Unlock()
	if t.index != 0 {
		return
	}
	if !isIdent(t.Name) {
		panic("goscript: host type name " + fmt.Sprintf("%q", t.Name) + " is not an identifier")
	}
	if numHostTypes == maxHostTypes {
		panic(fmt.Sprintf("goscript: more than %d host types", maxHostTypes))
	}
	numHostTypes++
	t.index = numHostTypes
	t.methodFuncs = map[string]*Func{}
	for name, m := range t.Methods {
		t.methodFuncs[name] = &Func{native: m, name: t.Name + "." + name}
	}
	hostTypes[t.index] = t
}

// Make returns an inline value of t with the given bits. It panics when t
// is not inline or not registered with an [Env].
func (t *Type) Make(bits uint64) Value {
	if !t.Inline || t.index == 0 {
		panic("goscript: Make on a host type that is not inline or not registered: " + t.Name)
	}
	return Value{p: unsafe.Pointer(&hostTags[t.index]), u: bits}
}

// Bits returns the bits of v and true when v is an inline value of t.
func (t *Type) Bits(v Value) (uint64, bool) {
	if t.index == 0 || v.p != unsafe.Pointer(&hostTags[t.index]) {
		return 0, false
	}
	return v.u, true
}

// HostValue returns p as a value of the heap type t. A nil p gives nil. It
// panics when t is inline or not registered with an [Env].
func HostValue[T any](t *Type, p *T) Value {
	if t.Inline || t.index == 0 {
		panic("goscript: HostValue on a host type that is inline or not registered: " + t.Name)
	}
	if p == nil {
		return Value{}
	}
	return Value{p: unsafe.Pointer(p), u: heapTag | uint64(KindHost) | uint64(t.index)<<8}
}

// HostPointer returns the pointer of v and true when v is a value of the
// heap type t. T must be the type the values of t were made from; the
// pointer stays valid for as long as the host keeps it alive.
func HostPointer[T any](t *Type, v Value) (*T, bool) {
	if t.Inline || t.index == 0 || v.p == nil || v.u != heapTag|uint64(KindHost)|uint64(t.index)<<8 {
		return nil, false
	}
	return (*T)(v.p), true
}

// Env is what the host offers scripts: functions, grouped in namespaces by
// dotted names, and value types. [Compile] resolves every name of a script
// against it, so a misspelled host name is a compile error. Build an Env
// before compiling and do not change it while a Program compiled with it is
// loaded.
type Env struct {
	funcs      map[string]*Func // by full name, "sound.Play" or "clamp"
	namespaces map[string]bool
	types      map[string]*Type
}

// NewEnv returns an empty Env.
func NewEnv() *Env {
	return &Env{funcs: map[string]*Func{}, namespaces: map[string]bool{}, types: map[string]*Type{}}
}

// Func registers fn under name: "clamp" is called as clamp(x), and
// "sound.Play" as sound.Play(key), which makes sound a namespace. It panics
// when name is not an identifier or two joined by a dot, when it is
// already registered, or when it collides with a namespace.
func (e *Env) Func(name string, fn func(*Call) error) {
	ns, member, dotted := strings.Cut(name, ".")
	if !isIdent(ns) || (dotted && !isIdent(member)) {
		panic(fmt.Sprintf("goscript: host function name %q must be an identifier or ns.Name", name))
	}
	if _, dup := e.funcs[name]; dup {
		panic("goscript: host function " + name + " registered twice")
	}
	if (dotted && e.funcs[ns] != nil) || (!dotted && e.namespaces[ns]) {
		panic("goscript: host function " + name + " collides with a namespace")
	}
	if dotted {
		e.namespaces[ns] = true
	}
	e.funcs[name] = &Func{native: fn, name: name}
}

// Type registers t, making its name usable in type annotations. It panics
// when t's name is not an identifier or already registered here, or when
// the process has more than 255 host types.
func (e *Env) Type(t *Type) {
	t.register()
	if _, dup := e.types[t.Name]; dup {
		panic("goscript: host type " + t.Name + " registered twice")
	}
	e.types[t.Name] = t
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if !(r == '_' || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') || (i > 0 && '0' <= r && r <= '9')) {
			return false
		}
	}
	return true
}

// maxHostResults is how many results a host function can return.
const maxHostResults = 8

// Call is one call of a host function. The VM reuses Calls: do not keep a
// *Call, or the slice from Args, after the function returns.
type Call struct {
	vm   *VM
	name string
	args []Value
	res  [maxHostResults]Value
	nres int
}

// VM returns the VM running the call, for reentrant calls of script
// functions ([Func.Call] works from inside a host function).
func (c *Call) VM() *VM { return c.vm }

// Args returns the arguments. The slice aliases the VM's registers.
func (c *Call) Args() []Value { return c.args }

// Arg returns argument i, or nil when there are fewer arguments.
func (c *Call) Arg(i int) Value {
	if i < len(c.args) {
		return c.args[i]
	}
	return Value{}
}

// Return sets the results; it replaces earlier ones. It panics past
// eight results.
func (c *Call) Return(results ...Value) {
	if len(results) > maxHostResults {
		panic(fmt.Sprintf("goscript: a host function returns at most %d results", maxHostResults))
	}
	c.nres = copy(c.res[:], results)
}

// Int returns argument i as an int, or an error naming the function and
// the argument when it is missing or not an int.
func (c *Call) Int(i int) (int64, error) {
	if n, ok := c.Arg(i).AsInt(); ok {
		return n, nil
	}
	return 0, c.argError(i, "int")
}

// Float returns argument i as a float; an int converts.
func (c *Call) Float(i int) (float64, error) {
	if f, ok := c.Arg(i).Number(); ok {
		return f, nil
	}
	return 0, c.argError(i, "float")
}

// String returns argument i as a string.
func (c *Call) String(i int) (string, error) {
	if s, ok := c.Arg(i).AsString(); ok {
		return s, nil
	}
	return "", c.argError(i, "string")
}

// Bool returns argument i as a bool.
func (c *Call) Bool(i int) (bool, error) {
	if b, ok := c.Arg(i).AsBool(); ok {
		return b, nil
	}
	return false, c.argError(i, "bool")
}

func (c *Call) argError(i int, want string) error {
	if i >= len(c.args) {
		return fmt.Errorf("%s: missing argument %d (%s)", c.name, i+1, want)
	}
	return fmt.Errorf("%s: argument %d: want %s, got %s", c.name, i+1, want, c.args[i].Kind())
}
