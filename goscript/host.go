package goscript

import (
	"fmt"
	"go/token"
	"maps"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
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
	// New makes a value from a composite literal, T{A: 1, B: x}. The call's
	// arguments are the literal's field names (as strings) and values,
	// alternating, in source order; the compiler has checked that every
	// name is a field of the type. Nil makes literals of the type a compile
	// error. It may allocate: a literal makes a value.
	New func(c *Call) error
	// ZeroValue makes a declared but unassigned value of the type start at
	// its zero, as in Go, instead of nil: Make(0) for an inline type, a new
	// value from New without fields for a heap type. A field of a script
	// struct starts at zero only for an inline type; for a heap type it is
	// nil, like a field that holds another script struct. A heap type
	// without New ignores it.
	ZeroValue bool
	// Range and Next make the values rangeable: for k, v := range x. Range,
	// if set, returns the starting state of a loop over v (otherwise it is
	// nil); Next is called with v and a pointer to the state before every
	// step and returns the step's key and value, or ok false when the loop
	// is done. The VM keeps the state in a register, so a loop whose hooks
	// do not allocate allocates nothing. A loop left with break or return
	// gets no further call. Nil Next makes ranging over the type an error.
	// Like the Field hooks, they get the VM and must not call scripts.
	Range func(vm *VM, v Value) (state Value, err error)
	Next  func(vm *VM, v Value, state *Value) (key, value Value, ok bool, err error)
	// Select reads v.name for a name that is not in Fields, for values
	// whose fields are only known at run time (a path into another type,
	// as in comp.Parent.Local.Pos). Nil makes reading such a name an error.
	// The compiler still requires name to be a field of some type. Like the
	// Field hooks, it gets the VM and must not call scripts.
	Select func(vm *VM, v Value, name string) (Value, error)
	// TypeSelect reads T.name on the value that names this type, such as
	// comp.Transform.Pos. The compiler accepts it only for a name in
	// Fields. Nil makes selecting on the type value a compile error. Like
	// the Field hooks, it must not call scripts.
	TypeSelect func(vm *VM, name string) (Value, error)
	// MethodTypes are the signatures of Methods, by name, for the
	// compiler's checks; a method without one is not checked.
	MethodTypes map[string]Signature
	// RangeKey and RangeValue are the types a range loop over the values
	// yields, for the compiler's checks; zero means any.
	RangeKey, RangeValue ValueType

	index       int              // in hostTypes, from 1; 0 until registered
	methodFuncs map[string]*Func // Methods as function values, made once
	newFunc     *Func            // New as a function value, made once
}

