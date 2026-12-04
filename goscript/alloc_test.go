package goscript

import "testing"

// The core promise: once the VM has warmed up (its register file and frame
// stack grown to the deepest call), calling script functions and running
// their arithmetic, loops and recursion allocates nothing.

const allocSrc = `
func arith(a, b) { return a*b + a/2 - b%3, float(a) * 0.5 }

func loop(n) {
	s := 0
	for i := 0; i < n; i++ {
		if i%3 == 0 {
			s += i
		} else {
			s -= 1
		}
	}
	for i := range n {
		s ^= i
	}
	return s
}

func fib(n) {
	if n < 2 {
		return n
	}
	return fib(n-1) + fib(n-2)
}

func chain(n) {
	if n == 0 {
		return 0
	}
	return chain(n-1) + 1
}

func pair(a) { return a, a + 1 }

func spread(a) { return max(pair(a)) }
`

func TestAllocsZero(t *testing.T) {
	m := load(t, allocSrc, nil)
	results := make([]Value, 4)
	tests := []struct {
		name string
		fn   string
		args []Value
	}{
		{"arithmetic", "arith", []Value{Int(7), Int(5)}},
		{"loop 1e4", "loop", []Value{Int(10_000)}},
		{"fib(15)", "fib", []Value{Int(15)}},
		{"chain 50 deep", "chain", []Value{Int(50)}},
		{"spread results", "spread", []Value{Int(3)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := m.Func(tt.fn)
			if _, err := f.Call(tt.args, results); err != nil { // warm up
				t.Fatal(err)
			}
			allocs := testing.AllocsPerRun(100, func() {
				if _, err := f.Call(tt.args, results); err != nil {
					t.Fatal(err)
				}
			})
			if allocs != 0 {
				t.Fatalf("%v allocs per call, want 0", allocs)
			}
		})
	}
}

func TestRegisterFileSteadyState(t *testing.T) {
	m := load(t, allocSrc, nil)
	vm := m.vm
	chain := m.Func("chain")
	results := make([]Value, 1)
	if _, err := chain.Call([]Value{Int(200)}, results); err != nil {
		t.Fatal(err)
	}
	regs, frames := len(vm.regs), cap(vm.frames)
	for range 50 {
		for _, n := range []int64{0, 50, 200} {
			if _, err := chain.Call([]Value{Int(n)}, results); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(vm.regs) != regs || cap(vm.frames) != frames {
		t.Fatalf("grew in steady state: regs %d -> %d, frames %d -> %d", regs, len(vm.regs), frames, cap(vm.frames))
	}
	if len(vm.frames) != 0 || vm.running {
		t.Fatalf("frames left behind: %d, running %v", len(vm.frames), vm.running)
	}
}
