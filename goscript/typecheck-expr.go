package goscript

import (
	"go/ast"
	"go/constant"
	"go/token"
)

// assignOps maps x op= y to its operator.
var assignOps = map[token.Token]token.Token{
	token.ADD_ASSIGN: token.ADD, token.SUB_ASSIGN: token.SUB, token.MUL_ASSIGN: token.MUL,
	token.QUO_ASSIGN: token.QUO, token.REM_ASSIGN: token.REM, token.AND_ASSIGN: token.AND,
	token.OR_ASSIGN: token.OR, token.XOR_ASSIGN: token.XOR, token.AND_NOT_ASSIGN: token.AND_NOT,
	token.SHL_ASSIGN: token.SHL, token.SHR_ASSIGN: token.SHR,
}

// expr returns the type of a single-valued expression.
func (tc *checker) expr(e ast.Expr) sType {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return tc.expr(e.X)
	case *ast.BasicLit:
		switch e.Kind {
		case token.INT, token.CHAR:
			return sType{kind: KindInt, untyped: true}
		case token.FLOAT:
			return sType{kind: KindFloat, untyped: true}
		case token.STRING:
			return sType{kind: KindString, untyped: true}
		}
	case *ast.Ident:
		return tc.ident(e)
	case *ast.UnaryExpr:
		return tc.unary(e)
	case *ast.BinaryExpr:
		x, y := tc.expr(e.X), tc.expr(e.Y)
		return tc.binary(e.Op, x, y, e.OpPos)
	case *ast.CallExpr:
		results, known := tc.call(e)
		if known && len(results) > 0 {
			return results[0]
		}
	case *ast.FuncLit:
		return tc.funcLit(e)
	case *ast.CompositeLit:
		return tc.compositeLit(e)
	case *ast.IndexExpr:
		x := tc.expr(e.X)
		tc.expr(e.Index)
		if x.kind == KindString {
			return intType
		}
	case *ast.SliceExpr:
		x := tc.expr(e.X)
		for _, b := range []ast.Expr{e.Low, e.High} {
			if b != nil {
				tc.expr(b)
			}
		}
		if x.kind == KindList || x.kind == KindString {
			return sType{kind: x.kind}
		}
	case *ast.SelectorExpr:
		return tc.selector(e)
	case *ast.TypeAssertExpr:
		tc.expr(e.X)
		if e.Type != nil {
			return sTypeOf(tc.annotation(e.Type))
		}
	}
	return anyType
}

// exprMulti returns the result types of e, which may be a call with any
// number of results, and whether they are known.
func (tc *checker) exprMulti(e ast.Expr) ([]sType, bool) {
	if call, ok := ast.Unparen(e).(*ast.CallExpr); ok {
		return tc.call(call)
	}
	return []sType{tc.expr(e)}, true
}

func (tc *checker) ident(id *ast.Ident) sType {
	if t, ok := tc.local(id.Name); ok {
		return t
	}
	c := tc.c
	if sym := c.module.names[id.Name]; sym != nil {
		switch sym.kind {
		case symGlobal:
			if sym.isFunc {
				return sType{kind: KindFunc, sig: tc.funcs[id.Name]}
			}
			return tc.globals[sym.global]
		case symConst:
			return constType(sym.value)
		}
		return anyType
	}
	if sym := universe[id.Name]; sym != nil {
		switch sym.kind {
		case symNil:
			return nilType
		case symConst:
			return constType(sym.value)
		}
		return anyType
	}
	if env := c.env; env != nil {
		if f := env.funcs[id.Name]; f != nil {
			return sType{kind: KindFunc, sig: tc.hostFuncSig(id.Name)}
		}
		if v, ok := env.globals[id.Name]; ok {
			return sTypeOfValue(v)
		}
	}
	return anyType
}

// constType returns the type of a constant (any while unresolved).
func constType(v constant.Value) sType {
	if v == nil {
		return anyType
	}
	switch v.Kind() {
	case constant.Bool:
		return sType{kind: KindBool, untyped: true}
	case constant.Int:
		return sType{kind: KindInt, untyped: true}
	case constant.Float:
		return sType{kind: KindFloat, untyped: true}
	case constant.String:
		return sType{kind: KindString, untyped: true}
	}
	return anyType
}

