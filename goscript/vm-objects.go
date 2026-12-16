package goscript

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// The slow paths of the object instructions: closures, ranges, indexing,
// fields and methods. Like vm-ops.go they return a message instead of an
// error, and the dispatch loop adds the position.

// newClosure creates a closure of child, binding its upvalues from the
// creating frame: a captured local's cell, or the creator's own upvalue.
func newClosure(creator *Func, regs []Value, child *proto) Value {
	f := &Func{proto: child, mod: creator.mod}
	if len(child.upvals) > 0 {
		f.upvals = make([]*cell, len(child.upvals))
		for i, d := range child.upvals {
			if d.fromParentLocal {
				f.upvals[i] = regs[d.index].cell()
			} else {
				f.upvals[i] = creator.upvals[d.index]
			}
		}
	}
	return funcValue(f)
}

// rangeInit prepares the range over regs[a]. Iterator state: regs[a+1] is
// the position; for a dict regs[a+2] holds the entry count at the start
// (keys added during the loop are not visited, as Go allows) and the
// dict's epoch.
func rangeInit(vm *VM, regs []Value, a int) string {
	v := regs[a]
	regs[a+1] = Int(0)
	switch v.kind() {
	case KindInt, KindList, KindString:
	case KindNil:
		regs[a] = Int(0) // ranging over nil runs zero times, as in Go
	case KindDict:
		d := v.dict()
		regs[a+2] = Int(int64(d.epoch)<<32 | int64(len(d.keys)))
	case KindHost:
		t := hostTypeOf(v)
		if t.Next == nil {
			return "cannot range over " + t.Name
		}
		regs[a+2] = Value{}
		if t.Range != nil {
			state, err := t.Range(vm, v)
			if err != nil {
				return err.Error()
			}
			regs[a+2] = state
		}
	default:
		return "cannot range over " + v.Kind().String()
	}
	return ""
}

// rangeNext advances a range over a list, string or dict (ints are inline
// in the loop) and reports whether there is a next element.
func rangeNext(vm *VM, regs []Value, a int) (bool, string) {
	v := regs[a]
	pos := int(regs[a+1].i())
	switch v.kind() {
	case KindList:
		items := v.list().items
		if pos >= len(items) {
			return false, ""
		}
		regs[a+3], regs[a+4] = Int(int64(pos)), items[pos]
		regs[a+1] = Int(int64(pos + 1))
	case KindString:
		s := v.str()
		if pos >= len(s) {
			return false, ""
		}
		r, size := utf8.DecodeRuneInString(s[pos:])
		regs[a+3], regs[a+4] = Int(int64(pos)), Int(int64(r))
		regs[a+1] = Int(int64(pos + size))
	case KindDict:
		d := v.dict()
		state := regs[a+2].i()
		if uint32(state>>32) != d.epoch {
			return false, "dict changed during range: keys were added after deletes, which reorders it"
		}
		end := min(int(uint32(state)), len(d.keys))
		for pos < end && d.keys[pos] == tombstone {
			pos++
		}
		if pos >= end {
			return false, ""
		}
		regs[a+3], regs[a+4] = d.keys[pos], d.vals[pos]
		regs[a+1] = Int(int64(pos + 1))
	case KindHost:
		key, val, ok, err := hostTypeOf(v).Next(vm, v, &regs[a+2])
		if err != nil {
			return false, err.Error()
		}
		if !ok {
			return false, ""
		}
		regs[a+3], regs[a+4] = key, val
	}
	return true, ""
}

// index checks an int index against length n.
func index(key Value, n int) (int, string) {
	i, ok := key.AsInt()
	if !ok {
		return 0, "index must be an int, got " + key.Kind().String()
	}
	if i < 0 || i >= int64(n) {
		return 0, "index out of range [" + strconv.FormatInt(i, 10) + "] with length " + strconv.Itoa(n)
	}
	return int(i), ""
}

func getIndex(obj, key Value) (Value, string) {
	switch obj.kind() {
	case KindList:
		items := obj.list().items
		i, msg := index(key, len(items))
		if msg != "" {
			return Value{}, msg
		}
		return items[i], ""
	case KindDict:
		v, _ := obj.dict().Get(key)
		return v, ""
	case KindString:
		s := obj.str()
		i, msg := index(key, len(s))
		if msg != "" {
			return Value{}, msg
		}
		return Int(int64(s[i])), ""
	case KindNil:
		return Value{}, "index of nil"
	}
	return Value{}, "cannot index " + obj.Kind().String()
}

