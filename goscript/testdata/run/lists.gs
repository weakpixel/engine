package t

// Lists are references: literals, index, append, slices (copies), range.
func fill(l, n) {
	for i := range n {
		l = append(l, i*i)
	}
	return l
}

func main() {
	l := list{1, "two", 3.5}
	print(l, len(l), l[1])
	l[0] = 10
	l = append(l, true, nil)
	print(l, len(l))
	alias := l
	alias[0] = "shared"
	print(l[0])
	sq := fill(nil, 5)
	print(sq)
	part := sq[1:3]
	part[0] = -1
	print(part, sq, sq[:2], sq[3:])
	sum := 0
	for i, v := range sq {
		sum += i * v
	}
	print(sum)
	var empty list
	print(len(empty), empty == nil)
	for range empty {
		print("never")
	}
	more := list{}
	more = append(more, sq...)
	print(len(more))
	nested := list{list{1, 2}, list{3}}
	print(nested[0][1], len(nested[1]))
}

// Output:
// [1 two 3.5] 3 two
// [10 two 3.5 true nil] 5
// shared
// [0 1 4 9 16]
// [-1 4] [0 1 4 9 16] [0 1] [9 16]
// 100
// 0 true
// 5
// 2 1
