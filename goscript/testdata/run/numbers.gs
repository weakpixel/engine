package t

// Integer and float rules: int is int64, float is float64, / on two ints
// truncates, mixing promotes to float, overflow wraps.
func main() {
	a, b := 7, 2
	print(a/b, a%b, -a/b, -a%b)
	print(float(a)/float(b), a/2.0)
	x, y := 0.1, 0.2
	print(x + y)
	big := 9223372036854775807
	print(big+1, -big-1, -big-1-1)
	print(int(-2.7), int(2.7), float(3))
	print(1e3, 1.5e-3, 0x1F, 0o17, 0b101, 1_000_000)
	var f float
	f += 1
	print(f, f/3)
	print(min(3, 1, 2), max(1.5, 2), abs(-4))
}

// Output:
// 3 1 -3 -1
// 3.5 3.5
// 0.30000000000000004
// -9223372036854775808 -9223372036854775808 9223372036854775807
// -2 2 3
// 1000 0.0015 31 15 5 1000000
// 1 0.3333333333333333
// 1 2 4