// hostFuncSig returns the declared signature of host function name, or
// nil.
func (tc *checker) hostFuncSig(name string) *signature {
	s, ok := tc.c.env.sigs[name]
	if !ok {
		return nil
	}
	if sig := tc.hostSigs[name]; sig != nil {
		return sig
	}
	sig := hostSignature(name, s)
	tc.hostSigs[name] = sig
	return sig
}

// hostMethodSig returns the declared signature of method name of host type
// t, or nil.
func (tc *checker) hostMethodSig(t *Type, name string) *signature {
	s, ok := t.MethodTypes[name]
	if !ok {
		return nil
	}
	key := [2]any{t, name}
	if sig := tc.hostSigs[key]; sig != nil {
		return sig
	}
	sig := hostSignature(t.Name+"."+name, s)
	tc.hostSigs[key] = sig
	return sig
}

func (tc *checker) unary(e *ast.UnaryExpr) sType {
	if e.Op == token.AND {
		return tc.expr(e.X) // &T{...} is T{...}
	}
	x := tc.expr(e.X)
	if !x.known() {
		return anyType
	}
	switch e.Op {
	case token.NOT:
		if x.kind != KindBool {
			tc.c.d.errorf(e.OpPos, "operator ! not defined on %s", x)
		}
		return boolType
	case token.SUB, token.ADD:
		if x.kind == KindHost {
			return anyType
		}
		if !x.numeric() {
			tc.c.d.errorf(e.OpPos, "operator %s not defined on %s", e.Op, x)
			return anyType
		}
		return x
	case token.XOR:
		if x.kind != KindInt {
			tc.c.d.errorf(e.OpPos, "operator ^ not defined on %s", x)
		}
		return intType
	}
	return anyType
}

// binary returns the type of x op y and reports operands that the VM
// would refuse (see arith).
func (tc *checker) binary(op token.Token, x, y sType, pos token.Pos) sType {
	switch op {
	case token.EQL, token.NEQ:
		return boolType
	case token.LSS, token.LEQ, token.GTR, token.GEQ:
		ordered := (x.numeric() && y.numeric()) || (x.kind == KindString && y.kind == KindString)
		if x.known() && y.known() && x.kind != KindHost && y.kind != KindHost && !ordered {
			tc.c.d.errorf(pos, "cannot compare %s %s %s", x, op, y)
		}
		return boolType
	case token.LAND, token.LOR:
		for _, t := range []sType{x, y} {
			if t.known() && t.kind != KindBool {
				tc.c.d.errorf(pos, "operator && or || needs bool operands, got %s", t)
			}
		}
		return boolType
	}
	if x.isNil || y.isNil {
		tc.c.d.errorf(pos, "operator %s not defined on %s and %s", op, x, y)
		return anyType
	}
	if !x.known() || !y.known() || x.kind == KindHost || y.kind == KindHost {
		return anyType
	}
	untyped := x.untyped && y.untyped
	switch {
	case x.kind == KindInt && y.kind == KindInt:
		return sType{kind: KindInt, untyped: untyped}
	case x.kind == KindString && y.kind == KindString && op == token.ADD:
		return sType{kind: KindString, untyped: untyped}
	case x.numeric() && y.numeric():
		switch op {
		case token.ADD, token.SUB, token.MUL, token.QUO:
			return sType{kind: KindFloat, untyped: untyped}
		case token.REM:
			tc.c.d.errorf(pos, "operator %% not defined on float")
		default:
			tc.c.d.errorf(pos, "operator %s needs int operands, got %s and %s", op, x, y)
		}
		return anyType
	}
	tc.c.d.errorf(pos, "operator %s not defined on %s and %s", op, x, y)
	return anyType
}

