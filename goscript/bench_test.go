package goscript

import "testing"

// Benchmarks of the VM next to the same functions in native Go: a
// recursive call-heavy one, a numeric loop and a branchy loop. The numbers
// are recorded in doc/design/goscript.md.

const benchSrc = `
func fib(n) {
	if n < 2 {
		return n
	}
	return fib(n-1) + fib(n-2)
}

func squares(n) {
	s := 0
	for i := range n {
		s += i * i
	}
	return s
}

func collatz(limit) {
	longest := 0
	for start := 1; start < limit; start++ {
		n, steps := start, 0
		for n != 1 {
			if n%2 == 0 {
				n /= 2
			} else {
				n = 3*n + 1
			}
			steps++
		}
		longest = max(longest, steps)
	}
	return longest
}
`

func nativeFib(n int64) int64 {
	if n < 2 {
		return n
	}
	return nativeFib(n-1) + nativeFib(n-2)
}

func nativeSquares(n int64) int64 {
	var s int64
	for i := range n {
		s += i * i
	}
	return s
}

func nativeCollatz(limit int64) int64 {
	var longest int64
	for start := int64(1); start < limit; start++ {
		n, steps := start, int64(0)
		for n != 1 {
			if n%2 == 0 {
				n /= 2
			} else {
				n = 3*n + 1
			}
			steps++
		}
		longest = max(longest, steps)
	}
	return longest
}

var benchSink int64

func benchScript(b *testing.B, fn string, arg int64, want int64) {
	prog, err := Compile("bench.gs", []byte(benchSrc))
	if err != nil {
		b.Fatal(err)
	}
	m, err := New(Options{}).Load(prog)
	if err != nil {
		b.Fatal(err)
	}
	f := m.Func(fn)
	args := []Value{Int(arg)}
	results := make([]Value, 1)
	for b.Loop() {
		if _, err := f.Call(args, results); err != nil {
			b.Fatal(err)
		}
	}
	if got, _ := results[0].AsInt(); got != want {
		b.Fatalf("%s(%d) = %d, want %d", fn, arg, got, want)
	}
}

func BenchmarkFib25(b *testing.B)   { benchScript(b, "fib", 25, nativeFib(25)) }
func BenchmarkSquares(b *testing.B) { benchScript(b, "squares", 1_000_000, nativeSquares(1_000_000)) }
func BenchmarkCollatz(b *testing.B) { benchScript(b, "collatz", 10_000, nativeCollatz(10_000)) }

func BenchmarkNativeFib25(b *testing.B) {
	for b.Loop() {
		benchSink = nativeFib(25)
	}
}

func BenchmarkNativeSquares(b *testing.B) {
	for b.Loop() {
		benchSink = nativeSquares(1_000_000)
	}
}

func BenchmarkNativeCollatz(b *testing.B) {
	for b.Loop() {
		benchSink = nativeCollatz(10_000)
	}
}
