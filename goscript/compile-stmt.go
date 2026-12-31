package goscript

import (
	"go/ast"
	"go/token"
	"slices"
)

// block compiles statements in the current scope.
func (fs *funcState) block(list []ast.Stmt) {
	for _, s := range list {
		fs.stmt(s)
	}
}

// scopedBlock compiles statements in a new scope; their locals are released
// at the end.
func (fs *funcState) scopedBlock(list []ast.Stmt) {
	mark := fs.freeReg
	fs.openScope()
	fs.block(list)
	fs.closeScope(mark)
}

func (fs *funcState) stmt(s ast.Stmt) {
	fs.setPos(s.Pos())
	if _, labeled := s.(*ast.LabeledStmt); !labeled && fs.pendingLabel != "" {
		switch s.(type) {
		case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt:
		default:
			fs.c.d.errorf(s.Pos(), "label %s must label a for or switch statement", fs.pendingLabel)
			fs.pendingLabel = ""
		}
	}
	switch s := s.(type) {
	case *ast.EmptyStmt:
	case *ast.BlockStmt:
		fs.scopedBlock(s.List)
	case *ast.ExprStmt:
		call, ok := ast.Unparen(s.X).(*ast.CallExpr)
		if !ok {
			fs.c.d.errorf(s.Pos(), "%s is not used", exprString(s.X))
			return
		}
		mark := fs.freeReg
		fs.call(call, resultsDiscard)
		fs.freeReg = mark
	case *ast.AssignStmt:
		fs.assignStmt(s)
	case *ast.IncDecStmt:
		op := opAdd
		if s.Tok == token.DEC {
			op = opSub
		}
		fs.opAssign(s.X, op, rkOne, s.TokPos)
	case *ast.DeclStmt:
		fs.declStmt(s.Decl.(*ast.GenDecl))
	case *ast.IfStmt:
		fs.ifStmt(s)
	case *ast.ForStmt:
		fs.forStmt(s)
	case *ast.RangeStmt:
		fs.rangeStmt(s)
	case *ast.SwitchStmt:
		fs.switchStmt(s)
	case *ast.BranchStmt:
		fs.branchStmt(s)
	case *ast.LabeledStmt:
		fs.pendingLabel, fs.pendingLabelPos = s.Label.Name, s.Label.Pos()
		fs.stmt(s.Stmt)
	case *ast.ReturnStmt:
		fs.returnStmt(s)
	default:
		fs.c.d.errorf(s.Pos(), "unsupported statement")
	}
}

// rkOne marks the constant 1 of ++ and --; opAssign turns it into an RK
// operand.
var rkOne = &ast.BasicLit{Kind: token.INT, Value: "1"}

// values evaluates rhs for n targets and returns the first of n
// consecutive registers holding the values: n expressions, or one call
// returning n results.
func (fs *funcState) values(rhs []ast.Expr, n int, pos token.Pos) (int, bool) {
	if len(rhs) == n {
		base := fs.freeReg
		for _, e := range rhs {
			fs.exprNew(e)
		}
		return base, true
	}
	if len(rhs) == 1 && n == 2 {
		if ta, ok := ast.Unparen(rhs[0]).(*ast.TypeAssertExpr); ok {
			// v, ok := x.(T)
			base := fs.alloc()
			fs.alloc()
			fs.expr(ta.X, base)
			fs.setPos(ta.Lparen)
			fs.emit(abx(opAssertOK, base, fs.assertIndex(ta.Type)))
			fs.freeReg = base + 2
			return base, true
		}
		if ix, ok := ast.Unparen(rhs[0]).(*ast.IndexExpr); ok {
			// v, ok := d[k]
			base := fs.alloc()
			fs.alloc()
			obj := fs.reg(ix.X)
			key := fs.rk(ix.Index)
			fs.setPos(ix.Lbrack)
			fs.emit(abc(opGetIndexOK, base, obj, key))
			fs.freeReg = base + 2
			return base, true
		}
	}
	if len(rhs) == 1 {
		if call, ok := ast.Unparen(rhs[0]).(*ast.CallExpr); ok {
			base := fs.call(call, n)
			for range n - 1 {
				fs.alloc()
			}
			return base, true
		}
	}
	fs.c.d.errorf(pos, "assignment mismatch: %d variables but %d values", n, len(rhs))
	return 0, false
}

