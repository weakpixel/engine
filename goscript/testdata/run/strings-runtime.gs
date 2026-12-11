package t

// Strings at run time: concatenation, indexing, slicing, range over
// runes, string(x).
func main() {
	a, b := "hello", "world"
	s := a + ", " + b
	print(s, len(s))
	print(s[0], s[len(s)-1], s[7:], s[:5], s[2:4])
	for i, r := range "aé!" {
		print(i, r)
	}
	n := 42
	print("n=" + string(n), string(2.5), string(true), string(list{1, "a"}))
	words := ""
	for i := range 3 {
		words += string(i)
	}
	print(words, words < "02", "abc" > "abd")
}

// Output:
// hello, world 12
// 104 100 world hello ll
// 0 97
// 1 233
// 3 33
// n=42 2.5 true [1 a]
// 012 true false
