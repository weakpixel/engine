package goscript

// maxDeepEqual bounds how deep DeepEqual looks, so values that contain
// themselves end. Two values that are equal down to it count as equal.
const maxDeepEqual = 100

// DeepEqual reports whether a and b have the same content: like [Equal],
// but two lists are equal when their items are, two dicts when they have the
// same keys with equal values in any order, and two script structs when they
// have the same type and equal fields.
func DeepEqual(a, b Value) bool { return deepEqual(a, b, 0) }

func deepEqual(a, b Value, depth int) bool {
	if depth > maxDeepEqual || Equal(a, b) {
		return true
	}
	if a.kind() != b.kind() {
		return false
	}
	switch a.kind() {
	case KindList:
		x, y := a.list().items, b.list().items
		return deepEqualAll(x, y, depth)
	case KindStruct:
		x, y := a.strct(), b.strct()
		return x.typ == y.typ && deepEqualAll(x.fields, y.fields, depth)
	case KindDict:
		x, y := a.dict(), b.dict()
		if x.Len() != y.Len() {
			return false
		}
		for k, v := range x.All() {
			w, ok := y.Get(k)
			if !ok || !deepEqual(v, w, depth+1) {
				return false
			}
		}
		return true
	}
	return false
}

// deepEqualAll compares two value lists item by item.
func deepEqualAll(x, y []Value, depth int) bool {
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		if !deepEqual(x[i], y[i], depth+1) {
			return false
		}
	}
	return true
}
