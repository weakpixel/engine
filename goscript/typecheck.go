package goscript

import (
	"go/ast"
	"go/token"
)

// The type checker is a pass of its own, after the declarations are
// collected and before code is generated. It gives every expression a
// static type where one is known and reports the uses that cannot work:
// a field the type does not have, a value that does not fit a typed
// variable, field, parameter or result, an operator its operands do not
// support. Where a type is not known (any: an unannotated parameter, a
// list item, a dict entry) it checks nothing, and the VM checks at run
// time as before. It reports errors only; the code it lets through is
// generated exactly as without it.

// sType is the static type of an expression. The zero sType is any.
type sType struct {
	kind Kind        // KindNil (and not isNil): any
	st   *structType // KindStruct
	host *Type       // KindHost
	sig  *signature  // KindFunc, when the function is known
	// isNil marks the nil literal, which fits every reference type.
	isNil bool
	// untyped marks a constant without a type of its own (1, 2.5, "s",
	// a const): an untyped int also fits a float.
	untyped bool
}

// signature is the static type of a function.
type signature struct {
	name   string // for messages: "f", "T.M", "sound.Play"
	params []sType
	// variadic: the last param is the type of every extra argument.
	variadic bool
	// results is nil when unknown: a script function without declared
	// results may return anything.
	results []sType
	known   bool // results are declared
}

var (
	anyType    = sType{}
	nilType    = sType{isNil: true}
	boolType   = sType{kind: KindBool}
	intType    = sType{kind: KindInt}
	floatType  = sType{kind: KindFloat}
	stringType = sType{kind: KindString}
	listType   = sType{kind: KindList}
	dictType   = sType{kind: KindDict}
)

func (t sType) known() bool { return t.kind != KindNil && !t.isNil }

// typed returns t as the type a variable gets from it: a constant's
// default type, and any for nil.
func (t sType) typed() sType {
	if t.isNil {
		return anyType
	}
	t.untyped = false
	return t
}

func (t sType) numeric() bool { return t.kind == KindInt || t.kind == KindFloat }

// String names t in messages as scripts write it.
func (t sType) String() string {
	switch {
	case t.isNil:
		return "nil"
	case t.kind == KindStruct:
		return t.st.name
	case t.kind == KindHost:
		return t.host.Name
	case t.kind == KindNil:
		return "any"
	}
	return t.kind.String()
}

// sTypeOf converts an annotation (nil: any).
func sTypeOf(a *annotation) sType {
	if a == nil {
		return anyType
	}
	return sType{kind: a.kind, st: a.st, host: a.host}
}

// sTypeOfValueType converts a host's declared type.
func sTypeOfValueType(v ValueType) sType {
	if v.Host != nil {
		return sType{kind: KindHost, host: v.Host}
	}
	switch v.Kind {
	case KindBool, KindInt, KindFloat, KindString, KindList, KindDict, KindFunc:
		return sType{kind: v.Kind}
	}
	return anyType
}

// sTypeOfValue returns the static type of a value known when compiling, a
// host global.
func sTypeOfValue(v Value) sType {
	switch k := v.Kind(); k {
	case KindBool, KindInt, KindFloat, KindString, KindList, KindDict:
		return sType{kind: k}
	case KindHost:
		return sType{kind: KindHost, host: hostTypeOf(v)}
	}
	return anyType
}

// hostSignature converts a host's signature.
func hostSignature(name string, s Signature) *signature {
	sig := &signature{name: name, variadic: s.Variadic, known: true}
	for _, p := range s.Params {
		sig.params = append(sig.params, sTypeOfValueType(p))
	}
	for _, r := range s.Results {
		sig.results = append(sig.results, sTypeOfValueType(r))
	}
	return sig
}

// fits reports whether a value of type src can be stored where dst is
// expected, following the run-time checks of annotations: an int fits a
// float (the VM converts it), nil fits every reference type, and anything
// unknown fits.
func fits(src, dst sType) bool {
	if !dst.known() || (!src.known() && !src.isNil) {
		return true
	}
	if src.isNil {
		switch dst.kind {
		case KindList, KindDict, KindFunc, KindStruct:
			return true
		case KindHost:
			return !dst.host.Inline
		}
		return false
	}
	switch dst.kind {
	case KindFloat:
		return src.numeric()
	case KindStruct:
		return src.kind == KindStruct && src.st == dst.st
	case KindHost:
		return src.kind == KindHost && src.host == dst.host
	}
	return src.kind == dst.kind
}

