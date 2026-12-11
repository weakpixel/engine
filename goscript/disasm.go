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
	names := disasmNames{globals: p.globals}
	for _, r := range p.importRefs {
		names.imports = append(names.imports, r.qual)
	}
	p.init.disasm(w, names)
	for _, f := range p.funcs {
		if f != nil {
			f.disasm(w, names)
		}
	}
	for _, f := range p.inits {
		f.disasm(w, names)
	}
}

// disasm writes one function: a header, then one instruction per line with
// its index, operands and source line:column.
func (p *proto) disasm(w io.Writer, names disasmNames) {
	fmt.Fprintf(w, "func %s params=%d registers=%d\n", p.name, p.params, p.registers)
	for pc, i := range p.code {
		line, col := unpackPos(p.pos[pc])
		fmt.Fprintf(w, "%4d %-9s %-20s ; %d:%d\n", pc, i.op(), p.operands(pc, i, names), line, col)
	}
}

// disasmNames are the names a listing shows for global and import operands.
type disasmNames struct {
	globals []string
	imports []string // qualified, "combat.Damage"
}

func (p *proto) operands(pc int, i instr, names disasmNames) string {
	globals := names.globals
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
	case opGetImport, opSetImport:
		name := "?"
		if i.bx() < len(names.imports) {
			name = names.imports[i.bx()]
		}
		return a + " I" + strconv.Itoa(i.bx()) + "(" + name + ")"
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