func (fs *funcState) assignStmt(s *ast.AssignStmt) {
	if op, ok := arithOps[s.Tok]; ok {
		if len(s.Lhs) != 1 || len(s.Rhs) != 1 {
			fs.c.d.errorf(s.TokPos, "%s needs one operand on each side", s.Tok)
			return
		}
		fs.opAssign(s.Lhs[0], op, s.Rhs[0], s.TokPos)
		return
	}
	if s.Tok == token.DEFINE {
		fs.define(s.Lhs, s.Rhs, s.TokPos)
		return
	}
	mark := fs.freeReg
	defer func() { fs.freeReg = mark }()
	targets := make([]target, len(s.Lhs))
	for i, e := range s.Lhs {
		t, ok := fs.resolveTarget(e)
		if !ok {
			return
		}
		targets[i] = t
	}
	if len(targets) == 1 && len(s.Rhs) == 1 {
		fs.exprTo(targets[0], s.Rhs[0])
		return
	}
	// a, b = b, a: evaluate everything first, then assign.
	base, ok := fs.values(s.Rhs, len(targets), s.TokPos)
	if ok {
		for i, t := range targets {
			fs.store(t, base+i)
		}
	}
	fs.freeReg = mark
}

// define compiles :=. New names get fresh registers, bound only after the
// right side is evaluated, so `x := x + 1` in an inner block reads the
// outer x, as in Go.
func (fs *funcState) define(lhs, rhs []ast.Expr, pos token.Pos) {
	type slot struct {
		id  *ast.Ident
		t   target
		new bool
	}
	slots := make([]slot, len(lhs))
	anyNew := false
	for i, e := range lhs {
		id, ok := e.(*ast.Ident)
		if !ok {
			fs.c.d.errorf(e.Pos(), "non-name %s on left side of :=", exprString(e))
			return
		}
		switch sym, exists := fs.sc.names[id.Name]; {
		case id.Name == "_":
			slots[i] = slot{id: id, t: target{kind: targetBlank}}
		case exists && sym.kind == symLocal:
			slots[i] = slot{id: id, t: target{kind: targetSym, sym: sym}}
		default:
			// A fresh plain register; boxed (if captured) once it holds
			// its value.
			slots[i] = slot{id: id, t: target{kind: targetSym, sym: &symbol{kind: symLocal, reg: fs.alloc()}}, new: true}
			anyNew = true
		}
	}
	if !anyNew {
		fs.c.d.errorf(pos, "no new variables on left side of :=")
	}
	locals := fs.freeReg
	if len(slots) == 1 && len(rhs) == 1 {
		fs.exprTo(slots[0].t, rhs[0])
	} else if base, ok := fs.values(rhs, len(slots), pos); ok {
		for i, s := range slots {
			fs.store(s.t, base+i)
		}
	}
	fs.freeReg = locals
	for _, s := range slots {
		if s.new {
			fs.sc.names[s.id.Name] = fs.newLocal(s.id, s.t.sym.reg)
		}
	}
}

// opAssign compiles x op= y and x++ / x--.
func (fs *funcState) opAssign(lhs ast.Expr, op opcode, rhs ast.Expr, pos token.Pos) {
	mark := fs.freeReg
	defer func() { fs.freeReg = mark }()
	t, ok := fs.resolveTarget(lhs)
	if !ok {
		return
	}
	if t.kind == targetBlank {
		fs.c.d.errorf(lhs.Pos(), "cannot use _ as value")
		return
	}
	if t.isPlainLocal() {
		c := fs.rk(rhs)
		fs.setPos(pos)
		fs.emit(abc(op, t.sym.reg, t.sym.reg, c))
		return
	}
	r := fs.alloc()
	fs.load(t, r)
	c := fs.rk(rhs)
	fs.setPos(pos)
	fs.emit(abc(op, r, r, c))
	fs.store(t, r)
}

