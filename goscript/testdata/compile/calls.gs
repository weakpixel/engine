package t

// Calls: fixed and spread arguments, multiple results, globals and init.
var total = sum(4)
var counter int

func sum(n) {
	s := 0
	for i := range n {
		s += i
	}
	return s
}

func pair() { return 1, 2 }

func spread() {
	return max(pair())
}

func forward() {
	return pair()
}

func init() {
	a, b := pair()
	counter += a + b
	print(counter, total)
}
