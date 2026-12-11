package goscript

import (
	"fmt"
	"go/token"
)

// RuntimeError is an error a script raised while running: an operation on
// the wrong kinds, an integer division by zero, a call with the wrong
// number of arguments, a stack overflow. The VM unwinds the failed call
// and stays usable.
type RuntimeError struct {
	// Pos is where the failing instruction came from.
	Pos token.Position
	Msg string
	// Trace lists the active calls when the error happened, innermost
	// first; Trace[0].Pos == Pos.
	Trace []TraceEntry
}

// TraceEntry is one call of a [RuntimeError]'s trace.
type TraceEntry struct {
	Func string
	Pos  token.Position
}

func (e *RuntimeError) Error() string { return fmt.Sprintf("%s: goscript: %s", e.Pos, e.Msg) }

// fail builds the RuntimeError for msg at the instruction before pc in the
// innermost frame, then unwinds the frames down to stop. It only runs on
// the error path, so it may allocate.
func (vm *VM) fail(stop, pc int, msg string) error {
	vm.frames[len(vm.frames)-1].pc = pc
	e := &RuntimeError{Msg: msg}
	for i := len(vm.frames) - 1; i >= stop; i-- {
		fr := vm.frames[i]
		e.Trace = append(e.Trace, TraceEntry{Func: fr.fn.proto.name, Pos: fr.fn.proto.position(fr.pc - 1)})
	}
	e.Pos = e.Trace[0].Pos
	vm.frames = vm.frames[:stop]
	return e
}

// position returns the source position of instruction pc.
func (p *proto) position(pc int) token.Position {
	pos := token.Position{Filename: p.fileAt(pc)}
	if pc >= 0 && pc < len(p.pos) {
		pos.Line, pos.Column = unpackPos(p.pos[pc])
	}
	return pos
}
