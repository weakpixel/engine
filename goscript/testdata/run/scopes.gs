package t

// Block scopes, shadowing, := with existing names, consts and iota.
const (
	red = iota
	green
	blue
)

const (
	kb = 1 << (10 * (iota + 1))
	mb
)

var x = "global"

func main() {
	print(x)
	x := 1
	{
		x := x + 1
		print("inner", x)
	}
	print("outer", x)
	x, y := 5, 6
	print(x, y)
	if x := "if"; x != "" {
		print(x)
	}
	print(red, green, blue, kb, mb)
	const local = blue * 10
	print(local)
}

// Output:
// global
// inner 2
// outer 1
// 5 6
// if
// 0 1 2 1024 1048576
// 20
