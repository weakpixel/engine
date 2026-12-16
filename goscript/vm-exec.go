package goscript

import "fmt"

// rkv reads an RK operand: a register below rkConst, a constant from it on.
func rkv(regs, k []Value, x int) Value {
	if x >= rkConst {
		return k[x-rkConst]
	}
	return regs[x]
}

// run executes the innermost frame, and the frames it calls, until the
// frame stack is back to stop frames. Results of the outermost frame land
// at its ret register, with top one past them.
//
// The loop is one flat switch and keeps the current frame's code,
// constants, globals and register window in locals: that is what makes it
// fast, so do not split the hot cases into methods or reload them per
// instruction. The int (and bool) fast paths of the hot operators are
// inline; every other case goes to the slow paths in vm-ops.go and
// vm-objects.go, which return an error message.
//
// run is reentrant: a host function may call Func.Call, which runs a
// nested run above the current frames. After any host call the locals are
// reloaded, because the nested run may have grown the register file or
// the frame stack.
func (vm *VM) run(stop int) error {
	fr := &vm.frames[len(vm.frames)-1]
	code, k := fr.fn.proto.code, fr.fn.proto.consts
	globals := fr.fn.mod.globals
	regs := vm.regs[fr.base:]
	pc := fr.pc

	for {
		i := code[pc]
		pc++
		switch op := i.op(); op {
		case opMove:
			regs[i.a()] = regs[i.b()]
		case opLoadK:
			regs[i.a()] = k[i.bx()]
		case opLoadNil:
			regs[i.a()] = Value{}
		case opLoadBool:
			regs[i.a()] = Bool(i.b() != 0)
		case opGetGlobal:
			regs[i.a()] = globals[i.bx()]
		case opSetGlobal:
			globals[i.bx()] = regs[i.a()]
		case opGetImport:
			lib, g, msg := fr.fn.mod.importGlobal(i.bx())
			if msg != "" {
				return vm.fail(stop, pc, msg)
			}
			regs[i.a()] = lib.globals[g]
		case opSetImport:
			lib, g, msg := fr.fn.mod.importGlobal(i.bx())
			if msg != "" {
				return vm.fail(stop, pc, msg)
			}
			lib.globals[g] = regs[i.a()]

		case opAdd:
			b, c := rkv(regs, k, i.b()), rkv(regs, k, i.c())
			if isInt(b) && isInt(c) {
				regs[i.a()] = Int(b.i() + c.i())
				continue
			}
			v, msg := arith(op, b, c)
			if msg != "" {
				return vm.fail(stop, pc, msg)
			}
			regs[i.a()] = v
		case opSub:
			b, c := rkv(regs, k, i.b()), rkv(regs, k, i.c())
			if isInt(b) && isInt(c) {
				regs[i.a()] = Int(b.i() - c.i())
				continue
			}
			v, msg := arith(op, b, c)
			if msg != "" {
				return vm.fail(stop, pc, msg)
			}
			regs[i.a()] = v
		case opMul:
			b, c := rkv(regs, k, i.b()), rkv(regs, k, i.c())
			if isInt(b) && isInt(c) {
				regs[i.a()] = Int(b.i() * c.i())
				continue
			}
			v, msg := arith(op, b, c)
			if msg != "" {
				return vm.fail(stop, pc, msg)
			}
			regs[i.a()] = v
		case opDiv, opMod, opBitAnd, opBitOr, opBitXor, opAndNot, opShl, opShr:
			v, msg := arith(op, rkv(regs, k, i.b()), rkv(regs, k, i.c()))
			if msg != "" {
				return vm.fail(stop, pc, msg)
			}
			regs[i.a()] = v

		case opNeg, opNot, opBitNot:
			v, msg := unaryOp(op, regs[i.b()])
			if msg != "" {
				return vm.fail(stop, pc, msg)
			}
			regs[i.a()] = v
		case opCheckBool:
			if v := regs[i.a()]; !isBool(v) {
				return vm.fail(stop, pc, "operator && or || needs bool operands, got "+v.Kind().String())
			}

		case opEq:
			regs[i.a()] = Bool(Equal(rkv(regs, k, i.b()), rkv(regs, k, i.c())))
		case opNe:
			regs[i.a()] = Bool(!Equal(rkv(regs, k, i.b()), rkv(regs, k, i.c())))
		case opLt, opLe:
			b, c := rkv(regs, k, i.b()), rkv(regs, k, i.c())
			if isInt(b) && isInt(c) {
				if op == opLt {
					regs[i.a()] = Bool(b.i() < c.i())
				} else {
					regs[i.a()] = Bool(b.i() <= c.i())
				}
				continue
			}
			r, msg := less(op, b, c)
			if msg != "" {
				return vm.fail(stop, pc, msg)
			}
			regs[i.a()] = Bool(r)

		case opJmp:
			if off := i.sbx(); off < 0 {
				// A backward jump is a loop iteration: it uses budget.
				if vm.steps--; vm.steps <= 0 {
					return vm.fail(stop, pc, budgetMsg)
				}
				pc += off
			} else {
				pc += off
			}
		case opJmpIf, opJmpIfNot:
			v := regs[i.a()]
			if !isBool(v) {
				return vm.fail(stop, pc, "non-bool "+v.Kind().String()+" used as condition")
			}
			if (v.u != 0) == (op == opJmpIf) {
				pc += i.sbx()
			}
		case opJmpIfRef:
			if _, inline := hostTagIndex(regs[i.a()].p); !inline {
				pc += i.sbx()
			}
		case opJmpIfNil:
			if regs[i.a()].IsNil() {
				pc += i.sbx()
			}
		case opRangeInit:
			if msg := rangeInit(vm, regs, i.a()); msg != "" {
				return vm.fail(stop, pc, msg)
			}
		case opRangeLoop:
			a := i.a()
			var more bool
			if n := regs[a]; isInt(n) {
				pos := regs[a+1].i()
				if more = pos < n.i(); more {
					regs[a+3] = Int(pos)
					regs[a+1] = Int(pos + 1)
				}
			} else {
				var msg string
				if more, msg = rangeNext(vm, regs, a); msg != "" {
					return vm.fail(stop, pc, msg)
				}
			}
			if more {
				if vm.steps--; vm.steps <= 0 {
					return vm.fail(stop, pc, budgetMsg)
				}
				pc += i.sbx()
			}

		case opNewCell:
			regs[i.a()] = cellValue(&cell{v: regs[i.a()]})
		case opGetCell:
			regs[i.a()] = regs[i.b()].cell().v
		case opSetCell:
			regs[i.a()].cell().v = regs[i.b()]
		case opGetUpval:
			regs[i.a()] = fr.fn.upvals[i.b()].v
		case opSetUpval:
			fr.fn.upvals[i.b()].v = regs[i.a()]
		case opClosure:
			regs[i.a()] = newClosure(fr.fn, regs, fr.fn.proto.protos[i.bx()])

		case opNewList:
			regs[i.a()] = (&List{items: make([]Value, 0, i.b())}).Value()
		case opListAppend:
			l := regs[i.a()].list()
			l.items = append(l.items, regs[i.b():i.b()+i.c()]...)
		case opNewDict:
			regs[i.a()] = NewDict().Value()
		case opGetIndex:
			obj, key := regs[i.b()], rkv(regs, k, i.c())
			if obj.kind() == KindList && isInt(key) {
				// The common case inline: a list read by an int.
				if items := obj.list().items; uint64(key.i()) < uint64(len(items)) {
					regs[i.a()] = items[key.i()]
					continue
				}
			}
			v, msg := getIndex(obj, key)
			if msg != "" {
				return vm.fail(stop, pc, msg)
			}
			regs[i.a()] = v
		case opGetIndexOK:
			v, ok, msg := getIndexOK(regs[i.b()], rkv(regs, k, i.c()))
			if msg != "" {
				return vm.fail(stop, pc, msg)
			}
			regs[i.a()], regs[i.a()+1] = v, Bool(ok)
		case opSetIndex:
			if msg := setIndex(regs[i.a()], rkv(regs, k, i.b()), rkv(regs, k, i.c())); msg != "" {
				return vm.fail(stop, pc, msg)
			}
		case opSlice:
			v, msg := slice(regs[i.b()], regs[i.c()], regs[i.c()+1])
			if msg != "" {
				return vm.fail(stop, pc, msg)
			}
			regs[i.a()] = v
		case opUnpack:
			a := i.a()
			l, ok := regs[a].AsList()
			if !ok && !regs[a].IsNil() {
				return vm.fail(stop, pc, "cannot use "+regs[a].Kind().String()+" with ...: want a list")
			}
			var items []Value
			if l != nil {
				items = l.items
			}
			vm.ensure(fr.base + a + len(items) + 1)
			regs = vm.regs[fr.base:]
			copy(regs[a:], items)
			vm.top = fr.base + a + len(items)

		case opNewStruct:
			regs[i.a()] = newStruct(fr.fn.mod.prog.structs[i.bx()], fr.fn.mod)
		case opGetField:
			v, msg := getField(vm, fr.fn.mod.prog, regs[i.b()], int(fr.fn.proto.names[i.c()]))
			if msg != "" {
				return vm.fail(stop, pc, msg)
			}
			regs[i.a()] = v
		case opGetFieldInit:
			v, msg := getFieldInit(vm, fr.fn.mod.prog, regs[i.b()], int(fr.fn.proto.names[i.c()]))
			if msg != "" {
				return vm.fail(stop, pc, msg)
			}
			regs[i.a()] = v
		case opSetField:
			v, msg := setField(vm, fr.fn.mod.prog, regs[i.a()], int(fr.fn.proto.names[i.c()]), rkv(regs, k, i.b()))
			if msg != "" {
				return vm.fail(stop, pc, msg)
			}
			regs[i.a()] = v
		case opMethod:
			obj := regs[i.b()]
			m, msg := method(fr.fn.mod.prog, obj, int(fr.fn.proto.names[i.c()]))
			if msg != "" {
				return vm.fail(stop, pc, msg)
			}
			regs[i.a()], regs[i.a()+1] = m, obj
		case opCopyStruct:
			if v := regs[i.a()]; v.kind() == KindStruct {
				regs[i.a()] = copyStruct(v.strct())
			}
		case opCheckType:
			ann := fr.fn.mod.prog.annots[i.bx()]
			v, ok := ann.check(regs[i.a()])
			if !ok {
				return vm.fail(stop, pc, "cannot use "+regs[i.a()].Kind().String()+" as "+ann.name)
			}
			regs[i.a()] = v
		case opAssert:
			ann := fr.fn.mod.prog.annots[i.bx()]
			if v := regs[i.a()]; !ann.asserts(v) {
				return vm.fail(stop, pc, "cannot use "+typeName(v)+" as "+ann.name+" in type assertion")
			}
		case opAssertOK:
			ann := fr.fn.mod.prog.annots[i.bx()]
			ok := ann.asserts(regs[i.a()])
			if !ok {
				regs[i.a()] = zeroOf(ann)
			}
			regs[i.a()+1] = Bool(ok)

		case opCall:
			a := i.a()
			callee := regs[a]
			nargs := i.b()
			if nargs == argsVar {
				nargs = vm.top - (fr.base + a + 1)
			}
			if vm.steps--; vm.steps <= 0 {
				return vm.fail(stop, pc, budgetMsg)
			}
			switch callee.kind() {
			case KindFunc:
				f := callee.fn()
				if f.native != nil {
					fr.pc = pc
					n, msg := vm.callHost(f, fr.base+a, nargs)
					// The host may have run scripts: reload.
					fr = &vm.frames[len(vm.frames)-1]
					regs = vm.regs[fr.base:]
					if msg != "" {
						return vm.fail(stop, pc, msg)
					}
					if msg := vm.placeResults(fr, a, n, i.c(), f.name); msg != "" {
						return vm.fail(stop, pc, msg)
					}
					regs = vm.regs[fr.base:]
					continue
				}
				p := f.proto
				if msg := checkArgCount(p, nargs); msg != "" {
					return vm.fail(stop, pc, msg)
				}
				if len(vm.frames) >= vm.maxDepth {
					return vm.fail(stop, pc, fmt.Sprintf("stack overflow: more than %d nested calls", vm.maxDepth))
				}
				fr.pc = pc
				base := fr.base + a + 1
				vm.ensure(base + max(p.registers, nargs))
				if p.variadic {
					vm.packVariadic(p, base, nargs)
				}
				vm.frames = append(vm.frames, frame{fn: f, base: base, ret: fr.base + a, want: i.c()})
				fr = &vm.frames[len(vm.frames)-1]
				code, k, globals = p.code, p.consts, f.mod.globals
				regs = vm.regs[base:]
				pc = 0
			case kindBuiltin:
				id := builtinID(callee.u)
				n, v, msg := callBuiltin(id, regs[a+1:a+1+nargs], vm.out)
				if msg != "" {
					return vm.fail(stop, pc, msg)
				}
				regs[a] = v
				switch want := i.c(); want {
				case resultsDiscard:
				case resultsVar:
					vm.top = fr.base + a + n
				default:
					if n != want {
						return vm.fail(stop, pc, resultCountMsg(id.String(), n, want))
					}
				}
			default:
				return vm.fail(stop, pc, "cannot call non-function "+callee.Kind().String())
			}

		case opReturn:
			src := fr.base + i.a()
			n := i.b()
			if n == argsVar {
				n = vm.top - src
			}
			ret, want, name := fr.ret, fr.want, fr.fn.proto.name
			vm.frames = vm.frames[:len(vm.frames)-1]
			switch want {
			case resultsDiscard:
			case resultsVar:
				copy(vm.regs[ret:ret+n], vm.regs[src:src+n])
				vm.top = ret + n
			default:
				if n != want {
					// Report at the caller's call: that is where the
					// count is wrong.
					return vm.fail(stop, vm.frames[len(vm.frames)-1].pc, resultCountMsg(name, n, want))
				}
				copy(vm.regs[ret:ret+n], vm.regs[src:src+n])
			}
			if len(vm.frames) == stop {
				return nil
			}
			fr = &vm.frames[len(vm.frames)-1]
			code, k, globals = fr.fn.proto.code, fr.fn.proto.consts, fr.fn.mod.globals
			regs = vm.regs[fr.base:]
			pc = fr.pc

		default:
			return vm.fail(stop, pc, "invalid instruction "+op.String())
		}
	}
}

