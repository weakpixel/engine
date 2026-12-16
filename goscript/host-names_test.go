package goscript

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// The test types of the engine-shaped host features: dotted type and field
// names (an entity with components), host literals, types as values, host
// iteration and host globals.

// box is a heap host type in namespace comp: comp.Box{W: 2}.
type box struct{ w, h int64 }

var boxType = &Type{Name: "comp.Box"}

// entType is an inline entity whose dotted field comp.Box reads a box from
// a table by the entity's id, as an engine reads a component.
var entType = &Type{Name: "Ent", Inline: true}

// bagType is a heap host type ranged over as id/name pairs.
var bagType = &Type{Name: "Bag"}

type bag struct{ names []string }

var boxes = map[uint64]*box{}

func boxField(get func(b *box) int64, set func(b *box, n int64)) Field {
	return Field{
		Get: func(_ *VM, v Value) (Value, error) {
			b, _ := HostPointer[box](boxType, v)
			return Int(get(b)), nil
		},
		Set: func(_ *VM, v, x Value) (Value, error) {
			n, ok := x.AsInt()
			if !ok {
				return v, errors.New("comp.Box fields need an int")
			}
			b, _ := HostPointer[box](boxType, v)
			set(b, n)
			return v, nil
		},
	}
}

func init() {
	boxType.Fields = map[string]Field{
		"W": boxField(func(b *box) int64 { return b.w }, func(b *box, n int64) { b.w = n }),
		"H": boxField(func(b *box) int64 { return b.h }, func(b *box, n int64) { b.h = n }),
	}
	boxType.New = func(c *Call) error {
		b := &box{}
		args := c.Args()
		for i := 0; i+1 < len(args); i += 2 {
			name, _ := c.String(i)
			n, err := c.Int(i + 1)
			if err != nil {
				return err
			}
			if name == "W" {
				b.w = n
			} else {
				b.h = n
			}
		}
		c.Return(HostValue(boxType, b))
		return nil
	}
	entType.Fields = map[string]Field{
		"comp.Box": {
			Get: func(_ *VM, v Value) (Value, error) {
				bits, _ := entType.Bits(v)
				return HostValue(boxType, boxes[bits]), nil
			},
			Set: func(_ *VM, v, x Value) (Value, error) {
				b, ok := HostPointer[box](boxType, x)
				if !ok {
					return v, errors.New("comp.Box needs a comp.Box")
				}
				bits, _ := entType.Bits(v)
				boxes[bits] = b
				return v, nil
			},
		},
		"Err": {Get: func(vm *VM, v Value) (Value, error) {
			return Value{}, fmt.Errorf("Err of %v on a VM with host %v", v, vm.Host())
		}},
		"ID": {Get: func(_ *VM, v Value) (Value, error) { bits, _ := entType.Bits(v); return Int(int64(bits)), nil }},
	}
	bagType.Range = func(_ *VM, v Value) (Value, error) { return Int(0), nil }
	bagType.Next = func(_ *VM, v Value, state *Value) (Value, Value, bool, error) {
		b, _ := HostPointer[bag](bagType, v)
		i := state.i()
		if int(i) >= len(b.names) {
			return Value{}, Value{}, false, nil
		}
		*state = Int(i + 1)
		return Int(i), String(b.names[i]), true, nil
	}
}

func addNameTestTypes(env *Env) {
	env.Type(boxType)
	env.Type(entType)
	env.Type(bagType)
	env.Global("theBag", HostValue(bagType, &bag{names: []string{"a", "b", "c"}}))
	env.TypedFunc("ent", Signature{Params: []ValueType{{Kind: KindInt}}, Results: []ValueType{HostValueType(entType)}}, func(c *Call) error {
		id, err := c.Int(0)
		if err != nil {
			return err
		}
		c.Return(entType.Make(uint64(id)))
		return nil
	})
	env.Func("host.TypeName", func(c *Call) error {
		t, ok := TypeOf(c.Arg(0))
		if !ok {
			return errors.New("host.TypeName needs a type")
		}
		c.Return(String(t.Name))
		return nil
	})
}