func (fs *funcState) declStmt(g *ast.GenDecl) {
	switch g.Tok {
	case token.CONST:
		fs.c.collectConsts(g, func(id *ast.Ident, sym *symbol) {
			if id.Name == "_" {
				return
			}
			if _, dup := fs.sc.names[id.Name]; dup {
				fs.c.d.errorf(id.Pos(), "%s redeclared in this block", id.Name)
			}
			// Evaluate now, in this scope: a local const may use the
			// locals' consts declared before it, not after.
			ce := constEval{d: fs.c.d, iota: sym.iota}
			if v, ok := ce.value(sym.constExpr, fs.sc); ok {
				sym.value = v
			} else {
				fs.c.d.errorf(sym.constExpr.Pos(), "%s is not a constant", exprString(sym.constExpr))
				return
			}
			fs.sc.names[id.Name] = sym
		})
	case token.VAR:
		for _, spec := range g.Specs {
			fs.varSpecLocal(spec.(*ast.ValueSpec))
		}
	}
}

// varSpecLocal declares the locals of `var a, b = ...` or `var a T`.
func (fs *funcState) varSpecLocal(vs *ast.ValueSpec) {
	base := fs.freeReg
	for range vs.Names {
		fs.alloc()
	}
	ann := fs.c.annotation(vs.Type)
	switch {
	case len(vs.Values) == 0:
		for i := range vs.Names {
			fs.zeroValue(base+i, ann)
		}
	case len(vs.Values) == len(vs.Names):
		for i, e := range vs.Values {
			fs.expr(e, base+i)
		}
	default:
		if vb, ok := fs.values(vs.Values, len(vs.Names), vs.Pos()); ok {
			for i := range vs.Names {
				fs.emit(abc(opMove, base+i, vb+i, 0))
			}
		}
	}
	fs.freeReg = base + len(vs.Names)
	for i, id := range vs.Names {
		if ann != nil && len(vs.Values) > 0 {
			fs.setPos(id.Pos())
			fs.emit(abx(opCheckType, base+i, fs.annotIndex(ann)))
		}
		fs.declareLocal(id, base+i)
	}
}

// zeroValue loads the starting value of `var x T` into dst: Go's zero for
// scalars, a new zero struct for a script struct type (so x.f = 1 works,
// as in Go) and the zero of a host type that has one ([Type.ZeroValue]),
// nil otherwise, including for a pointer type *T as in Go.
func (fs *funcState) zeroValue(dst int, ann *annotation) {
	if ann != nil && !ann.pointer {
		switch {
		case ann.kind == KindStruct:
			fs.emit(abx(opNewStruct, dst, fs.structIndex(ann.st)))
			return
		case ann.kind == KindHost && !ann.host.Inline && ann.host.ZeroValue && ann.host.newFunc != nil:
			// A heap value is shared by reference, so every var needs a new one.
			fs.callHostNew(ann.host, dst, nil)
			return
		}
	}
	fs.loadConst(dst, zeroOf(ann))
}

// structIndex returns st's index in the program's struct table.
func (fs *funcState) structIndex(st *structType) int {
	for i, s := range fs.c.prog.structs {
		if s == st {
			return i
		}
	}
	return 0
}

// varSpecGlobal compiles the initialization of one top-level var spec.
func (fs *funcState) varSpecGlobal(v *varSpec) {
	vs := v.spec
	fs.setPos(vs.Pos())
	mark := fs.freeReg
	defer func() { fs.freeReg = mark }()
	ann := fs.c.annotation(vs.Type)
	if len(vs.Values) == 0 {
		r := fs.alloc()
		for _, g := range v.globals {
			fs.zeroValue(r, ann)
			fs.emit(abx(opSetGlobal, r, g))
		}
		return
	}
	base, ok := fs.values(vs.Values, len(vs.Names), vs.Pos())
	if !ok {
		return
	}
	for i, g := range v.globals {
		if ann != nil {
			fs.emit(abx(opCheckType, base+i, fs.annotIndex(ann)))
		}
		fs.emit(abx(opSetGlobal, base+i, g))
	}
}

// condJump compiles a condition and a jump taken when it is false; it
// returns the jump to patch.
func (fs *funcState) condJump(cond ast.Expr) int {
	mark := fs.freeReg
	r := fs.reg(cond)
	fs.setPos(cond.Pos())
	j := fs.emitJump(opJmpIfNot, r)
	fs.freeReg = mark
	return j
}

