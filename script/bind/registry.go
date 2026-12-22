package bind

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/weakpixel/engine/goscript"
)

// Func is a Go function exported to scripts: its script name and the glue
// that `wpix gen` wrote for it.
type Func struct {
	// Name is the script name, "ns.Name" ("sound.Play").
	Name string
	// Fn is the glue: it converts the arguments, calls the Go function
	// and returns its results.
	Fn func(c *goscript.Call) error
	// Keys are the arguments of an asset handle type. A script may pass
	// a key there; the runtime loads the constant keys a script passes
	// before the script first runs.
	Keys []Key
	// Structs are the Go struct types of the arguments and results passed
	// by value, which the runtime makes script types for.
	Structs []reflect.Type
	// Params and Results are the script types of the arguments (without
	// an injected *game.Context) and results, for the compiler's checks.
	// With Variadic, the last of Params is the type of every extra
	// argument.
	Params, Results []Type
	Variadic        bool
	// Doc is the first paragraph of the Go function's doc comment, with
	// the script name in place of the Go name, for tools such as an
	// editor's completion (see script.Symbols). It changes nothing at run
	// time.
	Doc string
}

// Type is the script type of an exported function's argument or result.
// The zero Type is any.
type Type struct {
	Kind TypeKind
	// Struct is the Go type of a struct passed by value (Kind StructKind).
	Struct reflect.Type
}

// TypeKind says which script type a [Type] is.
type TypeKind uint8

// The kinds of Type.
const (
	AnyKind TypeKind = iota
	BoolKind
	IntKind
	FloatKind
	StringKind
	Vec2Kind
	ColorKind
	EntityKind
	StructKind
)

// The Types of the exported functions' arguments and results: an asset
// handle argument, which also takes a key, and the components of a final
// ...any are Any.
var (
	Any    = Type{}
	Bool   = Type{Kind: BoolKind}
	Int    = Type{Kind: IntKind}
	Float  = Type{Kind: FloatKind}
	String = Type{Kind: StringKind}
	Vec2   = Type{Kind: Vec2Kind}
	Color  = Type{Kind: ColorKind}
	Entity = Type{Kind: EntityKind}
)

// StructOf returns the Type of struct T passed by value.
func StructOf[T any]() Type { return Type{Kind: StructKind, Struct: reflect.TypeFor[T]()} }

// Key is an argument of an asset handle type.
type Key struct {
	// Arg is the argument's index, from 0.
	Arg int
	// Handle is the handle type, such as gfx.SoundHandle.
	Handle reflect.Type
}

// KeyOf returns the Key of argument arg of handle type H.
func KeyOf[H any](arg int) Key { return Key{Arg: arg, Handle: reflect.TypeFor[H]()} }

var registry = struct {
	sync.Mutex
	funcs map[string]Func
}{funcs: map[string]Func{}}

// Register adds exported functions to the process-wide registry. The glue
// of a package calls it from init; script.Install reads the registry, so
// functions registered after an Install are not in that runtime.
//
// Panics with "bind: <name> registered twice" for a name that is already
// registered, and with "bind: function name <name> is not ns.Name" for a
// name that is not two identifiers joined by a dot.
func Register(funcs ...Func) {
	registry.Lock()
	defer registry.Unlock()
	for _, f := range funcs {
		if ns, member, ok := strings.Cut(f.Name, "."); !ok || !isIdent(ns) || !isIdent(member) {
			panic(fmt.Sprintf("bind: function name %q is not ns.Name", f.Name))
		}
		if _, dup := registry.funcs[f.Name]; dup {
			panic("bind: " + f.Name + " registered twice")
		}
		registry.funcs[f.Name] = f
	}
}

// Funcs returns the registered functions sorted by name.
func Funcs() []Func {
	registry.Lock()
	defer registry.Unlock()
	out := make([]Func, 0, len(registry.funcs))
	for _, f := range registry.funcs {
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, b Func) int { return strings.Compare(a.Name, b.Name) })
	return out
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
