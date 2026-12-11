package t

// Shifts and bit operations behave like Go's on int64.
func main() {
	one, n := 1, -8
	print(one<<3, one<<62, one<<63, one<<64)
	print(n>>1, n>>63, n>>64, 255>>4)
	print(12&10, 12|10, 12^10, 12&^10, ^0)
	s := 2
	s <<= 4
	s >>= 1
	s ^= 1
	print(s)
}

// Output:
// 8 4611686018427387904 -9223372036854775808 0
// -4 -1 -1 15
// 8 14 6 4 -1
// 17