func (fs *funcState) ifStmt(s *ast.IfStmt) {
	mark := fs.freeReg
	fs.openScope()
	if s.Init != nil {
		fs.stmt(s.Init)
	}
	jElse := fs.condJump(s.Cond)
	fs.scopedBlock(s.Body.List)
	if s.Else != nil {
		jEnd := fs.emitJump(opJmp, 0)
		fs.patchJump(jElse, fs.here())
		fs.stmt(s.Else)
		fs.patchJump(jEnd, fs.here())
	} else {
		fs.patchJump(jElse, fs.here())
	}
	fs.closeScope(mark)
}

func (fs *funcState) pushBranch(isLoop bool) *branchTarget {
	bt := &branchTarget{label: fs.pendingLabel, labelPos: fs.pendingLabelPos, isLoop: isLoop}
	fs.pendingLabel = ""
	fs.branches = append(fs.branches, bt)
	return bt
}

// popBranch patches the breaks of bt to end and its continues to cont.
func (fs *funcState) popBranch(bt *branchTarget, cont, end int) {
	for _, j := range bt.breaks {
		fs.patchJump(j, end)
	}
	for _, j := range bt.continues {
		fs.patchJump(j, cont)
	}
	fs.branches = fs.branches[:len(fs.branches)-1]
	if bt.label != "" && !bt.used {
		fs.c.d.errorf(bt.labelPos, "label %s defined and not used", bt.label)
	}
}

// jumpBack emits an unconditional jump to an earlier instruction.
func (fs *funcState) jumpBack(op opcode, a, target int) {
	j := fs.emitJump(op, a)
	fs.patchJump(j, target)
}

func (fs *funcState) forStmt(s *ast.ForStmt) {
	mark := fs.freeReg
	fs.openScope()
	bt := fs.pushBranch(true)
	if s.Init != nil {
		fs.stmt(s.Init)
	}
	top := fs.here()
	jExit := -1
	if s.Cond != nil {
		jExit = fs.condJump(s.Cond)
	}
	fs.scopedBlock(s.Body.List)
	cont := fs.here()
	// Each iteration has its own copy of the loop variables (Go 1.22): a
	// captured one moves to a fresh cell before the post statement, so a
	// closure made in this iteration keeps this iteration's value.
	var boxed []int
	for _, sym := range fs.sc.names {
		if sym.kind == symLocal && sym.boxed {
			boxed = append(boxed, sym.reg)
		}
	}
	slices.Sort(boxed) // map order is random; the code must not be
	for _, reg := range boxed {
		fs.emit(abc(opGetCell, reg, reg, 0))
		fs.emit(abc(opNewCell, reg, 0, 0))
	}
	if s.Post != nil {
		fs.stmt(s.Post)
	}
	fs.jumpBack(opJmp, 0, top)
	end := fs.here()
	if jExit >= 0 {
		fs.patchJump(jExit, end)
	}
	fs.popBranch(bt, cont, end)
	fs.closeScope(mark)
}

// rangeStmt compiles a range over an int, a string, a list or a dict.
// Five registers: the ranged value, two of iterator state, then the key and
// the value the body may change without affecting the iteration (as in Go).
func (fs *funcState) rangeStmt(s *ast.RangeStmt) {
	mark := fs.freeReg
	fs.openScope()
	bt := fs.pushBranch(true)
	a := fs.alloc()
	for range 4 {
		fs.alloc()
	}
	fs.expr(s.X, a)
	fs.setPos(s.For)
	fs.emit(abc(opRangeInit, a, 0, 0))
	jTest := fs.emitJump(opJmp, 0)
	body := fs.here()
	// The key and value are new variables each iteration (Go 1.22), so a
	// captured one gets a fresh cell here.
	vars := []ast.Expr{s.Key, s.Value}
	for i, e := range vars {
		if e == nil {
			continue
		}
		reg := a + 3 + i
		if s.Tok == token.DEFINE {
			if id, ok := e.(*ast.Ident); ok {
				fs.declareLocal(id, reg)
			}
		} else if t, ok := fs.resolveTarget(e); ok {
			fs.store(t, reg)
		}
	}
	fs.scopedBlock(s.Body.List)
	cont := fs.here()
	fs.patchJump(jTest, cont)
	fs.setPos(s.For)
	fs.jumpBack(opRangeLoop, a, body)
	end := fs.here()
	fs.popBranch(bt, cont, end)
	fs.closeScope(mark)
}