// Field is a field of a host [Type]. The hooks get the VM running the
// script, so a host that keeps state per VM ([VM.SetHost]) can reach it;
// they must not call script functions. An error stops the script with a
// runtime error at the access.
type Field struct {
	// Get returns the field of v.
	Get func(vm *VM, v Value) (Value, error)
	// Set returns v with the field set to x: a new value for an inline
	// type, the same pointer after storing for a heap type. Nil makes the
	// field read-only.
	Set func(vm *VM, v, x Value) (Value, error)
	// Type is the type of the field's values, for the compiler's checks:
	// a script that reads the field knows its type, and one that assigns a
	// value of another type does not compile. Zero means any.
	Type ValueType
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

// maxHostTypes bounds the host types of a process. An engine makes one per
// component type and per struct type inside one, so it is above the ECS's
// 4096 components. The index takes 16 bits of a heap Value's u word, and
// each type has a one-byte sentinel in hostTags.
const maxHostTypes = 8191

// The u word of a heap host value: heapTag, KindHost in the low byte, the
// type index in the next 16 bits, and 32 bits the host chooses (see
// [Type.Ref]).
const (
	hostIndexShift = 8
	hostExtraShift = 24
	hostIndexMask  = 0xFFFF << hostIndexShift
	hostExtraMask  = 0xFFFFFFFF << hostExtraShift
)

// heapHostTag returns the u word of a heap value of the type with index i.
func heapHostTag(i int, extra uint32) uint64 {
	return heapTag | uint64(KindHost) | uint64(i)<<hostIndexShift | uint64(extra)<<hostExtraShift
}

var (
	// hostTags are the sentinels of inline host values: &hostTags[i] marks
	// type i. Like scalarTags they are never read or written.
	hostTags     [maxHostTypes + 1]byte
	hostTypes    [maxHostTypes + 1]*Type
	hostTypesMu  sync.Mutex
	numHostTypes int
	// freeHostTypes are the indexes up to numHostTypes that Release gave back.
	freeHostTypes []int
)

func hostTagIndex(p unsafe.Pointer) (int, bool) {
	off := uintptr(p) - uintptr(unsafe.Pointer(&hostTags[0]))
	if off < uintptr(len(hostTags)) {
		return int(off), true
	}
	return 0, false
}

// HostTypeOf returns the host type of v and true when v is a host value
// (inline or heap).
func HostTypeOf(v Value) (*Type, bool) {
	if v.kind() != KindHost {
		return nil, false
	}
	return hostTypeOf(v), true
}

// hostTypeOf returns the type of a KindHost value.
func hostTypeOf(v Value) *Type {
	if i, ok := hostTagIndex(v.p); ok {
		return hostTypes[i]
	}
	return hostTypes[(v.u&hostIndexMask)>>hostIndexShift]
}

// register gives t its index once; types are process-wide because their
// sentinels are.
func (t *Type) register() {
	hostTypesMu.Lock()
	defer hostTypesMu.Unlock()
	if t.index != 0 {
		return
	}
	if n := len(freeHostTypes); n > 0 {
		t.index = freeHostTypes[n-1]
		freeHostTypes = freeHostTypes[:n-1]
	} else if numHostTypes == maxHostTypes {
		panic(fmt.Sprintf("goscript: more than %d host types", maxHostTypes))
	} else {
		numHostTypes++
		t.index = numHostTypes
	}
	t.methodFuncs = map[string]*Func{}
	for name, m := range t.Methods {
		t.methodFuncs[name] = &Func{native: m, name: t.Name + "." + name}
	}
	if t.New != nil {
		t.newFunc = &Func{native: t.New, name: t.Name}
	}
	hostTypes[t.index] = t
}

// Release gives the place of t in the process's table of host types back, so
// a host that makes types again and again, one set for each of its runtimes,
// does not run out of them. Call it when nothing uses t or a value of t any
// more: no Env, no Program and no script value. Releasing a type that is not
// registered does nothing.
func (t *Type) Release() {
	hostTypesMu.Lock()
	defer hostTypesMu.Unlock()
	if t.index == 0 {
		return
	}
	hostTypes[t.index] = nil
	freeHostTypes = append(freeHostTypes, t.index)
	t.index = 0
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
	return Value{p: unsafe.Pointer(p), u: heapHostTag(t.index, 0)}
}

// HostPointer returns the pointer of v and true when v is a value of the
// heap type t. T must be the type the values of t were made from; the
// pointer stays valid for as long as the host keeps it alive.
func HostPointer[T any](t *Type, v Value) (*T, bool) {
	if t.Inline || t.index == 0 || v.p == nil || v.u&^hostExtraMask != heapHostTag(t.index, 0) {
		return nil, false
	}
	return (*T)(v.p), true
}

// Ref returns a value of the heap type t pointing at p, with 32 bits of host
// data carried in the value itself, so a host can check it on every access
// without a lookup (a generation, an epoch). p must point into memory the
// garbage collector knows (a Go allocation, possibly into the middle of
// it). A nil p gives nil. It panics like [HostValue].
//
// Use it instead of HostValue when the values point into memory the host
// owns as raw bytes, such as a field of a struct held by reference.
func (t *Type) Ref(p unsafe.Pointer, extra uint32) Value {
	if t.Inline || t.index == 0 {
		panic("goscript: Ref on a host type that is inline or not registered: " + t.Name)
	}
	if p == nil {
		return Value{}
	}
	return Value{p: p, u: heapHostTag(t.index, extra)}
}

// Deref returns the pointer and the extra bits of v and true when v is a
// value of the heap type t (made by Ref or HostValue).
func (t *Type) Deref(v Value) (unsafe.Pointer, uint32, bool) {
	if t.Inline || t.index == 0 || v.p == nil || v.u&^hostExtraMask != heapHostTag(t.index, 0) {
		return nil, 0, false
	}
	return v.p, uint32((v.u & hostExtraMask) >> hostExtraShift), true
}

// Env is what the host offers scripts: functions, grouped in namespaces by
// dotted names, and value types. [Compile] resolves every name of a script
// against it, so a misspelled host name is a compile error. Build an Env
// before compiling.
//
// An Env only grows: a name, once added, stays. It is safe for concurrent
// use, so a host may add names (say, the components of a library that just
// loaded) while other goroutines compile; each [Compile] sees the Env as it
// was when the compile started, and Programs compiled earlier keep working.
type Env struct {
	// mu guards the maps: writers add names, Compile holds a read lock for
	// the whole compile so it sees one consistent Env.
	mu          sync.RWMutex
	funcs       map[string]*Func // by full name, "sound.Play" or "clamp"
	namespaces  map[string]bool  // proper prefixes of dotted names: "comp", "comp.gfx"
	types       map[string]*Type // by full name, "gfx.Transform" or "Vec"
	groups      map[string]bool  // first parts of dotted field names
	globals     map[string]Value
	unnamed     []*Type                           // FieldType: reachable by field access only
	importer    Importer                          // SetImporter
	sigs        map[string]Signature              // TypedFunc, by function name
	hooks       map[string]map[string][]ValueType // Hook: package, function, parameter types
	prefixHooks []prefixHook                      // HookPrefix, in order
	docs        map[string]string                 // Doc, by name ("world.Query" for a member)
}

// NewEnv returns an empty Env.
func NewEnv() *Env {
	return &Env{
		funcs:      map[string]*Func{},
		namespaces: map[string]bool{},
		types:      map[string]*Type{},
		groups:     map[string]bool{},
		globals:    map[string]Value{},
		sigs:       map[string]Signature{},
		hooks:      map[string]map[string][]ValueType{},
		docs:       map[string]string{},
	}
}

// Extend returns an Env with everything e has now, for a script that gets
// names of its own: what is added to the result is not in e, and what is added
// to e later is not in the result. The types are shared, so Programs of both
// run on one VM and exchange values.
func (e *Env) Extend() *Env {
	e.mu.RLock()
	defer e.mu.RUnlock()
	x := &Env{
		funcs:       maps.Clone(e.funcs),
		namespaces:  maps.Clone(e.namespaces),
		types:       maps.Clone(e.types),
		groups:      maps.Clone(e.groups),
		globals:     maps.Clone(e.globals),
		unnamed:     slices.Clone(e.unnamed),
		importer:    e.importer,
		sigs:        maps.Clone(e.sigs),
		hooks:       map[string]map[string][]ValueType{},
		prefixHooks: slices.Clone(e.prefixHooks),
		docs:        maps.Clone(e.docs),
	}
	for pkg, hooks := range e.hooks {
		x.hooks[pkg] = maps.Clone(hooks)
	}
	return x
}

// cutName splits a host name at its last dot: "comp.Transform" into
// namespace "comp.gfx" and member "Transform", and "clamp" into "" and
// "clamp". ok is false unless every dotted part is an identifier.
func cutName(name string) (ns, member string, dotted, ok bool) {
	for part := range strings.SplitSeq(name, ".") {
		if !isIdent(part) {
			return "", "", false, false
		}
	}
	i := strings.LastIndexByte(name, '.')
	if i < 0 {
		return "", name, false, true
	}
	return name[:i], name[i+1:], true, true
}

// cutField splits a host field name "group.Name" or "Name"; ok is false for
// anything else. Field names have at most one dot: x.g.N is one field.
func cutField(name string) (group, member string, dotted, ok bool) {
	group, member, dotted = strings.Cut(name, ".")
	return group, member, dotted, isIdent(group) && (!dotted || isIdent(member))
}

// taken reports whether a plain name is already a host function, type,
// global or namespace.
func (e *Env) taken(name string) bool {
	_, isType := e.types[name]
	_, isGlobal := e.globals[name]
	return e.funcs[name] != nil || isType || isGlobal || e.namespaces[name]
}

// Func registers fn under name: "clamp" is called as clamp(x), and
// "sound.Play" as sound.Play(key), which makes sound a namespace. Names
// nest: "a.b.F" makes namespaces a and a.b. It panics when name is not
// identifiers joined by dots, when it is
// already registered, or when it collides with a namespace.
func (e *Env) Func(name string, fn func(*Call) error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	ns, _, dotted, ok := cutName(name)
	if !ok {
		panic(fmt.Sprintf("goscript: host function name %q must be an identifier or ns.Name", name))
	}
	if _, dup := e.funcs[name]; dup {
		panic("goscript: host function " + name + " registered twice")
	}
	if _, dup := e.globals[name]; dup {
		panic("goscript: host function " + name + " collides with a host global")
	}
	e.claim(name, ns, dotted, "host function")
	e.funcs[name] = &Func{native: fn, name: name}
}

// TypedFunc registers fn under name like [Env.Func], with the signature
// the compiler checks calls against: argument count and types, and the
// types of the results that scripts use.
func (e *Env) TypedFunc(name string, sig Signature, fn func(*Call) error) {
	e.Func(name, fn)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.sigs[name] = sig
}

// Hook declares the parameter types of the functions named name in the
// scripts whose package clause is pkg: the functions the host calls, such
// as a behavior's Update(self, dt). A parameter written without a type
// gets the declared one, so the compiler checks its uses; a parameter
// written with another type is a compile error. Extra parameters and a
// function of that name in another package are unaffected.
func (e *Env) Hook(pkg, name string, params ...ValueType) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.hooks[pkg] == nil {
		e.hooks[pkg] = map[string][]ValueType{}
	}
	e.hooks[pkg][name] = params
}