// selector returns the type of x.f: a namespace member, an import
// member, or a field of a value.
func (tc *checker) selector(e *ast.SelectorExpr) sType {
	c := tc.c
	if ns := tc.namespaceOf(e); ns != "" {
		full := ns + "." + e.Sel.Name
		if c.env.funcs[full] != nil {
			return sType{kind: KindFunc, sig: tc.hostFuncSig(full)}
		}
		if v, ok := c.env.globals[full]; ok {
			return sTypeOfValue(v)
		}
		return anyType
	}
	if tc.isPackage(e.X) {
		return anyType
	}
	obj, name := e.X, e.Sel.Name
	if inner, ok := ast.Unparen(e.X).(*ast.SelectorExpr); ok && c.isGroup(inner.Sel.Name) && tc.namespaceOf(inner) == "" {
		obj, name = inner.X, inner.Sel.Name+"."+e.Sel.Name // x.g.N is one field
	} else if c.isGroup(name) {
		// x.g alone: an entry of a dict, else a group without its member.
		if x := tc.expr(e.X); x.known() && x.kind != KindDict {
			tc.c.d.errorf(e.Sel.Pos(), "use of group %s without a member", name)
		}
		return anyType
	}
	if tc.typeName(obj) {
		return anyType // comp.Transform.Pos: a field path of a type
	}
	return tc.field(e, tc.expr(obj), name)
}

// field returns the type of field name of a value of type x, reporting a
// name x does not have. On a dict, a field is an entry (any); on a value
// of unknown type it is looked up at run time.
func (tc *checker) field(e *ast.SelectorExpr, x sType, name string) sType {
	if !x.known() || x.kind == KindDict {
		return anyType
	}
	switch x.kind {
	case KindStruct:
		if i := slotOf(x.st, name); i >= 0 {
			return sTypeOf(x.st.fields[i].typ)
		}
		if sig := tc.methods[x.st][name]; sig != nil {
			return sType{kind: KindFunc, sig: sig}
		}
	case KindHost:
		if f, ok := x.host.Fields[name]; ok {
			return sTypeOfValueType(f.Type)
		}
		if _, ok := x.host.Methods[name]; ok {
			return sType{kind: KindFunc, sig: tc.hostMethodSig(x.host, name)}
		}
		if x.host.Select != nil {
			return anyType
		}
	}
	what := "field"
	if e == tc.callee {
		what = "method"
	}
	tc.c.d.errorf(e.Sel.Pos(), "%s has no %s %s", x, what, name)
	return anyType
}

// namespaceOf mirrors funcState.namespaceOf with the checker's locals.
func (tc *checker) namespaceOf(sel *ast.SelectorExpr) string {
	env := tc.c.env
	if env == nil {
		return ""
	}
	switch x := sel.X.(type) {
	case *ast.Ident:
		if _, isLocal := tc.local(x.Name); !isLocal {
			if sym := tc.c.module.names[x.Name]; sym != nil && sym.kind == symNamespace {
				return sym.ns
			}
		}
		if env.namespaces[x.Name] && !tc.shadowed(x.Name) {
			return x.Name
		}
	case *ast.SelectorExpr:
		if outer := tc.namespaceOf(x); outer != "" {
			if ns := outer + "." + x.Sel.Name; env.namespaces[ns] {
				return ns
			}
		}
	}
	return ""
}

// shadowed reports whether name is a script name: a local, a top-level
// declaration or an import.
func (tc *checker) shadowed(name string) bool {
	if _, ok := tc.local(name); ok {
		return true
	}
	return tc.c.module.names[name] != nil
}

// isPackage reports whether x names an import.
func (tc *checker) isPackage(x ast.Expr) bool {
	id, ok := ast.Unparen(x).(*ast.Ident)
	if !ok {
		return false
	}
	if _, isLocal := tc.local(id.Name); isLocal {
		return false
	}
	sym := tc.c.module.names[id.Name]
	return sym != nil && sym.kind == symPackage
}

// typeName reports whether x names a type (a host type or a script struct
// type) rather than a value.
func (tc *checker) typeName(x ast.Expr) bool {
	switch x := ast.Unparen(x).(type) {
	case *ast.Ident:
		if tc.shadowed(x.Name) {
			sym := tc.c.module.names[x.Name]
			return sym != nil && sym.kind == symType
		}
		return tc.c.env != nil && tc.c.env.types[x.Name] != nil
	case *ast.SelectorExpr:
		if ns := tc.namespaceOf(x); ns != "" {
			return tc.c.env.types[ns+"."+x.Sel.Name] != nil
		}
	}
	return false
}

