package goscript

import "fmt"

// instr is one VM instruction, 32 bits in one of two formats:
//
//	ABC:  op:8 A:8 B:8 C:8
//	ABx:  op:8 A:8 Bx:16    (sBx: Bx read as int16, for jumps)
//
// A names a register. B and C are "RK" operands in arithmetic and
// comparisons: below rkConst they name a register, from rkConst on they
// name constant B-rkConst. Fixed-size instructions keep decoding to a few
// shifts, and register operands let `x = y + 1` be one instruction instead
// of three stack pushes.
type instr uint32

type opcode uint8

const (
	opMove      opcode = iota // R[A] = R[B]
	opLoadK                   // R[A] = K[Bx]
	opLoadNil                 // R[A] = nil
	opLoadBool                // R[A] = B != 0
	opGetGlobal               // R[A] = G[Bx]
	opSetGlobal               // G[Bx] = R[A]
	opGetImport               // R[A] = the imported global of import ref Bx
	opSetImport               // the imported global of import ref Bx = R[A]

	// Arithmetic: R[A] = RK[B] op RK[C].
	opAdd
	opSub
	opMul
	opDiv
	opMod
	opBitAnd
	opBitOr
	opBitXor
	opAndNot
	opShl
	opShr

	// Unary: R[A] = op R[B].
	opNeg
	opNot
	opBitNot
	opCheckBool // error unless R[A] is a bool (result of && and ||)

	// Comparisons: R[A] = RK[B] op RK[C], a bool.
	opEq
	opNe
	opLt
	opLe

	opJmp       // pc += sBx
	opJmpIf     // if R[A] { pc += sBx }; error unless bool
	opJmpIfNot  // if !R[A] { pc += sBx }; error unless bool
	opJmpIfRef  // unless R[A] is an inline host value { pc += sBx } (skips write-backs)
	opJmpIfNil  // if R[A] is nil { pc += sBx } (maybe chains)
	opRangeInit // prepare ranging over R[A] (int, string, list, dict): R[A+1], R[A+2] = iterator state
	// opRangeLoop advances the range over R[A]: when there is a next
	// element it sets the key R[A+3] and value R[A+4] and jumps by sBx.
	opRangeLoop

	// Captured locals (closures).
	opNewCell  // R[A] = a new cell holding R[A]
	opGetCell  // R[A] = cell(R[B])
	opSetCell  // cell(R[A]) = R[B]
	opGetUpval // R[A] = upvalue B
	opSetUpval // upvalue B = R[A]
	opClosure  // R[A] = closure of child proto Bx

	// Lists, dicts, indexing.
	opNewList    // R[A] = a list with capacity B
	opListAppend // append R[B..B+C-1] to the list R[A]
	opNewDict    // R[A] = a dict
	opGetIndex   // R[A] = R[B][RK[C]]
	opGetIndexOK // R[A], R[A+1] = R[B][RK[C]], present (dicts)
	opSetIndex   // R[A][RK[B]] = RK[C]
	opSlice      // R[A] = R[B][R[C]:R[C+1]], nil bounds omitted
	opUnpack     // spread the list R[A] into R[A], R[A+1], ...; top = end

	// Structs and host values.
	opNewStruct // R[A] = a new struct of type Bx
	opGetField  // R[A] = R[B].name C
	opSetField  // R[A].name C = RK[B]
	// opGetFieldInit is opGetField for an intermediate step of an
	// assignment target: on a dict a missing entry becomes a new dict.
	opGetFieldInit
	opMethod     // R[A+1] = R[B]; R[A] = method name C of R[B]
	opCopyStruct // R[A] = a copy of the struct R[A] (value receivers)
	opCheckType  // check R[A] against annotation Bx, converting int to float
	opAssert     // R[A].(T): fail unless R[A] has annotation Bx's type exactly
	opAssertOK   // R[A], R[A+1] = R[A].(T), ok: the zero of T and false on a miss

	// opCall calls R[A] with B arguments R[A+1..A+B] (B == argsVar: up to
	// the top set by the previous call). C says what to do with the
	// results, which land in R[A], R[A+1], ...: exactly C of them, all of
	// them (resultsVar, setting top), or any number, discarded
	// (resultsDiscard).
	opCall
	// opReturn returns B values R[A..A+B-1] (B == argsVar: up to top).
	opReturn

	numOpcodes
)

const (
	rkConst        = 128 // B, C >= rkConst name a constant
	maxRegisters   = rkConst
	argsVar        = 0xFF
	resultsVar     = 0xFF
	resultsDiscard = 0xFE
	maxBx          = 0xFFFF
	maxSBx         = 0x7FFF
)

func abc(op opcode, a, b, c int) instr {
	return instr(uint32(op) | uint32(a)<<8 | uint32(b)<<16 | uint32(c)<<24)
}

func abx(op opcode, a, bx int) instr {
	return instr(uint32(op) | uint32(a)<<8 | uint32(bx)<<16)
}

func asbx(op opcode, a, sbx int) instr {
	return abx(op, a, int(uint16(int16(sbx))))
}

func (i instr) op() opcode { return opcode(i) }
func (i instr) a() int     { return int(uint8(i >> 8)) }
func (i instr) b() int     { return int(uint8(i >> 16)) }
func (i instr) c() int     { return int(uint8(i >> 24)) }
func (i instr) bx() int    { return int(uint16(i >> 16)) }
func (i instr) sbx() int   { return int(int16(uint16(i >> 16))) }

var opNames = [numOpcodes]string{
	"MOVE", "LOADK", "LOADNIL", "LOADBOOL", "GETGLOBAL", "SETGLOBAL", "GETIMPORT", "SETIMPORT",
	"ADD", "SUB", "MUL", "DIV", "MOD", "BAND", "BOR", "BXOR", "ANDNOT", "SHL", "SHR",
	"NEG", "NOT", "BNOT", "CHECKBOOL",
	"EQ", "NE", "LT", "LE",
	"JMP", "JMPIF", "JMPIFNOT", "JMPIFREF", "JMPIFNIL", "RANGEINIT", "RANGELOOP",
	"NEWCELL", "GETCELL", "SETCELL", "GETUPVAL", "SETUPVAL", "CLOSURE",
	"NEWLIST", "LISTAPPEND", "NEWDICT", "GETINDEX", "GETINDEXOK", "SETINDEX", "SLICE", "UNPACK",
	"NEWSTRUCT", "GETFIELD", "SETFIELD", "GETFIELDINIT", "METHOD", "COPYSTRUCT", "CHECKTYPE", "ASSERT", "ASSERTOK",
	"CALL", "RETURN",
}

func (o opcode) String() string {
	if o < numOpcodes {
		return opNames[o]
	}
	return fmt.Sprintf("OP(%d)", o)
}