// checker is the type checker's state for one program.
type checker struct {
	c *compiler
	// globals are the static types of the top-level vars, by global
	// index; funcs the signatures of top-level funcs by name.
	globals map[int]sType
	funcs   map[string]*signature
	// methods are the signatures of script methods: type, then name.
	methods map[*structType]map[string]*signature
	// hostSigs caches the signatures of host functions and methods.
	hostSigs map[any]*signature
	sc       *tscope
	// fn is the function being checked, for return statements.
	fn *signature
	// callee is the selector being called, for messages.
	callee *ast.SelectorExpr
}

// tscope is one block of the checker's local names.
type tscope struct {
	parent *tscope
	names  map[string]sType
}

// typecheck checks the program's function bodies and top-level var
// initializers. It records the selectors whose receiver type it knows in
// c.typedSel, so the compiler does not report them again.
func (c *compiler) typecheck(file *ast.File) {
	tc := &checker{
		c:        c,
		globals:  map[int]sType{},
		funcs:    map[string]*signature{},
		methods:  map[*structType]map[string]*signature{},
		hostSigs: map[any]*signature{},
	}
	tc.declare(file)
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			tc.funcDecl(decl)
		case *ast.GenDecl:
			if decl.Tok == token.VAR {
				tc.sc = nil
				for _, spec := range decl.Specs {
					tc.globalVar(spec.(*ast.ValueSpec))
				}
			}
		}
	}
}

// declare records the types of the top-level vars and the signatures of
// the top-level funcs and methods.
func (tc *checker) declare(file *ast.File) {
	c := tc.c
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			if decl.Recv != nil {
				st := c.recvType(decl)
				if st == nil {
					continue
				}
				if tc.methods[st] == nil {
					tc.methods[st] = map[string]*signature{}
				}
				tc.methods[st][decl.Name.Name] = tc.funcSig(st.name+"."+decl.Name.Name, decl.Type, nil)
				continue
			}
			tc.funcs[decl.Name.Name] = tc.funcSig(decl.Name.Name, decl.Type, tc.hookParams(decl.Name.Name))
		case *ast.GenDecl:
			if decl.Tok != token.VAR {
				continue
			}
			for _, spec := range decl.Specs {
				vs := spec.(*ast.ValueSpec)
				if vs.Type == nil {
					// An unannotated top-level var stays any: the
					// exported ones are parameters whose values come
					// from the host.
					continue
				}
				t := sTypeOf(tc.annotation(vs.Type))
				for _, id := range vs.Names {
					if sym := c.module.names[id.Name]; sym != nil && sym.kind == symGlobal {
						tc.globals[sym.global] = t
					}
				}
			}
		}
	}
}

// annotation resolves an annotation without reporting errors (the
// compiler reports them).
func (tc *checker) annotation(t ast.Expr) *annotation {
	d := tc.c.d
	saved := len(d.errs)
	a := tc.c.annotation(t)
	d.errs = d.errs[:saved]
	return a
}

// hookParams returns the parameter types the host declared for a
// top-level function name of this program's package ([Env.Hook]).
func (tc *checker) hookParams(name string) []ValueType {
	if env := tc.c.env; env != nil {
		return env.hooks[tc.c.prog.pkg][name]
	}
	return nil
}

// funcSig builds the signature of a function from its declaration; hook
// gives the types of parameters written without one.
func (tc *checker) funcSig(name string, ft *ast.FuncType, hook []ValueType) *signature {
	sig := &signature{name: name}
	i := 0
	for _, field := range ft.Params.List {
		typ := field.Type
		n := len(field.Names)
		if field.Names == nil {
			typ, n = nil, 1 // (a, b): names parsed as types
		}
		if ell, ok := typ.(*ast.Ellipsis); ok {
			sig.variadic = true
			typ = ell.Elt
		}
		t := sTypeOf(tc.annotation(typ))
		for range n {
			pt := t
			if typ == nil && i < len(hook) {
				pt = sTypeOfValueType(hook[i])
			}
			sig.params = append(sig.params, pt)
			i++
		}
	}
	if ft.Results != nil {
		sig.known = true
		sig.results = []sType{}
		for _, field := range ft.Results.List {
			t := sTypeOf(tc.annotation(field.Type))
			for range max(1, len(field.Names)) {
				sig.results = append(sig.results, t)
			}
		}
	}
	return sig
}

