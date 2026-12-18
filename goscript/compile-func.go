package goscript

import (
	"go/ast"
	"go/printer"
	"go/token"
	"strings"
	"unsafe"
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

	// parent is the enclosing function of a function literal.
	parent *funcState
	// captured are the locals (by declaring identifier) that a function
	// literal captures, from findCaptures; shared with nested literals.
	captured map[*ast.Ident]bool
	// upvalOf maps an enclosing function's local to this function's
	// upvalue index.
	upvalOf map[*symbol]int
	// nameRefs maps a program name id to its index in p.names.
	nameRefs map[int]int
}

// constKey identifies a constant in the pool, so equal constants share an
// entry. Strings compare by content.
type constKey struct {
	kind Kind
	p    unsafe.Pointer // heap constants (host functions) by identity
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

// fileAt returns the name of the file holding pos: one of the program's
// files ([CompileFiles]), or the first when pos is not valid.
func (c *compiler) fileAt(pos token.Pos) string {
	if pos.IsValid() {
		return c.fset.Position(pos).Filename
	}
	return c.file
}

func newFuncState(c *compiler, name string, parent *scope) *funcState {
	fs := &funcState{
		c:        c,
		p:        &proto{name: name, file: c.fileAt(c.funcPos)},
		consts:   map[constKey]int{},
		refs:     map[int]bool{},
		captured: map[*ast.Ident]bool{},
		upvalOf:  map[*symbol]int{},
		nameRefs: map[int]int{},
	}
	fs.sc = newScope(parent)
	fs.sc.fn = fs
	return fs
}

// lookup resolves name from the current scope outwards. A local of an
// enclosing function becomes an upvalue of this one.
func (fs *funcState) lookup(name string) *symbol {
	for s := fs.sc; s != nil; s = s.parent {
		sym, ok := s.names[name]
		if !ok {
			continue
		}
		if sym.kind == symLocal && s.fn != fs {
			if !sym.boxed {
				fs.c.d.errorf(fs.c.funcPos, "internal error: captured local %s is not boxed", name)
			}
			return &symbol{kind: symUpval, upval: fs.upvalIndex(sym, s.fn, name)}
		}
		return sym
	}
	return universe[name]
}

// upvalIndex returns the index of the upvalue that reaches local sym of the
// enclosing function owner, adding it (and the upvalues of the functions in
// between) on first use.
func (fs *funcState) upvalIndex(sym *symbol, owner *funcState, name string) int {
	if i, ok := fs.upvalOf[sym]; ok {
		return i
	}
	d := upvalDesc{name: name}
	if fs.parent == owner {
		d.fromParentLocal, d.index = true, sym.reg
	} else {
		d.index = fs.parent.upvalIndex(sym, owner, name)
	}
	i := len(fs.p.upvals)
	if i == 255 {
		fs.c.d.errorf(fs.c.funcPos, "function %s captures more than 255 variables", fs.p.name)
	}
	fs.p.upvals = append(fs.p.upvals, d)
	fs.upvalOf[sym] = i
	return i
}

// nameRef returns the operand that names a field or method: an index into
// p.names, which holds program-wide name ids.
func (fs *funcState) nameRef(name string) int {
	id := fs.c.nameID(name)
	if i, ok := fs.nameRefs[id]; ok {
		return i
	}
	i := len(fs.p.names)
	if i == 256 {
		fs.c.d.errorf(fs.c.funcPos, "function %s uses more than 256 field and method names", fs.p.name)
	}
	fs.p.names = append(fs.p.names, int32(id))
	fs.nameRefs[id] = i
	return i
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
	// An inline host value (an enum constant) is told apart from another
	// type's value with the same bits only by its type sentinel in p.
	if v.u&heapTag != 0 || key.kind == KindHost {
		key.p = v.p
	}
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

func (fs *funcState) openScope() {
	fs.sc = newScope(fs.sc)
	fs.sc.fn = fs
}
func (fs *funcState) closeScope(freeTo int) {
	fs.sc = fs.sc.parent
	fs.freeReg = freeTo
}

// declareLocal binds name to register reg in the current scope, which
// already holds the local's value. A local that a closure captures is boxed
// here: its register then holds the cell.
func (fs *funcState) declareLocal(id *ast.Ident, reg int) {
	if id.Name == "_" {
		return
	}
	if _, dup := fs.sc.names[id.Name]; dup {
		fs.c.d.errorf(id.Pos(), "%s redeclared in this block", id.Name)
	}
	fs.sc.names[id.Name] = fs.newLocal(id, reg)
}

// newLocal makes the symbol of a local declared by id in register reg,
// boxing it when it is captured.
func (fs *funcState) newLocal(id *ast.Ident, reg int) *symbol {
	sym := &symbol{kind: symLocal, reg: reg}
	if fs.captured[id] {
		sym.boxed = true
		fs.emit(abc(opNewCell, reg, 0, 0))
	}
	return sym
}

func exprString(e ast.Expr) string {
	var b strings.Builder
	printer.Fprint(&b, token.NewFileSet(), e)
	return b.String()
}
