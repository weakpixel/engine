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
// fast, so do not split the cases into methods or reload them per
// instruction. The int (and bool) fast paths of the hot operators are
// inline; every other case goes to the slow paths in vm-ops.go.
func (vm *VM) run(stop int) error {
	vm.running = true
	defer func() { vm.running = false }()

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
			pc += i.sbx()
		case opJmpIf, opJmpIfNot:
			v := regs[i.a()]
			if !isBool(v) {
				return vm.fail(stop, pc, "non-bool "+v.Kind().String()+" used as condition")
			}
			if (v.u != 0) == (op == opJmpIf) {
				pc += i.sbx()
			}
		case opRangeInit:
			a := i.a()
			if n := regs[a]; !isInt(n) {
				return vm.fail(stop, pc, "cannot range over "+n.Kind().String())
			}
			regs[a+1] = Int(0)
		case opRangeLoop:
			a := i.a()
			if n := regs[a+1].i(); n < regs[a].i() {
				regs[a+2] = Int(n)
				regs[a+1] = Int(n + 1)
				pc += i.sbx()
			}

		case opCall:
			a := i.a()
			callee := regs[a]
			nargs := i.b()
			if nargs == argsVar {
				nargs = vm.top - (fr.base + a + 1)
			}
			switch callee.kind() {
			case KindFunc:
				f := callee.fn()
				p := f.proto
				if nargs != p.params {
					return vm.fail(stop, pc, fmt.Sprintf("%s takes %d arguments, got %d", p.name, p.params, nargs))
				}
				if len(vm.frames) >= vm.maxDepth {
					return vm.fail(stop, pc, fmt.Sprintf("stack overflow: more than %d nested calls", vm.maxDepth))
				}
				fr.pc = pc
				base := fr.base + a + 1
				vm.ensure(base + p.registers)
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

func resultCountMsg(name string, n, want int) string {
	if n == 0 {
		return fmt.Sprintf("%s() (no value) used as value", name)
	}
	return fmt.Sprintf("assignment mismatch: %s returns %d values, want %d", name, n, want)
}
