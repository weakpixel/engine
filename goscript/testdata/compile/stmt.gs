package t

// Statements: assignment forms, loops, labels, switch.
func assign(a, b) {
	a, b = b, a
	a += b
	b++
	x := a * b
	var y, z = 1, 2
	_ = y
	return x + z
}

func loops(n) {
	s := 0
	for i := 0; i < n; i++ {
		if i%2 == 0 {
			continue
		}
		s += i
	}
	for i := range n {
		s -= i
	}
outer:
	for {
		for range 3 {
			break outer
		}
	}
	return s
}

func choose(x) {
	switch x {
	case 1, 2:
		return "low"
	case 3:
		return "three"
	default:
		return "other"
	}
}