// openScope and closeScope bracket a block of locals.
func (tc *checker) openScope() { tc.sc = &tscope{parent: tc.sc, names: map[string]sType{}} }

func (tc *checker) closeScope() { tc.sc = tc.sc.parent }

// declareLocal gives a new local name its type.
func (tc *checker) declareLocal(id *ast.Ident, t sType) {
	if id.Name != "_" && tc.sc != nil {
		tc.sc.names[id.Name] = t
	}
}

// local returns the type of a local name and true, or false when name is
// not a local of the function being checked or an enclosing one.
func (tc *checker) local(name string) (sType, bool) {
	for s := tc.sc; s != nil; s = s.parent {
		if t, ok := s.names[name]; ok {
			return t, true
		}
	}
	return anyType, false
}

// funcDecl checks a top-level function or method.
func (tc *checker) funcDecl(fd *ast.FuncDecl) {
	if fd.Body == nil {
		return
	}
	var sig *signature
	tc.sc = nil
	tc.openScope()
	if fd.Recv != nil {
		st := tc.c.recvType(fd)
		if st == nil {
			return
		}
		sig = tc.methods[st][fd.Name.Name]
		if names := fd.Recv.List[0].Names; len(names) > 0 {
			tc.declareLocal(names[0], sType{kind: KindStruct, st: st})
		}
	} else {
		sig = tc.funcs[fd.Name.Name]
		if fd.Name.Name == "init" {
			sig = &signature{name: "init", known: true, results: []sType{}}
		}
		tc.checkHook(fd)
	}
	tc.body(sig, fd.Type, fd.Body)
	tc.sc = nil
}

// checkHook reports a parameter whose written type is not the one the host
// declared for the hook.
func (tc *checker) checkHook(fd *ast.FuncDecl) {
	hook := tc.hookParams(fd.Name.Name)
	if hook == nil {
		return
	}
	i := 0
	for _, field := range fd.Type.Params.List {
		if field.Names == nil {
			i++
			continue
		}
		t := sTypeOf(tc.annotation(field.Type))
		for range field.Names {
			if i < len(hook) {
				want := sTypeOfValueType(hook[i])
				if want.known() && t.known() && (t.kind != want.kind || t.st != want.st || t.host != want.host) {
					tc.c.d.errorf(field.Type.Pos(), "parameter %d of %s is %s, not %s", i+1, fd.Name.Name, want, t)
				}
			}
			i++
		}
	}
}

// body checks a function's body with its parameters declared.
func (tc *checker) body(sig *signature, ft *ast.FuncType, body *ast.BlockStmt) {
	outer := tc.fn
	tc.fn = sig
	i := 0
	for _, field := range ft.Params.List {
		names := field.Names
		if names == nil {
			id, ok := field.Type.(*ast.Ident)
			if !ok {
				continue
			}
			names = []*ast.Ident{id}
		}
		_, variadic := field.Type.(*ast.Ellipsis)
		for _, id := range names {
			t := anyType
			if i < len(sig.params) {
				t = sig.params[i]
			}
			if variadic {
				t = listType
			}
			tc.declareLocal(id, t)
			i++
		}
	}
	tc.stmts(body.List)
	tc.fn = outer
}

// globalVar checks a top-level var's initializer against its annotation.
func (tc *checker) globalVar(vs *ast.ValueSpec) {
	tc.fn = nil
	want := anyType
	if vs.Type != nil {
		want = sTypeOf(tc.annotation(vs.Type))
	}
	if len(vs.Values) == 0 {
		return
	}
	for i, t := range tc.values(vs.Values, len(vs.Names)) {
		tc.assignable(t, want, tc.valuePos(vs.Values, i), "variable declaration")
	}
}

// assignable reports a value of type src that does not fit dst.
func (tc *checker) assignable(src, dst sType, pos token.Pos, context string) {
	if !fits(src, dst) {
		tc.c.d.errorf(pos, "cannot use %s as %s in %s", src, dst, context)
	}
}