// HookPrefix is [Env.Hook] for every function named prefix or prefix and
// then anything but a lower-case letter, in every package: the test functions
// of a game, TestXxx(t). A name that has a hook of its own keeps it.
func (e *Env) HookPrefix(prefix string, params ...ValueType) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.prefixHooks = append(e.prefixHooks, prefixHook{prefix: prefix, params: params})
}

// prefixHook is one [Env.HookPrefix].
type prefixHook struct {
	prefix string
	params []ValueType
}

// startsLower reports whether s starts with a lower-case letter.
func startsLower(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsLower(r)
}

// hook returns the parameter types declared for function name of package
// pkg, nil for none.
func (e *Env) hook(pkg, name string) []ValueType {
	if params, ok := e.hooks[pkg][name]; ok {
		return params
	}
	for _, h := range e.prefixHooks {
		if rest, ok := strings.CutPrefix(name, h.prefix); ok && !startsLower(rest) {
			return h.params
		}
	}
	return nil
}

// claim checks that a new dotted or plain name does not collide with a
// namespace or a plain name, and records its namespaces: every proper
// prefix of a dotted name, so "comp.Transform" makes comp and comp.gfx
// namespaces.
func (e *Env) claim(name, ns string, dotted bool, what string) {
	_, isType := e.types[name]
	if isType {
		panic("goscript: " + what + " " + name + " collides with a host type")
	}
	if dotted {
		if e.namespaces[name] {
			panic("goscript: " + what + " " + name + " collides with a namespace")
		}
		prefixes := prefixes(ns)
		for _, p := range prefixes {
			_, isType := e.types[p]
			_, isGlobal := e.globals[p]
			if e.funcs[p] != nil || isType || isGlobal {
				panic("goscript: " + what + " " + name + " collides with a namespace")
			}
		}
		for _, p := range prefixes {
			e.namespaces[p] = true
		}
		return
	}
	if e.taken(name) {
		panic("goscript: " + what + " " + name + " collides with a namespace")
	}
}

