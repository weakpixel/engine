package goscript

import (
	"go/ast"
	"go/printer"
	"go/token"
	"strings"
)

// funcState is the compiler's state for one function (or for the module's
// initializer): its proto under construction, its scopes, its registers.
//
// Registers are allocated like a stack: locals take the next free register
// when declared and keep it until their block ends; temporaries go above
// them and are released when the expression or statement is done. A
// function's frame size is the highest register used.
type funcState struct {
	c       *compiler
	p       *proto
	sc      *scope
	freeReg int
	pos     uint32 // position stamped on emitted instructions

	consts map[constKey]int
	// refs collects the globals this function reads or calls, for the
	// initialization order of top-level vars.
	refs map[int]bool
	// branches is the stack of enclosing loops and switches, innermost
	// last, for break and continue.
	branches []*branchTarget
	// pendingLabel is the label of a LabeledStmt, consumed by the loop or
	// switch it labels.
	pendingLabel    string
	pendingLabelPos token.Pos
	tooMany         bool // the register limit was hit and reported
}

// constKey identifies a constant in the pool, so equal constants share an
// entry. Strings compare by content.
type constKey struct {
	kind Kind
	u    uint64
	s    string
}

// branchTarget is a loop or switch that break (and, for loops, continue)
// can leave.
type branchTarget struct {
	label     string
	labelPos  token.Pos
	used      bool // a break or continue names label
	isLoop    bool
	breaks    []int // jumps to patch to the end
	continues []int // jumps to patch to the continue point
}

func newFuncState(c *compiler, name string, parent *scope) *funcState {
	return &funcState{
		c:      c,
		p:      &proto{name: name, file: c.file},
		sc:     newScope(parent),
		consts: map[constKey]int{},
		refs:   map[int]bool{},
	}
}

func (fs *funcState) setPos(pos token.Pos) {
	if !pos.IsValid() {
		return
	}
	p := fs.c.fset.Position(pos)
	fs.pos = packPos(p.Line, p.Column)
}

func (fs *funcState) emit(i instr) int {
	fs.p.code = append(fs.p.code, i)
	fs.p.pos = append(fs.p.pos, fs.pos)
	return len(fs.p.code) - 1
}

// emitJump emits a jump with a placeholder offset and returns its index for
// patchJump.
func (fs *funcState) emitJump(op opcode, a int) int { return fs.emit(asbx(op, a, 0)) }

// patchJump makes the jump at index j land on target.
func (fs *funcState) patchJump(j, target int) {
	off := target - (j + 1)
	if off > maxSBx || off < -maxSBx-1 {
		fs.c.d.errorf(fs.c.funcPos, "function %s is too large: a jump spans more than %d instructions", fs.p.name, maxSBx)
		return
	}
	i := fs.p.code[j]
	fs.p.code[j] = asbx(i.op(), i.a(), off)
}

func (fs *funcState) here() int { return len(fs.p.code) }

// alloc reserves the next register.
func (fs *funcState) alloc() int {
	r := fs.freeReg
	fs.freeReg++
	if fs.freeReg > maxRegisters {
		if !fs.tooMany {
			fs.c.d.errorf(fs.c.funcPos, "function %s needs more than %d registers (locals and temporaries)", fs.p.name, maxRegisters)
			fs.tooMany = true
		}
		fs.freeReg = maxRegisters
		return maxRegisters - 1
	}
	if fs.freeReg > fs.p.registers {
		fs.p.registers = fs.freeReg
	}
	return r
}

// constIndex returns v's index in the constant pool.
func (fs *funcState) constIndex(v Value) int {
	key := constKey{kind: v.kind(), u: v.u}
	if key.kind == KindString {
		key = constKey{kind: KindString, s: v.str()}
	}
	if i, ok := fs.consts[key]; ok {
		return i
	}
	i := len(fs.p.consts)
	if i > maxBx {
		fs.c.d.errorf(fs.c.funcPos, "function %s has more than %d constants", fs.p.name, maxBx+1)
		return 0
	}
	fs.p.consts = append(fs.p.consts, v)
	fs.consts[key] = i
	return i
}

func (fs *funcState) openScope() { fs.sc = newScope(fs.sc) }
func (fs *funcState) closeScope(freeTo int) {
	fs.sc = fs.sc.parent
	fs.freeReg = freeTo
}

// declareLocal binds name to register reg in the current scope.
func (fs *funcState) declareLocal(id *ast.Ident, reg int) {
	if id.Name == "_" {
		return
	}
	if _, dup := fs.sc.names[id.Name]; dup {
		fs.c.d.errorf(id.Pos(), "%s redeclared in this block", id.Name)
	}
	fs.sc.names[id.Name] = &symbol{kind: symLocal, reg: reg}
}

func exprString(e ast.Expr) string {
	var b strings.Builder
	printer.Fprint(&b, token.NewFileSet(), e)
	return b.String()
}
