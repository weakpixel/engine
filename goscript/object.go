package goscript

import (
	"iter"
	"math"
	"strconv"
	"strings"
	"unsafe"
)

// List is a script list: an ordered, growable sequence of values. Scripts
// write list{1, 2} and share lists by reference. A host may create lists,
// read them and change them, from the goroutine that runs the VM.
type List struct {
	items []Value
}

// NewList returns a list holding a copy of items.
func NewList(items ...Value) *List {
	return &List{items: append([]Value(nil), items...)}
}

// Len returns the number of items.
func (l *List) Len() int { return len(l.items) }

// At returns item i. It panics when i is out of range.
func (l *List) At(i int) Value { return l.items[i] }

// Set replaces item i. It panics when i is out of range.
func (l *List) Set(i int, v Value) { l.items[i] = v }

// Append adds items at the end; it allocates only when the list grows past
// its capacity.
func (l *List) Append(items ...Value) { l.items = append(l.items, items...) }

// All iterates over the items with their indexes.
func (l *List) All() iter.Seq2[int, Value] {
	return func(yield func(int, Value) bool) {
		for i, v := range l.items {
			if !yield(i, v) {
				return
			}
		}
	}
}

// Value returns l as a Value. A nil l gives nil.
func (l *List) Value() Value {
	if l == nil {
		return Value{}
	}
	return heapValue(unsafe.Pointer(l), KindList)
}

// AsList returns v's list and true, or nil and false when v is not a list.
func (v Value) AsList() (*List, bool) {
	if v.kind() != KindList {
		return nil, false
	}
	return (*List)(v.p), true
}

// Dict is a script dict: keys to values, iterated in insertion order so
// that scripts and replays are deterministic. Scripts write dict{"k": v}
// and share dicts by reference.
//
// Keys are bools, ints, floats, strings, inline host values and heap
// objects (by identity). A float key with an integral value is the same
// key as that int, matching 1 == 1.0.
type Dict struct {
	keys  []Value // insertion order; deleted entries hold tombstone
	vals  []Value
	index map[dictKey]int32
	dead  int // tombstones in keys
	// epoch changes when the dict compacts its tombstones, which moves
	// entries: a range loop that sees it change stops with an error.
	epoch uint32
}

// dictKey is the comparable form of a key. Strings use s and compare by
// content; every other key is its two words.
type dictKey struct {
	p unsafe.Pointer
	u uint64
	s string
}

// tombstone marks a deleted entry in Dict.keys.
var tombstone = Value{p: unsafe.Pointer(&scalarTags[kindCell]), u: math.MaxUint64}

// NewDict returns an empty dict.
func NewDict() *Dict { return &Dict{index: map[dictKey]int32{}} }

// keyOf converts v to a dictKey, or returns a message when v cannot be a
// key.
func keyOf(v Value) (dictKey, string) {
	switch v.kind() {
	case KindNil:
		return dictKey{}, "nil dict key"
	case KindString:
		return dictKey{s: v.str(), u: 1}, ""
	case KindFloat:
		f := v.f()
		if math.IsNaN(f) {
			return dictKey{}, "NaN dict key"
		}
		if i := int64(f); float64(i) == f && f >= -(1<<63) && f < 1<<63 {
			v = Int(i) // the same key as the equal int
		} else if f == 0 {
			v = Float(0) // -0 and +0 are one key, as 0 == -0
		}
	case kindCell:
		return dictKey{}, "invalid dict key"
	}
	return dictKey{p: v.p, u: v.u}, ""
}

// Len returns the number of entries.
func (d *Dict) Len() int { return len(d.index) }

// Get returns the value for key and whether the key is present. A key that
// cannot be a dict key is reported as absent.
func (d *Dict) Get(key Value) (Value, bool) {
	k, msg := keyOf(key)
	if msg != "" {
		return Value{}, false
	}
	if i, ok := d.index[k]; ok {
		return d.vals[i], true
	}
	return Value{}, false
}

// Set stores value under key. It returns false, storing nothing, when key
// cannot be a dict key (nil, NaN). Adding a key may allocate.
func (d *Dict) Set(key, value Value) bool { return d.set(key, value) == "" }

