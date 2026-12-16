package goscript

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestEnvGrows(t *testing.T) {
	env := NewEnv()
	src := script("t.gs", "func f() { return late.Answer() }")
	if _, err := Compile("t.gs", src, env); err == nil || !strings.Contains(err.Error(), "undefined: late") {
		t.Fatalf("before: error = %v, want one about late", err)
	}
	env.Func("late.Answer", func(c *Call) error { c.Return(Int(42)); return nil })
	prog, err := Compile("t.gs", src, env)
	if err != nil {
		t.Fatalf("after: %v", err)
	}
	m, err := New(Options{}).Load(prog)
	if err != nil {
		t.Fatal(err)
	}
	res, err := call(t, m, "f")
	if err != nil || formatValues(res) != "42" {
		t.Fatalf("f = %v, %v; want 42", res, err)
	}
}

// TestEnvConcurrentCompiles adds names while other goroutines compile
// against the env; run with -race.
func TestEnvConcurrentCompiles(t *testing.T) {
	env := NewEnv()
	env.Func("base.F", func(c *Call) error { return nil })
	const added = 200
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range added {
			env.Func(fmt.Sprintf("grown.F%d", i), func(c *Call) error { return nil })
			env.Type(&Type{Name: fmt.Sprintf("grown.T%d", i)})
			env.Global(fmt.Sprintf("grown.G%d", i), Int(int64(i)))
		}
	})
	for range 4 {
		wg.Go(func() {
			for i := range added {
				src := fmt.Sprintf("func f() { base.F(); return grown.F%d, grown.G%d }", i, i)
				_, err := Compile("t.gs", script("t.gs", src), env)
				// A name not added yet is an error about it; base.F, there
				// from the start, always resolves.
				if err != nil && strings.Contains(err.Error(), "base") {
					t.Errorf("compile %d: %v", i, err)
				}
			}
		})
	}
	wg.Wait()
}

func TestEnvAddField(t *testing.T) {
	env := NewEnv()
	typ := &Type{Name: "Box", Fields: map[string]Field{}}
	env.Type(typ)
	env.TypedFunc("box", Signature{Results: []ValueType{HostValueType(typ)}}, func(c *Call) error { c.Return(HostValue(typ, &struct{}{})); return nil })
	if _, err := Compile("a.gs", []byte("package system\nfunc F() { _ = box().Size }"), env); err == nil {
		t.Fatal("Size compiled before it was added")
	}
	env.AddField(typ, "Size", Field{Get: func(*VM, Value) (Value, error) { return Int(7), nil }})
	env.AddField(typ, "g.Extra", Field{Get: func(*VM, Value) (Value, error) { return Int(8), nil }})
	prog, err := Compile("b.gs", []byte("package system\nfunc F() any { return box().Size + box().g.Extra }"), env)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	m, err := New(Options{}).Load(prog)
	if err != nil {
		t.Fatal(err)
	}
	var res [1]Value
	if _, err := m.Func("F").Call(nil, res[:]); err != nil || res[0] != Int(15) {
		t.Fatalf("F() = %v, %v; want 15", res[0], err)
	}
	if _, err := Compile("c.gs", []byte("package system\ntype S struct{ g any }"), env); err == nil || !strings.Contains(err.Error(), "reserved group") {
		t.Errorf("a struct field named like the new group: %v", err)
	}
	mustPanic(t, "already has a field Size", func() { env.AddField(typ, "Size", Field{}) })
}
