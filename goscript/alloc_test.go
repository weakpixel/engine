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

func assert(a) {
	n := a.(int)
	s, ok := a.(string)
	_ = s
	return n, ok
}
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
		{"type assertions", "assert", []Value{Int(3)}},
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
	if len(vm.frames) != 0 {
		t.Fatalf("frames left behind: %d", len(vm.frames))
	}
}

// The M2 hot paths: objects made once (in globals) and then used every
// call. Making a list, dict, struct or closure allocates; using one does
// not.
const objectAllocSrc = `
type P struct { X, Y int }

func (p *P) Move(dx, dy) { p.X += dx; p.Y += dy }

func (p P) Sum() { return p.X + p.Y }

var pt = &P{X: 1, Y: 2}
var nums = list{1, 2, 3, 4}
var table = dict{"a": 1, "b": 2}
var adder = makeAdder(3)
var v = vec(1, 2)
var ctr = host.NewCounter()

func makeAdder(n) { return func(x) { return x + n } }

func fields() {
	pt.X = pt.Y + 1
	pt.Move(1, -1)
	return pt.Sum()
}

func listIndex() {
	s := 0
	for i := range len(nums) {
		nums[i] = nums[i] + 1
		s += nums[i]
	}
	for _, x := range nums {
		s += x
	}
	return s
}

func dictGet() {
	table["a"] = table["b"] + 1
	n, ok := table["a"]
	for k, x := range table {
		_ = k
		n += x
	}
	return n, ok
}

func closure(x) { return adder(x) }

func hostRange() {
	n := 0
	for i, s := range theBag {
		n += i + len(s)
	}
	return n
}

var e7 = ent(7)

func init() { e7.comp.Box = comp.Box{W: 1} }

func groupField() {
	e7.comp.Box.W += 1
	return e7.comp.Box.W, comp.Box == comp.Box
}

func hostCalls() {
	ctr.Inc()
	w := v + v*2 - v
	w.X = w.Len()
	return host.Sum(1, 2, 3), w.Y, ctr.N
}
`

func TestAllocsZeroObjects(t *testing.T) {
	m := load(t, objectAllocSrc, nil)
	results := make([]Value, 4)
	tests := []struct {
		name string
		fn   string
		args []Value
	}{
		{"struct fields and methods", "fields", nil},
		{"list index and range", "listIndex", nil},
		{"dict get, set and range", "dictGet", nil},
		{"closure call", "closure", []Value{Int(4)}},
		{"host calls, fields and operators", "hostCalls", nil},
		{"range over a host value", "hostRange", nil},
		{"group field and type value", "groupField", nil},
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
