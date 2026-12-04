package goscript

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

// disasm writes a readable listing of every function of p: the var
// initializer, the functions in declaration order, then the init
// functions. Golden tests compare it, so keep the format stable.
func (p *Program) disasm(w io.Writer) {
	p.init.disasm(w, p.globals)
	for _, f := range p.funcs {
		if f != nil {
			f.disasm(w, p.globals)
		}
	}
	for _, f := range p.inits {
		f.disasm(w, p.globals)
	}
}

// disasm writes one function: a header, then one instruction per line with
// its index, operands and source line:column.
func (p *proto) disasm(w io.Writer, globals []string) {
	fmt.Fprintf(w, "func %s params=%d registers=%d\n", p.name, p.params, p.registers)
	for pc, i := range p.code {
		line, col := unpackPos(p.pos[pc])
		fmt.Fprintf(w, "%4d %-9s %-20s ; %d:%d\n", pc, i.op(), p.operands(pc, i, globals), line, col)
	}
}

func (p *proto) operands(pc int, i instr, globals []string) string {
	reg := func(x int) string { return "R" + strconv.Itoa(x) }
	rk := func(x int) string {
		if x >= rkConst {
			return constString(p.consts[x-rkConst])
		}
		return reg(x)
	}
	jump := func() string { return "-> " + strconv.Itoa(pc+1+i.sbx()) }
	count := func(x int) string {
		switch x {
		case argsVar:
			return "var"
		case resultsDiscard:
			return "discard"
		}
		return strconv.Itoa(x)
	}
	global := func() string {
		name := "?"
		if i.bx() < len(globals) {
			name = globals[i.bx()]
		}
		return "G" + strconv.Itoa(i.bx()) + "(" + name + ")"
	}
	a := reg(i.a())
	switch op := i.op(); op {
	case opMove, opNeg, opNot, opBitNot:
		return a + " " + reg(i.b())
	case opLoadK:
		return a + " " + constString(p.consts[i.bx()])
	case opLoadNil, opCheckBool, opRangeInit:
		return a
	case opLoadBool:
		return a + " " + strconv.FormatBool(i.b() != 0)
	case opGetGlobal, opSetGlobal:
		return a + " " + global()
	case opJmp:
		return jump()
	case opJmpIf, opJmpIfNot, opRangeLoop:
		return a + " " + jump()
	case opCall:
		return a + " args=" + count(i.b()) + " want=" + count(i.c())
	case opReturn:
		return a + " n=" + count(i.b())
	default:
		if op < numOpcodes {
			return a + " " + rk(i.b()) + " " + rk(i.c())
		}
	}
	return "?"
}

// constString formats a constant operand: K-prefixed, strings quoted.
func constString(v Value) string {
	var b strings.Builder
	b.WriteString("K(")
	if v.kind() == KindString {
		b.WriteString(strconv.Quote(v.str()))
	} else {
		b.WriteString(v.String())
	}
	b.WriteString(")")
	return b.String()
}
