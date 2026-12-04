package goscript

import (
	"testing"
	"unsafe"
)

// The layout benchmark compares the 16-byte Value (kind encoded through a
// sentinel pointer) with a plainer 24-byte layout that stores the kind in
// its own field. The loop is the VM's hot shape: load two registers, check
// both are ints, add, store. The result decided the layout (see
// doc/design/goscript.md).

type wideValue struct {
	kind Kind
	u    uint64
	p    unsafe.Pointer
}

const layoutRegs = 64

func BenchmarkLayout16(b *testing.B) {
	regs := make([]Value, layoutRegs)
	for i := range regs {
		regs[i] = Int(int64(i))
	}
	for b.Loop() {
		for i := 2; i < layoutRegs; i++ {
			x, y := regs[i-1], regs[i-2]
			if isInt(x) && isInt(y) {
				regs[i] = Int(x.i() + y.i())
			}
		}
	}
}

func BenchmarkLayout24(b *testing.B) {
	regs := make([]wideValue, layoutRegs)
	for i := range regs {
		regs[i] = wideValue{kind: KindInt, u: uint64(i)}
	}
	for b.Loop() {
		for i := 2; i < layoutRegs; i++ {
			x, y := regs[i-1], regs[i-2]
			if x.kind == KindInt && y.kind == KindInt {
				regs[i] = wideValue{kind: KindInt, u: x.u + y.u}
			}
		}
	}
}
