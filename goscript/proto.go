package goscript

// proto is a compiled function: immutable, shared by every Module loaded
// from the same Program.
type proto struct {
	name      string
	file      string
	params    int  // parameter count, the variadic one included
	variadic  bool // the last parameter collects the extra arguments
	registers int  // frame size: parameters, locals and temporaries
	code      []instr
	consts    []Value
	// pos holds, per instruction, the packed source position (line<<12 |
	// col, see packPos) for error messages. Parallel to code.
	pos []uint32

	protos []*proto    // function literals, by opClosure's Bx
	upvals []upvalDesc // what a closure captures, in upvalue order
	names  []int32     // program name ids, by opGetField's (and others') C
}

// upvalDesc says where a closure's upvalue comes from when the closure is
// created: a captured local of the enclosing function (its register, which
// holds the cell), or one of the enclosing function's own upvalues.
type upvalDesc struct {
	fromParentLocal bool
	index           int
	name            string
}

// packPos packs a line and column into 32 bits: 20 bits of line, 12 of
// column. Longer lines or files clamp; positions are for messages only.
func packPos(line, col int) uint32 {
	line = min(max(line, 0), 1<<20-1)
	col = min(max(col, 0), 1<<12-1)
	return uint32(line)<<12 | uint32(col)
}

func unpackPos(p uint32) (line, col int) { return int(p >> 12), int(p & (1<<12 - 1)) }
