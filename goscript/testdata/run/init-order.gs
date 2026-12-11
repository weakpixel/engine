package t

// Top-level vars initialize after the vars they use, directly or through
// functions, else in declaration order; then init funcs run in order.
var a = b + c
var b = f()
var c = 2
var d = 10

var log = ""

func f() { return d * 2 }

func init() {
	print("first init", a, b, c, d)
}

func init() {
	d++
	print("second init", d)
}

func main() {
	print("main", d)
}

// Output:
// first init 22 20 2 10
// second init 11
// main 11