// call checks a call and returns its result types, and whether they are
// known.
func (tc *checker) call(e *ast.CallExpr) ([]sType, bool) {
	if id, ok := ast.Unparen(e.Fun).(*ast.Ident); ok && !tc.shadowed(id.Name) {
		if sym := universe[id.Name]; sym != nil && sym.kind == symBuiltin {
			return tc.builtinCall(sym.builtin, e)
		}
	}
	sel, _ := ast.Unparen(e.Fun).(*ast.SelectorExpr)
	outer := tc.callee
	tc.callee = sel
	fn := tc.expr(e.Fun)
	tc.callee = outer
	sig := fn.sig
	if fn.known() && fn.kind != KindFunc && fn.kind != KindHost { // a host value may be callable
		if sel != nil && tc.c.methodNames[sel.Sel.Name] {
			tc.c.d.errorf(sel.Sel.Pos(), "%s is a field, not a method", sel.Sel.Name)
		} else {
			tc.c.d.errorf(e.Lparen, "cannot call non-function %s", fn)
		}
	}
	tc.args(e, sig)
	if sig == nil || !sig.known {
		return nil, false
	}
	return sig.results, true
}

// args checks the arguments of a call of sig (nil: unknown).
func (tc *checker) args(e *ast.CallExpr, sig *signature) {
	if len(e.Args) == 1 && !e.Ellipsis.IsValid() {
		if inner, ok := ast.Unparen(e.Args[0]).(*ast.CallExpr); ok {
			// f(g()): g's results are the arguments.
			results, known := tc.call(inner)
			if sig != nil && known {
				tc.argTypes(e, sig, results, nil)
			}
			return
		}
	}
	types := make([]sType, len(e.Args))
	for i, a := range e.Args {
		types[i] = tc.expr(a)
	}
	if sig == nil || e.Ellipsis.IsValid() {
		return
	}
	tc.argTypes(e, sig, types, e.Args)
}

// argTypes checks argument types against sig; args gives positions (nil:
// all at the call).
func (tc *checker) argTypes(e *ast.CallExpr, sig *signature, types []sType, args []ast.Expr) {
	n := len(sig.params)
	switch {
	case sig.variadic && len(types) < n-1:
		tc.c.d.errorf(e.Lparen, "%s takes at least %d arguments, got %d", sig.name, n-1, len(types))
		return
	case !sig.variadic && len(types) != n:
		tc.c.d.errorf(e.Lparen, "%s takes %d arguments, got %d", sig.name, n, len(types))
		return
	}
	for i, t := range types {
		want := sig.params[min(i, n-1)]
		pos := e.Lparen
		if args != nil {
			pos = args[i].Pos()
		}
		tc.assignable(t, want, pos, "argument to "+sig.name)
	}
}

// builtinCall checks a builtin call and returns its result type.
func (tc *checker) builtinCall(id builtinID, e *ast.CallExpr) ([]sType, bool) {
	types := make([]sType, len(e.Args))
	for i, a := range e.Args {
		types[i] = tc.expr(a)
	}
	one := func(t sType) ([]sType, bool) { return []sType{t}, true }
	arg := anyType
	if len(types) == 1 {
		arg = types[0]
	}
	switch id {
	case builtinLen:
		switch arg.kind {
		case KindBool, KindInt, KindFloat, KindStruct, KindFunc:
			tc.c.d.errorf(e.Args[0].Pos(), "invalid argument for len: %s", arg)
		}
		return one(intType)
	case builtinInt, builtinFloat:
		if arg.known() && !arg.numeric() {
			tc.c.d.errorf(e.Args[0].Pos(), "cannot convert %s to %s", arg, id)
		}
		if id == builtinInt {
			return one(intType)
		}
		return one(floatType)
	case builtinString:
		return one(stringType)
	case builtinAppend:
		return one(listType)
	case builtinAbs:
		if len(types) == 1 && types[0].numeric() {
			return one(types[0].typed())
		}
	case builtinMin, builtinMax:
		result := intType
		for _, t := range types {
			switch {
			case !t.known():
				return one(anyType)
			case t.kind == KindFloat:
				result = floatType
			case t.kind != KindInt:
				return one(anyType)
			}
		}
		return one(result)
	case builtinPrint, builtinDelete, builtinPanic:
		return []sType{}, true
	case builtinMaybe:
		// nil when the chain breaks: a reference type keeps its type,
		// a scalar would be a lie.
		switch arg.kind {
		case KindList, KindDict, KindFunc, KindStruct:
			return one(arg.typed())
		case KindHost:
			if !arg.host.Inline {
				return one(arg)
			}
		}
	}
	return one(anyType)
}

