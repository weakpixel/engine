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
	if _, err := Compile("t.gs", src, env); err == nil || !strings.Contains(err.Error(), "Answer") {
		t.Fatalf("before: error = %v, want one about Answer", err)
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
