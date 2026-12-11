package t

// Closures capture variables by reference; loop variables are per
// iteration (Go 1.22); closures nest.
func counter() {
	n := 0
	return func() {
		n++
		return n
	}
}

func adder(base) {
	return func(x) { return base + x }
}

func main() {
	c1, c2 := counter(), counter()
	c1()
	c1()
	print(c1(), c2())
	add5 := adder(5)
	print(add5(1), adder(10)(2))

	var fns list
	for i := 0; i < 3; i++ {
		fns = append(fns, func() { return i })
	}
	for _, v := range (list{"a", "b"}) {
		fns = append(fns, func() { return v })
	}
	for _, f := range fns {
		print(f())
	}

	x := 1
	inc := func() { x++ }
	inc()
	inc()
	print(x)

	outer := func(a) {
		return func(b) {
			return func(c) { return a + b + c + x }
		}
	}
	print(outer(1)(2)(3))

	var fib func(n int) int
	fib = func(n) {
		if n < 2 {
			return n
		}
		return fib(n-1) + fib(n-2)
	}
	print(fib(15))
}

// Output:
// 3 1
// 6 12
// 0
// 1
// 2
// a
// b
// 3
// 9
// 610