// funcLit checks a function literal and returns its type.
func (tc *checker) funcLit(e *ast.FuncLit) sType {
	sig := tc.funcSig("func literal", e.Type, nil)
	tc.openScope()
	tc.body(sig, e.Type, e.Body)
	tc.closeScope()
	return sType{kind: KindFunc, sig: sig}
}

// compositeLit checks list{...}, dict{...}, T{...} and host literals.
func (tc *checker) compositeLit(e *ast.CompositeLit) sType {
	if id, ok := e.Type.(*ast.Ident); ok && !tc.shadowed(id.Name) {
		switch id.Name {
		case "list":
			tc.elems(e)
			return listType
		case "dict":
			tc.elems(e)
			return dictType
		}
	}
	if id, ok := e.Type.(*ast.Ident); ok {
		if _, isLocal := tc.local(id.Name); !isLocal {
			if sym := tc.c.module.names[id.Name]; sym != nil && sym.kind == symType {
				tc.structLit(e, sym.st)
				return sType{kind: KindStruct, st: sym.st}
			}
		}
	}
	if t := tc.hostLitType(e.Type); t != nil {
		for _, el := range e.Elts {
			kv, ok := el.(*ast.KeyValueExpr)
			if !ok {
				tc.expr(el)
				continue
			}
			v := tc.expr(kv.Value)
			if key, ok := kv.Key.(*ast.Ident); ok {
				if f, ok := t.Fields[key.Name]; ok {
					tc.assignable(v, sTypeOfValueType(f.Type), kv.Value.Pos(), "field "+t.Name+"."+key.Name)
				}
			}
		}
		return sType{kind: KindHost, host: t}
	}
	tc.elems(e)
	return anyType
}

// elems checks the elements of a list or dict literal.
func (tc *checker) elems(e *ast.CompositeLit) {
	for _, el := range e.Elts {
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			tc.expr(kv.Key)
			tc.expr(kv.Value)
			continue
		}
		tc.expr(el)
	}
}

// structLit checks the field values of a script struct literal.
func (tc *checker) structLit(e *ast.CompositeLit, st *structType) {
	for i, el := range e.Elts {
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			v := tc.expr(kv.Value)
			if key, ok := kv.Key.(*ast.Ident); ok {
				if slot := slotOf(st, key.Name); slot >= 0 {
					tc.assignable(v, sTypeOf(st.fields[slot].typ), kv.Value.Pos(), "field "+st.name+"."+key.Name)
				}
			}
			continue
		}
		v := tc.expr(el)
		if i < len(st.fields) {
			tc.assignable(v, sTypeOf(st.fields[i].typ), el.Pos(), "field "+st.name+"."+st.fields[i].name)
		}
	}
}

// hostLitType returns the host type a composite literal's type names, or
// nil.
func (tc *checker) hostLitType(t ast.Expr) *Type {
	env := tc.c.env
	if env == nil {
		return nil
	}
	switch t := t.(type) {
	case *ast.Ident:
		if !tc.shadowed(t.Name) {
			return env.types[t.Name]
		}
	case *ast.SelectorExpr:
		if ns := tc.namespaceOf(t); ns != "" {
			return env.types[ns+"."+t.Sel.Name]
		}
	}
	return nil
}