func TestHostNames(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"literal", "b := comp.Box{W: 2, H: 3}; return b.W, b.H", "2 3"},
		{"pointer literal", "b := &comp.Box{H: 4}; return b.W, b.H", "0 4"},
		{"group field", "e := ent(1); e.comp.Box = comp.Box{W: 5}; return e.comp.Box.W, ent(1).comp.Box.W", "5 5"},
		{"group field write", "e := ent(2); e.comp.Box = comp.Box{}; e.comp.Box.H = 7; e.comp.Box.H++; return e.comp.Box.H", "8"},
		{"absent component", "return ent(99).comp.Box == nil", "true"},
		{"types as values", "return host.TypeName(comp.Box), host.TypeName(Vec), comp.Box == comp.Box, comp.Box == Vec", `"comp.Box" "Vec" true false`},
		{"print type", "return string(comp.Box)", `"comp.Box"`},
		{"range host", `s := ""; for i, n := range theBag { s += string(i) + n }; return s`, `"0a1b2c"`},
		{"range host break", "n := 0; for range theBag { n++; break }; return n", "1"},
		{"host global methods", "b := theBag; return b == theBag", "true"},
		{"annotation", "return area(comp.Box{W: 2, H: 5})", "10"},
		{"plain field", "return ent(4).ID", "4"},
	}
	extra := "\nfunc area(b *comp.Box) { return b.W * b.H }\n"
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := load(t, "func f() {\n"+tt.body+"\n}"+extra, nil)
			res, err := call(t, m, "f")
			if err != nil {
				t.Fatal(err)
			}
			if got := formatValues(res); got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestHostNameErrors(t *testing.T) {
	compile := []struct{ src, want string }{
		{"var comp = 1", "comp redeclares a host function, type, global or namespace"},
		{"type T struct { comp int }", "comp is a reserved group name"},
		{"func f() { return ent(1).comp }", "use of group comp without a member"},
		{"func f() { e := ent(1); e.comp = 1 }", "use of group comp without a member"},
		{"func f() { return ent(1).comp.Nope }", "Ent has no field comp.Nope"},
		{"func f() { return comp.Box{1} }", "a comp.Box literal needs field names"},
		{"func f() { return comp.Box{D: 1} }", "unknown field D in comp.Box"},
		{"func f() { return Vec{X: 1} }", "cannot make a Vec with a literal"},
		{"func f(b comp.Nope) {}", "unknown type comp.Nope"},
		{"func f() { return comp.Nope }", "undefined: comp.Nope"},
		{"var theBag = 1", "theBag redeclares a host function, type, global or namespace"},
		{"func Vec() {}", "Vec redeclares a host function, type, global or namespace"},
	}
	for _, tt := range compile {
		if got := compileErr(tt.src); !strings.Contains(got, tt.want) {
			t.Errorf("%s: error %q, want %q", tt.src, got, tt.want)
		}
	}
	runtime := []struct{ body, want string }{
		{"for range vec(1, 2) {}", "cannot range over Vec"},
		{`return comp.Box{W: "x"}`, "argument 2: want int, got string"},
		{`ent(1).comp.Box = 3`, "comp.Box needs a comp.Box"},
		{"ent(1).ID = 3", "field Ent.ID is read-only"},
		{"return ent(1).Err", "Err of Ent on a VM with host <nil>"},
	}
	for _, tt := range runtime {
		m := load(t, "func f() {\n"+tt.body+"\n}", nil)
		if _, err := call(t, m, "f"); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: error %v, want %q", tt.body, err, tt.want)
		}
	}
}

func TestEnvNamePanics(t *testing.T) {
	env := NewEnv()
	env.Func("ns.F", func(*Call) error { return nil })
	env.Global("g", Int(1))
	mustPanic(t, "host global g registered twice or collides", func() { env.Global("g", Int(2)) })
	mustPanic(t, "host global ns registered twice or collides", func() { env.Global("ns", Int(2)) })
	mustPanic(t, "is not an identifier or ns.Name", func() { env.Global("a..c", Int(2)) })
	env.Global("ns.Pi", Float(3.14))
	mustPanic(t, "host global ns.F registered twice or collides", func() { env.Global("ns.F", Int(2)) })
	mustPanic(t, "host global ns.Pi registered twice or collides", func() { env.Global("ns.Pi", Int(2)) })
	mustPanic(t, "host function ns.Pi collides with a host global", func() { env.Func("ns.Pi", nil) })
	mustPanic(t, "host function g.F collides with a namespace", func() { env.Func("g.F", nil) })
	mustPanic(t, `field name "a.b.c" of host type T2 is not an identifier or group.Name`, func() {
		env.Type(&Type{Name: "T2", Fields: map[string]Field{"a.b.c": {}}})
	})
	mustPanic(t, "is not an identifier or ns.Name", func() { env.Type(&Type{Name: "a.b."}) })
	mustPanic(t, "host type g.T collides with a namespace", func() { env.Type(&Type{Name: "g.T"}) })
	mustPanic(t, "host function ns.T collides with a host type", func() {
		env.Type(&Type{Name: "ns.T"})
		env.Func("ns.T", nil)
	})
}

