package t

// Variadic functions collect extra arguments in a list; f(l...) spreads.
func sum(xs ...int) {
	s := 0
	for _, x := range xs {
		s += x
	}
	return s
}

func describe(name string, rest ...any) {
	return name + ":" + string(len(rest)) + ":" + string(rest)
}

func main() {
	print(sum(), sum(1), sum(1, 2, 3))
	nums := list{4, 5, 6}
	print(sum(nums...))
	print(describe("a"), describe("b", 1, "x"))
	print(max(nums...), host.Sum(nums...))
	f := sum
	print(f(10, 20))
}

// Output:
// 0 1 6
// 15
// a:0:nil b:2:[1 x]
// 6 15
// 30