// prefixes returns the namespace ns and its outer namespaces: "a.b" gives
// "a" and "a.b".
func prefixes(ns string) []string {
	var all []string
	for i := range len(ns) {
		if ns[i] == '.' {
			all = append(all, ns[:i])
		}
	}
	return append(all, ns)
}

// Type registers t, making its name usable as a value in expressions
// ([TypeOf] reads it back) and, for a plain or ns.Name name, in type
// annotations (Go syntax has no a.b.T type). A dotted name such as
// "comp.Transform" puts the type in namespace comp.gfx, like a dotted
// function. A field whose name is dotted, such as "gfx.Transform", makes
// its first part a reserved group: the compiler reads x.Transform as
// that one field, and a script struct may not declare a field named gfx.
//
// It panics when t's name or a field name is not an identifier or ns.Name,
// when the name is already registered here or collides with a namespace,
// or when the process has more than 8191 host types.
func (e *Env) Type(t *Type) {
	e.mu.Lock()
	defer e.mu.Unlock()
	ns, _, dotted, ok := cutName(t.Name)
	if !ok {
		panic("goscript: host type name " + fmt.Sprintf("%q", t.Name) + " is not an identifier or ns.Name")
	}
	for name := range t.Fields {
		g, _, isGroup, ok := cutField(name)
		if !ok {
			panic(fmt.Sprintf("goscript: field name %q of host type %s is not an identifier or group.Name", name, t.Name))
		}
		if isGroup {
			e.groups[g] = true
		}
	}
	t.register()
	if _, dup := e.types[t.Name]; dup {
		panic("goscript: host type " + t.Name + " registered twice")
	}
	e.claim(t.Name, ns, dotted, "host type")
	e.types[t.Name] = t
}