func getIndexOK(obj, key Value) (Value, bool, string) {
	switch obj.kind() {
	case KindDict:
		v, ok := obj.dict().Get(key)
		return v, ok, ""
	case KindNil:
		return Value{}, false, "" // a nil dict has no keys, as in Go
	}
	return Value{}, false, "v, ok := x[k] needs a dict, got " + obj.Kind().String()
}

func setIndex(obj, key, v Value) string {
	switch obj.kind() {
	case KindList:
		items := obj.list().items
		i, msg := index(key, len(items))
		if msg != "" {
			return msg
		}
		items[i] = v
		return ""
	case KindDict:
		return obj.dict().set(key, v)
	case KindNil:
		return "assignment to an element of nil"
	case KindString:
		return "cannot assign to a byte of a string (strings are immutable)"
	}
	return "cannot index " + obj.Kind().String()
}

// slice computes x[lo:hi]: a copy for lists, shared bytes for strings.
func slice(obj, lo, hi Value) (Value, string) {
	var n int
	switch obj.kind() {
	case KindList:
		n = len(obj.list().items)
	case KindString:
		n = len(obj.str())
	case KindNil:
	default:
		return Value{}, "cannot slice " + obj.Kind().String()
	}
	l, h := 0, n
	for i, b := range []Value{lo, hi} {
		if b.IsNil() {
			continue
		}
		x, ok := b.AsInt()
		if !ok {
			return Value{}, "slice index must be an int, got " + b.Kind().String()
		}
		if i == 0 {
			l = int(x)
		} else {
			h = int(x)
		}
	}
	if l < 0 || h > n || l > h {
		return Value{}, "slice bounds out of range [" + strconv.Itoa(l) + ":" + strconv.Itoa(h) + "] with length " + strconv.Itoa(n)
	}
	switch obj.kind() {
	case KindList:
		return NewList(obj.list().items[l:h]...).Value(), ""
	case KindString:
		return String(obj.str()[l:h]), ""
	}
	return Value{}, ""
}

// hostMember returns the field or method table entry of host type t for
// name id: from the program's table when t is in its env, else by name.
func hostField(prog *Program, t *Type, id int) (*Field, bool) {
	if tbl := prog.hostTables[t.index]; tbl != nil {
		f := tbl.fields[id]
		return f, f != nil
	}
	f, ok := t.Fields[prog.names[id]]
	return &f, ok
}

func getField(vm *VM, prog *Program, obj Value, id int) (Value, string) {
	switch obj.kind() {
	case KindDict:
		return dictField(obj.dict(), prog.names[id], false)
	case KindStruct:
		s := obj.strct()
		if slot := s.typ.fieldSlot(prog, id); slot >= 0 {
			return s.fields[slot], ""
		}
		if s.typ.methodGlobal(prog, id) >= 0 {
			return Value{}, "method " + s.typ.name + "." + prog.names[id] + " must be called"
		}
		return Value{}, s.typ.name + " has no field " + prog.names[id]
	case KindHost:
		t := hostTypeOf(obj)
		if f, ok := hostField(prog, t, id); ok && f.Get != nil {
			v, err := f.Get(vm, obj)
			if err != nil {
				return Value{}, err.Error()
			}
			return v, ""
		}
		if t.Select != nil {
			v, err := t.Select(vm, obj, prog.names[id])
			if err != nil {
				return Value{}, err.Error()
			}
			return v, ""
		}
		return Value{}, t.Name + " has no field " + prog.names[id]
	case KindNil:
		return Value{}, "field " + prog.names[id] + " of nil"
	}
	return Value{}, obj.Kind().String() + " has no field " + prog.names[id]
}

