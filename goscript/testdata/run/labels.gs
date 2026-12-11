package t

// Labeled break and continue across nested loops and switches.
func main() {
	count := 0
outer:
	for i := range 5 {
		for j := range 5 {
			if j > i {
				continue outer
			}
			if i == 4 {
				break outer
			}
			count++
		}
	}
	print(count)

loop:
	for i := 0; ; i++ {
		switch {
		case i == 3:
			break loop
		case i%2 == 0:
			continue loop
		}
		print("odd", i)
	}
}

// Output:
// 10
// odd 1
