package t

// Constant folding, RK operands, fast paths and short circuits.
const scale = 2.5

func arith(a, b) {
	return a + b*2, a / scale, -a, ^b, a &^ 3
}

func folded() {
	return 1 << 10, scale * 4, "x" + "y", !true
}

func compare(a, b) {
	return a < b, a > b, a >= 1, a == nil, a != "s"
}

func logic(a, b) {
	return a && b || !a
}

func callNested(a) {
	return max(a, min(a, 3), abs(a))
}