func (d *Dict) set(key, value Value) string {
	k, msg := keyOf(key)
	if msg != "" {
		return msg
	}
	if i, ok := d.index[k]; ok {
		d.vals[i] = value
		return ""
	}
	if d.dead > 8 && d.dead >= len(d.index) {
		d.compact()
	}
	d.index[k] = int32(len(d.keys))
	d.keys = append(d.keys, key)
	d.vals = append(d.vals, value)
	return ""
}

// Delete removes key; a missing key is no error, as in Go.
func (d *Dict) Delete(key Value) {
	k, msg := keyOf(key)
	if msg != "" {
		return
	}
	i, ok := d.index[k]
	if !ok {
		return
	}
	delete(d.index, k)
	d.keys[i], d.vals[i] = tombstone, Value{}
	d.dead++
}

// compact drops the tombstones, keeping the order.
func (d *Dict) compact() {
	n := 0
	for i, k := range d.keys {
		if k == tombstone {
			continue
		}
		d.keys[n], d.vals[n] = k, d.vals[i]
		key, _ := keyOf(k)
		d.index[key] = int32(n)
		n++
	}
	clear(d.keys[n:])
	clear(d.vals[n:])
	d.keys, d.vals = d.keys[:n], d.vals[:n]
	d.dead = 0
	d.epoch++
}

// All iterates over the entries in insertion order.
func (d *Dict) All() iter.Seq2[Value, Value] {
	return func(yield func(Value, Value) bool) {
		for i := 0; i < len(d.keys); i++ {
			if d.keys[i] == tombstone {
				continue
			}
			if !yield(d.keys[i], d.vals[i]) {
				return
			}
		}
	}
}

// Value returns d as a Value. A nil d gives nil.
func (d *Dict) Value() Value {
	if d == nil {
		return Value{}
	}
	return heapValue(unsafe.Pointer(d), KindDict)
}

// AsDict returns v's dict and true, or nil and false when v is not a dict.
func (v Value) AsDict() (*Dict, bool) {
	if v.kind() != KindDict {
		return nil, false
	}
	return (*Dict)(v.p), true
}

// cell is the box of a captured local: the local's register and every
// closure that captures it point at the same cell.
type cell struct{ v Value }

func cellValue(c *cell) Value { return heapValue(unsafe.Pointer(c), kindCell) }
func (v Value) cell() *cell   { return (*cell)(v.p) }
func (v Value) list() *List   { return (*List)(v.p) }
func (v Value) dict() *Dict   { return (*Dict)(v.p) }

// formatValue writes v for print and String. depth stops cycles (a list
// that holds itself) from recursing forever.
func formatValue(b *strings.Builder, v Value, depth int) {
	if depth > 8 {
		b.WriteString("...")
		return
	}
	switch v.kind() {
	case KindList:
		b.WriteByte('[')
		for i, x := range v.list().items {
			if i > 0 {
				b.WriteByte(' ')
			}
			formatValue(b, x, depth+1)
		}
		b.WriteByte(']')
	case KindDict:
		b.WriteString("map[")
		first := true
		for k, x := range v.dict().All() {
			if !first {
				b.WriteByte(' ')
			}
			first = false
			formatValue(b, k, depth+1)
			b.WriteByte(':')
			formatValue(b, x, depth+1)
		}
		b.WriteByte(']')
	case KindStruct:
		s := v.strct()
		b.WriteString(s.typ.name)
		b.WriteByte('{')
		for i, f := range s.typ.fields {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(f.name)
			b.WriteString(": ")
			formatValue(b, s.fields[i], depth+1)
		}
		b.WriteByte('}')
	case KindHost:
		t := hostTypeOf(v)
		if t.String != nil {
			b.WriteString(t.String(v))
		} else {
			b.WriteString(t.Name)
		}
	case kindCell:
		b.WriteString("cell")
	default:
		b.WriteString(v.scalarString())
	}
}

// quoteIfString formats strings quoted (for messages about keys).
func quoteIfString(v Value) string {
	if v.kind() == KindString {
		return strconv.Quote(v.str())
	}
	return v.String()
}
