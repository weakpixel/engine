package t

// Constant strings: concatenation folds, comparison, len.
const greeting = "hello, " + "world"

func main() {
	s := greeting
	print(s, len(s))
	print(s == "hello, world", s < "hi", "b" > "a")
	empty := ""
	print(len(empty), empty == "")
}

// Output:
// hello, world 12
// true true true
// 0 true