const budgetMsg = "budget exhausted: too many loop iterations and calls in one call"

// callHost runs host function f with the nargs arguments after the callee
// register at absolute index at, and returns its result count.
func (vm *VM) callHost(f *Func, at, nargs int) (int, string) {
	c := vm.hostCall()
	c.name, c.args, c.nres = f.name, vm.regs[at+1:at+1+nargs], 0
	err := f.native(c)
	vm.hostDepth--
	c.args = nil
	if err != nil {
		return 0, err.Error()
	}
	return c.nres, ""
}

// placeResults copies a host call's results to register a of frame fr and
// checks the count the caller wants.
func (vm *VM) placeResults(fr *frame, a, n, want int, name string) string {
	c := vm.calls[vm.hostDepth]
	at := fr.base + a
	switch want {
	case resultsDiscard:
	case resultsVar:
		vm.ensure(at + n)
		copy(vm.regs[at:], c.res[:n])
		vm.top = at + n
	default:
		if n != want {
			return resultCountMsg(name, n, want)
		}
		copy(vm.regs[at:], c.res[:n])
	}
	clear(c.res[:n])
	return ""
}

func resultCountMsg(name string, n, want int) string {
	if n == 0 {
		return fmt.Sprintf("%s() (no value) used as value", name)
	}
	return fmt.Sprintf("assignment mismatch: %s returns %d values, want %d", name, n, want)
}
