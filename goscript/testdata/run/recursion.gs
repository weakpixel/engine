package t

// Recursion, mutual recursion and multiple results.
func fib(n) {
	if n < 2 {
		return n
	}
	return fib(n-1) + fib(n-2)
}

func even(n) {
	if n == 0 {
		return true
	}
	return odd(n - 1)
}

func odd(n) {
	if n == 0 {
		return false
	}
	return even(n - 1)
}

func divmod(a, b) { return a / b, a % b }

func swap(a, b) { return b, a }

func main() {
	print(fib(20))
	print(even(10), odd(7), even(3))
	q, r := divmod(17, 5)
	print(q, r)
	print(divmod(swap(5, 17)))
	x, y := swap(swap(1, 2))
	print(x, y)
}

// Output:
// 6765
// true true false
// 3 2
// 3 2
// 1 2
