package t

// Dicts: literals, get and set, comma-ok, delete, insertion order, keys.
func main() {
	d := dict{"b": 2, "a": 1}
	d["c"] = 3
	print(d, len(d), d["a"], d["missing"])
	v, ok := d["b"]
	w, found := d["zz"]
	print(v, ok, w, found)
	delete(d, "b")
	delete(d, "nope")
	print(d, len(d))
	d["b"] = 20
	for k, v := range d {
		print(k, v)
	}
	keys := dict{1: "int", 2.0: "float two", true: "bool"}
	print(keys[1], keys[1.0], keys[2], keys[true])
	var none dict
	x, ok := none["k"]
	print(len(none), x, ok)
	counts := dict{}
	for _, word := range (list{"a", "b", "a", "c", "a"}) {
		n, seen := counts[word]
		if !seen {
			n = 0
		}
		counts[word] = n + 1
	}
	print(counts)
	big := dict{}
	for i := range 100 {
		big[i] = i
	}
	for i := range 90 {
		delete(big, i)
	}
	big["new"] = true
	print(len(big), big[95], big["new"])
}

// Output:
// map[b:2 a:1 c:3] 3 1 nil
// 2 true nil false
// map[a:1 c:3] 2
// a 1
// c 3
// b 20
// int int float two bool
// 0 nil false
// map[a:3 b:1 c:1]
// 11 95 true