func TestTypeRefExtra(t *testing.T) {
	b := &box{w: 3}
	v := boxType.Ref(unsafePointer(b), 0xDEADBEEF)
	p, extra, ok := boxType.Deref(v)
	if !ok || p != unsafePointer(b) || extra != 0xDEADBEEF {
		t.Fatalf("Deref = %v %x %v", p, extra, ok)
	}
	if hp, ok := HostPointer[box](boxType, v); !ok || hp != b {
		t.Fatal("HostPointer of a Ref")
	}
	if !Equal(v, HostValue(boxType, b)) {
		t.Fatal("extra bits count in ==")
	}
	if _, _, ok := boxType.Deref(Int(1)); ok {
		t.Fatal("Deref of an int")
	}
	if hostTypeOf(v) != boxType || formatValues([]Value{v}) != "comp.Box" {
		t.Fatalf("type %v, format %s", hostTypeOf(v).Name, formatValues([]Value{v}))
	}
}

func TestDottedGlobal(t *testing.T) {
	env := NewEnv()
	env.Global("consts.Pi", Float(3.5))
	env.Func("consts.Twice", func(c *Call) error {
		f, err := c.Float(0)
		c.Return(Float(2 * f))
		return err
	})
	prog, err := Compile("t.gs", script("t.gs", "func f() { return consts.Twice(consts.Pi) }"), env)
	if err != nil {
		t.Fatal(err)
	}
	m, err := New(Options{}).Load(prog)
	if err != nil {
		t.Fatal(err)
	}
	var res [1]Value
	if _, err := m.Func("f").Call(nil, res[:]); err != nil {
		t.Fatal(err)
	}
	if f, _ := res[0].Number(); f != 7 {
		t.Fatalf("got %v, want 7", res[0])
	}
	if _, err := Compile("t.gs", script("t.gs", "func f() { consts.Pi = 1 }"), env); err == nil {
		t.Fatal("assigning a dotted global compiled")
	}
}

// TestGroupNamedLocals checks that script names other than struct fields
// may equal a component group: x.g.N reads only the field name, so a local
// named like a group changes nothing.
func TestGroupNamedLocals(t *testing.T) {
	m := load(t, `
func f(comp) {
	g := func(comp) { return comp }
	for comp := range 2 { _ = comp }
	const k = 1
	comp += g(k)
	return comp + ent(1).comp.Box.W - ent(1).comp.Box.W
}`, nil)
	res, err := call(t, m, "f", Int(2))
	if err != nil {
		t.Fatal(err)
	}
	if got := formatValues(res); got != "3" {
		t.Fatalf("got %s, want 3", got)
	}
}

// TestNestedNamespaces checks host names with more than one dot: types,
// functions and globals in comp.gfx resolve as one constant, a script name
// shadows the outer namespace, and the namespaces themselves are no values.
func TestNestedNamespaces(t *testing.T) {
	env := NewEnv()
	env.Type(&Type{Name: "root.grp.T"})
	env.Global("root.grp.Pi", Float(3.5))
	env.Func("root.grp.Name", func(c *Call) error {
		typ, ok := TypeOf(c.Arg(0))
		if !ok {
			return errors.New("want a type")
		}
		c.Return(String(typ.Name))
		return nil
	})
	env.Func("root.F", func(c *Call) error { c.Return(Int(7)); return nil })
	prog, err := Compile("t.gs", script("t.gs", `func f() { return root.grp.Name(root.grp.T), root.grp.Pi, root.F() }`), env)
	if err != nil {
		t.Fatal(err)
	}
	m, err := New(Options{}).Load(prog)
	if err != nil {
		t.Fatal(err)
	}
	var res [3]Value
	if _, err := m.Func("f").Call(nil, res[:]); err != nil {
		t.Fatal(err)
	}
	if got := formatValues(res[:]); got != `"root.grp.T" 3.5 7` {
		t.Fatalf("got %s", got)
	}

	errs := []struct{ src, want string }{
		{"func f() { return root.grp }", "use of namespace root.grp without a member"},
		{"func f() { return root }", "use of namespace root without a member"},
		{"func f() { return root.grp.Nope }", "undefined: root.grp.Nope"},
		{"func f() { root.grp.Pi = 1 }", "cannot assign to root.grp.Pi"},
		{"func f() { root := 1; return root.grp.T }", "int has no field grp"},
		{"var root = 1", "root redeclares a host function, type, global or namespace"},
	}
	for _, tt := range errs {
		_, err := Compile("t.gs", script("t.gs", tt.src), env)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: error %v, want %q", tt.src, err, tt.want)
		}
	}

	mustPanic(t, "host function root.grp collides with a namespace", func() { env.Func("root.grp", nil) })
	mustPanic(t, "host type root.grp.T.U collides with a namespace", func() { env.Type(&Type{Name: "root.grp.T.U"}) })
	mustPanic(t, "host global root.F.X collides with a namespace", func() { env.Global("root.F.X", Int(1)) })
}