// dictField reads d.name, the entry with the string key name (nil when
// missing). A joined group name g.N reads d.g, then its entry N. With
// create, a missing or nil entry becomes a new empty dict, stored in d:
// the intermediate steps of an assignment, d.a.b = 1. The key wraps the
// name's bytes, so a lookup allocates nothing.
func dictField(d *Dict, name string, create bool) (Value, string) {
	if group, member, dotted := strings.Cut(name, "."); dotted {
		inner, msg := dictField(d, group, create)
		if msg != "" {
			return Value{}, msg
		}
		id, ok := inner.AsDict()
		if !ok {
			if inner.IsNil() {
				return Value{}, "field " + member + " of nil"
			}
			return Value{}, kindName(inner) + " has no field " + member
		}
		return dictField(id, member, create)
	}
	v, _ := d.Get(String(name))
	if create && v.IsNil() {
		nd := NewDict()
		if msg := d.set(String(name), nd.Value()); msg != "" {
			return Value{}, msg
		}
		return nd.Value(), ""
	}
	return v, ""
}

// getFieldInit reads field id of obj for an intermediate step of an
// assignment target: on a dict, a missing or nil entry becomes a new
// empty dict, so d.a.b.c = 1 creates d.a and d.a.b.
func getFieldInit(vm *VM, prog *Program, obj Value, id int) (Value, string) {
	if obj.kind() == KindDict {
		return dictField(obj.dict(), prog.names[id], true)
	}
	return getField(vm, prog, obj, id)
}

// setField stores v in field id of obj and returns obj as it is now: the
// same reference, or a new inline host value.
func setField(vm *VM, prog *Program, obj Value, id int, v Value) (Value, string) {
	switch obj.kind() {
	case KindDict:
		d, name := obj.dict(), prog.names[id]
		if group, member, dotted := strings.Cut(name, "."); dotted {
			// d.g.N with g a component group is one joined name: one dict
			// step per part, the first created when missing.
			inner, msg := dictField(d, group, true)
			if msg != "" {
				return obj, msg
			}
			id, ok := inner.AsDict()
			if !ok {
				return obj, "assignment to field " + member + " of " + kindName(inner)
			}
			d, name = id, member
		}
		return obj, d.set(String(name), v)
	case KindStruct:
		s := obj.strct()
		slot := s.typ.fieldSlot(prog, id)
		if slot < 0 {
			return obj, s.typ.name + " has no field " + prog.names[id]
		}
		if ann := s.typ.fields[slot].typ; ann != nil {
			cv, ok := ann.check(v)
			if !ok {
				return obj, "cannot use " + v.Kind().String() + " as " + ann.name + " in field " + s.typ.name + "." + prog.names[id]
			}
			v = cv
		}
		s.fields[slot] = v
		return obj, ""
	case KindHost:
		t := hostTypeOf(obj)
		f, ok := hostField(prog, t, id)
		if !ok {
			return obj, t.Name + " has no field " + prog.names[id]
		}
		if f.Set == nil {
			return obj, "field " + t.Name + "." + prog.names[id] + " is read-only"
		}
		nv, err := f.Set(vm, obj, v)
		if err != nil {
			return obj, err.Error()
		}
		return nv, ""
	case KindNil:
		return obj, "assignment to field " + prog.names[id] + " of nil"
	}
	return obj, obj.Kind().String() + " has no field " + prog.names[id]
}

// method returns the function to call for obj.name(...): a script method
// (which runs in the struct's own module) or a host method.
func method(prog *Program, obj Value, id int) (Value, string) {
	switch obj.kind() {
	case KindStruct:
		s := obj.strct()
		if g := s.typ.methodGlobal(prog, id); g >= 0 {
			return s.mod.globals[g], ""
		}
		if s.typ.fieldSlot(prog, id) >= 0 {
			return Value{}, prog.names[id] + " is a field of " + s.typ.name + ", not a method: read it first, f := x." + prog.names[id]
		}
		return Value{}, s.typ.name + " has no method " + prog.names[id]
	case KindHost:
		t := hostTypeOf(obj)
		if tbl := prog.hostTables[t.index]; tbl != nil {
			if m := tbl.methods[id]; m != nil {
				return funcValue(m), ""
			}
		} else if m := t.methodFuncs[prog.names[id]]; m != nil {
			return funcValue(m), ""
		}
		return Value{}, t.Name + " has no method " + prog.names[id]
	case KindNil:
		return Value{}, "method " + prog.names[id] + " called on nil"
	}
	return Value{}, obj.Kind().String() + " has no method " + prog.names[id]
}
