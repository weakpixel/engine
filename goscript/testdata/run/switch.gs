package t

// switch: tags, lists, a default anywhere, tagless conditions, break.
func kind(n) {
	switch {
	case n < 0:
		return "negative"
	case n == 0:
		return "zero"
	case n < 10:
		return "small"
	}
	return "large"
}

func main() {
	for i := range 6 {
		switch i {
		default:
			print(i, "other")
		case 0:
			print(i, "zero")
		case 1, 3:
			print(i, "odd")
			if i == 3 {
				break
			}
			print("after break")
		}
	}
	print(kind(-5), kind(0), kind(7), kind(70))
	switch x := 2; {
	case x > 1:
		print("init and tagless")
	}
}

// Output:
// 0 zero
// 1 odd
// after break
// 2 other
// 3 odd
// 4 other
// 5 other
// negative zero small large
// init and tagless