func (fs *funcState) switchStmt(s *ast.SwitchStmt) {
	mark := fs.freeReg
	fs.openScope()
	bt := fs.pushBranch(false)
	if s.Init != nil {
		fs.stmt(s.Init)
	}
	tag := -1
	if s.Tag != nil {
		tag = fs.alloc()
		fs.expr(s.Tag, tag)
	}
	clauses := s.Body.List
	matchJumps := make([][]int, len(clauses))
	def := -1
	for i, cl := range clauses {
		cc := cl.(*ast.CaseClause)
		if cc.List == nil {
			if def >= 0 {
				fs.c.d.errorf(cc.Pos(), "multiple defaults in switch")
			}
			def = i
			continue
		}
		for _, e := range cc.List {
			m := fs.freeReg
			var r int
			if tag >= 0 {
				r = fs.alloc()
				c := fs.rk(e)
				fs.setPos(e.Pos())
				fs.emit(abc(opEq, r, tag, c))
			} else {
				r = fs.reg(e)
				fs.setPos(e.Pos())
			}
			matchJumps[i] = append(matchJumps[i], fs.emitJump(opJmpIf, r))
			fs.freeReg = m
		}
	}
	jNoMatch := fs.emitJump(opJmp, 0)
	var ends []int
	for i, cl := range clauses {
		start := fs.here()
		for _, j := range matchJumps[i] {
			fs.patchJump(j, start)
		}
		if i == def {
			fs.patchJump(jNoMatch, start)
		}
		fs.scopedBlock(cl.(*ast.CaseClause).Body)
		ends = append(ends, fs.emitJump(opJmp, 0))
	}
	end := fs.here()
	if def < 0 {
		fs.patchJump(jNoMatch, end)
	}
	for _, j := range ends {
		fs.patchJump(j, end)
	}
	fs.popBranch(bt, end, end)
	fs.closeScope(mark)
}

func (fs *funcState) branchStmt(s *ast.BranchStmt) {
	isContinue := s.Tok == token.CONTINUE
	var bt *branchTarget
	for i := len(fs.branches) - 1; i >= 0; i-- {
		b := fs.branches[i]
		if s.Label != nil {
			if b.label == s.Label.Name {
				bt = b
				b.used = true
				break
			}
			continue
		}
		if !isContinue || b.isLoop {
			bt = b
			break
		}
	}
	switch {
	case bt == nil && s.Label != nil:
		fs.c.d.errorf(s.Pos(), "invalid %s label %s", s.Tok, s.Label.Name)
		return
	case bt == nil && isContinue:
		fs.c.d.errorf(s.Pos(), "continue is not in a loop")
		return
	case bt == nil:
		fs.c.d.errorf(s.Pos(), "break is not in a loop or switch")
		return
	case isContinue && !bt.isLoop:
		fs.c.d.errorf(s.Pos(), "invalid continue label %s", s.Label.Name)
		return
	}
	j := fs.emitJump(opJmp, 0)
	if isContinue {
		bt.continues = append(bt.continues, j)
	} else {
		bt.breaks = append(bt.breaks, j)
	}
}

func (fs *funcState) returnStmt(s *ast.ReturnStmt) {
	mark := fs.freeReg
	defer func() { fs.freeReg = mark }()
	switch n := len(s.Results); {
	case n == 0:
		fs.emit(abc(opReturn, 0, 0, 0))
	case n == 1:
		if call, ok := ast.Unparen(s.Results[0]).(*ast.CallExpr); ok && !fs.isBuiltin(call.Fun, builtinMaybe) {
			// return f(): all of f's results, however many.
			base := fs.call(call, resultsVar)
			fs.setPos(s.Pos())
			fs.emit(abc(opReturn, base, argsVar, 0))
			return
		}
		r := fs.reg(s.Results[0])
		fs.setPos(s.Pos())
		fs.emit(abc(opReturn, r, 1, 0))
	default:
		base := fs.freeReg
		for _, e := range s.Results {
			fs.exprNew(e)
		}
		fs.setPos(s.Pos())
		fs.emit(abc(opReturn, base, n, 0))
	}
}