// NamedType returns the type registered with [Env.Type] under name, nil for
// none.
func (e *Env) NamedType(name string) *Type {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.types[name]
}

// FieldType registers t for field and method access only: values of t
// that host functions or fields return work in scripts, but scripts cannot
// name t (no annotation, literal or type value), so its name only appears
// in messages and need not be unique. Use it for the struct types nested in
// a host type's fields. Dotted field names make groups as for [Env.Type].
func (e *Env) FieldType(t *Type) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for name := range t.Fields {
		if g, _, isGroup, ok := cutField(name); ok && isGroup {
			e.groups[g] = true
		}
	}
	t.register()
	e.unnamed = append(e.unnamed, t)
}

// AddField adds field name to the host type t, which must be registered
// with e ([Env.Type] or [Env.FieldType]). Scripts compiled from then on can
// use it; Programs compiled earlier are unaffected. It is how a host grows
// a type while scripts compile on other goroutines, say the Entity type
// when a library declares a component: write t.Fields only before t is
// registered, and through AddField after. A dotted name makes a group as
// for [Env.Type].
//
// It panics when name is not an identifier or group.Name, or t already has
// a field of that name.
func (e *Env) AddField(t *Type, name string, f Field) {
	e.mu.Lock()
	defer e.mu.Unlock()
	g, _, isGroup, ok := cutField(name)
	if !ok {
		panic(fmt.Sprintf("goscript: field name %q of host type %s is not an identifier or group.Name", name, t.Name))
	}
	if _, dup := t.Fields[name]; dup {
		panic(fmt.Sprintf("goscript: host type %s already has a field %s", t.Name, name))
	}
	if isGroup {
		e.groups[g] = true
	}
	if t.Fields == nil {
		t.Fields = map[string]Field{}
	}
	t.Fields[name] = f
}

// allTypes returns the named and the unnamed types.
func (e *Env) allTypes() []*Type {
	all := make([]*Type, 0, len(e.types)+len(e.unnamed))
	for _, t := range e.types {
		all = append(all, t)
	}
	return append(all, e.unnamed...)
}

// Global registers a read-only global: scripts read name as v, call its
// methods and read its fields (world.Spawn(...), res.Settings). A
// dotted name, "math.Pi", puts the global in a namespace like a dotted
// function. It panics when name is not an identifier or ns.Name, or is
// already a host function, type, global or namespace.
func (e *Env) Global(name string, v Value) {
	e.mu.Lock()
	defer e.mu.Unlock()
	ns, _, dotted, ok := cutName(name)
	if !ok {
		panic(fmt.Sprintf("goscript: host global name %q is not an identifier or ns.Name", name))
	}
	if _, dup := e.globals[name]; dup || e.funcs[name] != nil {
		panic("goscript: host global " + name + " registered twice or collides with a host name")
	}
	if !dotted && e.taken(name) {
		panic("goscript: host global " + name + " registered twice or collides with a host name")
	}
	e.claim(name, ns, dotted, "host global")
	e.globals[name] = v
}

// typeType is the type of the values that name a host type: comp.Sprite in
// world.Remove(e, comp.Sprite). Its bits are the named type's index.
var typeType = &Type{Name: "type", Inline: true}

func init() {
	typeType.String = func(v Value) string { t, _ := TypeOf(v); return t.Name }
	typeType.Select = func(vm *VM, v Value, name string) (Value, error) {
		t, _ := TypeOf(v)
		if t.TypeSelect == nil {
			return Value{}, fmt.Errorf("type %s has no field %s", t.Name, name)
		}
		return t.TypeSelect(vm, name)
	}
	typeType.register()
}

// typeValue returns the value that names t.
func typeValue(t *Type) Value { return typeType.Make(uint64(t.index)) }

// TypeOf returns the host type that v names and true when v is a type name
// used as a value, such as comp.Sprite in world.Remove(e, comp.Sprite).
func TypeOf(v Value) (*Type, bool) {
	bits, ok := typeType.Bits(v)
	if !ok {
		return nil, false
	}
	return hostTypes[bits], true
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

// Pos returns the position in the script of the call that runs the host
// function, for a host that keeps a value and reports a problem with it
// later (a function reference checked when it is first called). It is the
// zero Position when no script frame made the call (a host function called
// by the host).
func (c *Call) Pos() token.Position {
	if c.vm == nil || len(c.vm.frames) == 0 {
		return token.Position{}
	}
	fr := c.vm.frames[len(c.vm.frames)-1]
	return fr.fn.proto.position(fr.pc - 1)
}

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
