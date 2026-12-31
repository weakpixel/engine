package goscript

import (
	"go/ast"
	"go/constant"
	"go/token"
	"slices"
	"strings"
)

// Program is a compiled script. It is immutable and may be loaded into any
// number of VMs ([VM.Load]); each load gets its own globals.
type Program struct {
	name string
	// pkg is the name of the file's package clause.
	pkg     string
	globals []string // name of each global slot ("_" for blank vars)
	// funcs[i] is the proto of global i when it is a func declaration,
	// nil for vars.
	funcs  []*proto
	byName map[string]int // exported lookup: global index by name
	init   *proto         // top-level var initializers, in dependency order
	inits  []*proto       // func init() declarations, in source order
	params []Param        // exported top-level vars, in source order

	env     *Env
	structs []*structType // by opNewStruct's Bx
	// names interns every field and method name the script uses; protos
	// refer to them by id.
	names   []string
	nameIDs map[string]int
	annots  []*annotation // by opCheckType's Bx
	// hostTables[i] holds host type i's fields and methods by name id,
	// for the types of env; types from elsewhere are looked up by name.
	hostTables map[int]*hostTable
	// hostConsts are the constant string arguments of host calls.
	hostConsts []HostConst

	importPaths []string                  // Imports
	importRefs  []importRef               // by opGetImport's and opSetImport's Bx
	consts      map[string]constant.Value // exported constants, for importers
}

// hostTable is a host type's members indexed by a Program's name ids.
type hostTable struct {
	fields  []*Field
	methods []*Func
}

// Name returns the script name given to [Compile].
func (p *Program) Name() string { return p.name }

// Package returns the name in the script's package clause. goscript gives
// it no meaning; a host uses it to tell what a file is (the engine: a
// library's name, "behavior" or "system").
func (p *Program) Package() string { return p.pkg }

// compiler holds what the functions of one script share.
type compiler struct {
	d       *diags
	fset    *token.FileSet
	file    string
	module  *scope
	prog    *Program
	env     *Env
	funcPos token.Pos // the function being compiled, for size errors
	// protoRefs are the globals each compiled function refers to.
	protoRefs map[*proto]map[int]bool
	// methodNames are every method name some struct or host type
	// declares: x.name(...) with such a name is a method call.
	methodNames map[string]bool
	// imports are the script's import declarations.
	imports []*pkgImport
}

// nameID interns a field or method name.
func (c *compiler) nameID(name string) int {
	if id, ok := c.prog.nameIDs[name]; ok {
		return id
	}
	id := len(c.prog.names)
	c.prog.names = append(c.prog.names, name)
	c.prog.nameIDs[name] = id
	return id
}

// varSpec is one top-level var declaration (`var a, b = f()` is one spec).
type varSpec struct {
	spec    *ast.ValueSpec
	globals []int // global index per name
	// code is the spec's initialization code, compiled into the init
	// function's state; refs are the globals it uses.
	code []instr
	pos  []uint32
	refs map[int]bool
}

// Compile parses and compiles a script against env, the host's functions
// and types (nil for none). name is used in positions ("name:line:col")
// and errors. All problems the compiler finds are returned together as one
// error (errors.Join of [*Error] values).
func Compile(name string, src []byte, env *Env) (*Program, error) {
	return CompileFiles(name, []SourceFile{{Name: name, Src: src}}, env)
}

// SourceFile is one file of a program compiled with [CompileFiles].
type SourceFile struct {
	Name string // used in positions, "name:line:col"
	Src  []byte
}

// CompileFiles compiles several files into one Program, like the files of a
// Go package: their top-level declarations share one scope, so a function
// of one file calls a function or reads a var of another, and their
// imports are shared too. Every file needs the same package clause.
// Positions name each file; name is the Program's name. It is [Compile]
// for a program of one file, and reports errors the same way.
func CompileFiles(name string, files []SourceFile, env *Env) (*Program, error) {
	if len(files) == 0 {
		return nil, &Error{Pos: token.Position{Filename: name}, Msg: "no source files"}
	}
	fset := token.NewFileSet()
	file, err := parseFiles(fset, files)
	if err != nil {
		return nil, err
	}
	if env != nil {
		// One consistent view of the env for the whole compile; hosts
		// may add names meanwhile (Env).
		env.mu.RLock()
		defer env.mu.RUnlock()
	}
	d := &diags{fset: fset}
	checkSyntax(file, d)
	if err := d.err(); err != nil {
		return nil, err
	}
	c := &compiler{
		d:      d,
		fset:   fset,
		file:   files[0].Name,
		module: newScope(nil),
		prog:   &Program{name: name, pkg: file.Name.Name, byName: map[string]int{}, env: env, nameIDs: map[string]int{}},
		env:    env,

		methodNames: map[string]bool{},

		protoRefs: map[*proto]map[int]bool{},
	}
	c.declareEnv()
	c.collectImports(file)
	vars, funcs, inits := c.collect(file)
	if err := d.err(); err != nil {
		return nil, err
	}
	c.resolveConsts(file)
	c.typecheck(file)
	for _, fd := range funcs {
		g := c.funcGlobal(fd)
		if g >= 0 {
			c.prog.funcs[g] = c.compileFunc(fd)
		}
	}
	for _, fd := range inits {
		c.prog.inits = append(c.prog.inits, c.compileFunc(fd))
	}
	c.prog.init = c.compileInit(vars)
	c.collectExports()
	c.checkImportsUsed()
	c.buildHostTables()
	if err := d.err(); err != nil {
		return nil, err
	}
	return c.prog, nil
}

// isGroup reports whether name is a reserved component group of the env:
// the first part of a dotted host field name.
func (c *compiler) isGroup(name string) bool { return c.env != nil && c.env.groups[name] }

// rootHint returns " (did you mean comp.g.N?)" when g.N is not a host type
// but a host type's name ends in .g.N, as when an engine names its
// component types under a root namespace, or when N or g.N is a field of a
// host global (res.Settings); else "".
func (c *compiler) rootHint(name string) string {
	var found []string
	for full := range c.env.types {
		if strings.HasSuffix(full, "."+name) {
			found = append(found, full)
		}
	}
	for global, v := range c.env.globals {
		if t, ok := HostTypeOf(v); ok && !strings.Contains(global, ".") {
			if _, isField := t.Fields[name]; isField {
				found = append(found, global+"."+name)
			}
		}
	}
	if len(found) == 0 {
		return ""
	}
	slices.Sort(found)
	return " (did you mean " + strings.Join(found, " or ") + "?)"
}

// checkNotGroup reports a struct field named like a group, so that x.g.N
// always means the host field g.N. Other script names may equal a group:
// x.g.N reads only the field name g, and component types are under a
// root namespace (comp.g.N), so a variable g changes nothing.
func (c *compiler) checkNotGroup(id *ast.Ident) {
	if c.isGroup(id.Name) {
		c.d.errorf(id.Pos(), "%s is a reserved group name", id.Name)
	}
}

// declareEnv records the method names of the env's host types.
func (c *compiler) declareEnv() {
	if c.env == nil {
		return
	}
	for _, t := range c.env.allTypes() {
		for name := range t.Methods {
			c.methodNames[name] = true
		}
	}
}

// buildHostTables indexes the env's host types by the program's name ids,
// so the VM reaches their fields and methods without hashing names.
func (c *compiler) buildHostTables() {
	if c.env == nil {
		return
	}
	c.prog.hostTables = map[int]*hostTable{}
	for _, t := range c.env.allTypes() {
		tbl := &hostTable{fields: make([]*Field, len(c.prog.names)), methods: make([]*Func, len(c.prog.names))}
		for id, name := range c.prog.names {
			if f, ok := t.Fields[name]; ok {
				tbl.fields[id] = &f
			}
			tbl.methods[id] = t.methodFuncs[name]
		}
		c.prog.hostTables[t.index] = tbl
	}
}

// funcGlobal returns the global slot of a func or method declaration.
func (c *compiler) funcGlobal(fd *ast.FuncDecl) int {
	if fd.Recv == nil {
		return c.module.names[fd.Name.Name].global
	}
	st := c.recvType(fd)
	if st == nil {
		return -1
	}
	return int(st.methods[c.nameID(fd.Name.Name)])
}

// collect declares every top-level name in the module scope before any body
// is compiled, so declaration order does not matter (as in Go).
func (c *compiler) collect(file *ast.File) (vars []*varSpec, funcs, inits []*ast.FuncDecl) {
	// declare reports whether it declared the name; a refused name is
	// reported here.
	declare := func(id *ast.Ident, sym *symbol) bool {
		if id.Name == "_" {
			return false
		}
		if _, dup := c.module.names[id.Name]; dup {
			c.d.errorf(id.Pos(), "%s redeclared in this block", id.Name)
			return false
		}
		if c.env != nil && c.env.taken(id.Name) {
			c.d.errorf(id.Pos(), "%s redeclares a host function, type, global or namespace", id.Name)
			return false
		}
		c.module.names[id.Name] = sym
		return true
	}
	// Types first: struct fields, methods and annotations refer to them.
	// Each declaration keeps the type it made: a name the host or another
	// declaration already took is reported by declare, and its fields are
	// not read into the other type (or looked up under a name that was
	// never declared).
	type typeDecl struct {
		spec *ast.TypeSpec
		st   *structType
	}
	var types []typeDecl
	for _, decl := range file.Decls {
		if g, ok := decl.(*ast.GenDecl); ok && g.Tok == token.TYPE {
			for _, spec := range g.Specs {
				ts := spec.(*ast.TypeSpec)
				st := &structType{name: ts.Name.Name, prog: c.prog}
				c.prog.structs = append(c.prog.structs, st)
				if declare(ts.Name, &symbol{kind: symType, st: st}) {
					types = append(types, typeDecl{ts, st})
				}
			}
		}
	}
	for _, td := range types {
		c.collectFields(td.spec, td.st)
	}
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			if decl.Recv != nil {
				if c.collectMethod(decl) {
					funcs = append(funcs, decl)
				}
				continue
			}
			if decl.Name.Name == "init" {
				if len(decl.Type.Params.List) > 0 {
					c.d.errorf(decl.Pos(), "func init must have no parameters")
				}
				inits = append(inits, decl)
				continue
			}
			g := c.newGlobal(decl.Name.Name, true)
			declare(decl.Name, &symbol{kind: symGlobal, global: g, isFunc: true})
			funcs = append(funcs, decl)
		case *ast.GenDecl:
			switch decl.Tok {
			case token.CONST:
				c.collectConsts(decl, func(id *ast.Ident, sym *symbol) { declare(id, sym) })
			case token.VAR:
				for _, spec := range decl.Specs {
					vs := spec.(*ast.ValueSpec)
					v := &varSpec{spec: vs}
					for _, id := range vs.Names {
						if id.Name == "init" {
							c.d.errorf(id.Pos(), "cannot declare init: it names the initialization functions")
						}
						g := c.newGlobal(id.Name, true)
						v.globals = append(v.globals, g)
						declare(id, &symbol{kind: symGlobal, global: g})
						c.collectParam(decl, vs, id, g)
					}
					vars = append(vars, v)
				}
			}
		}
	}
	// Every struct's method table covers every name id known so far; ids
	// interned later (by code) are never methods.
	for _, st := range c.prog.structs {
		for len(st.methods) < len(c.prog.names) {
			st.methods = append(st.methods, -1)
		}
		for len(st.slots) < len(c.prog.names) {
			st.slots = append(st.slots, -1)
		}
	}
	return vars, funcs, inits
}

// newGlobal adds a global slot; exported ones are found by Module.Func and
// Module.Global.
func (c *compiler) newGlobal(name string, exported bool) int {
	c.prog.globals = append(c.prog.globals, name)
	c.prog.funcs = append(c.prog.funcs, nil)
	g := len(c.prog.globals) - 1
	if exported && name != "_" && name != "init" {
		c.prog.byName[name] = g
	}
	return g
}

// collectFields declares the fields of struct type st, declared by ts.
func (c *compiler) collectFields(ts *ast.TypeSpec, st *structType) {
	stt, ok := ts.Type.(*ast.StructType)
	if !ok {
		return // reported by checkSyntax
	}
	for _, f := range stt.Fields.List {
		ann := c.annotation(f.Type)
		for _, id := range f.Names {
			if id.Name == "_" {
				c.d.errorf(id.Pos(), "blank fields are not supported")
				continue
			}
			c.checkNotGroup(id)
			for _, old := range st.fields {
				if old.name == id.Name {
					c.d.errorf(id.Pos(), "%s redeclared in struct %s", id.Name, st.name)
				}
			}
			nid := c.nameID(id.Name)
			for len(st.slots) <= nid {
				st.slots = append(st.slots, -1)
			}
			st.slots[nid] = int16(len(st.fields))
			st.fields = append(st.fields, structField{name: id.Name, typ: ann})
			st.zero = append(st.zero, zeroOf(ann))
		}
	}
}

// recvType returns the struct type of a method's receiver, or nil (an
// error is reported by collectMethod).
func (c *compiler) recvType(fd *ast.FuncDecl) *structType {
	t := fd.Recv.List[0].Type
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}
	id, ok := t.(*ast.Ident)
	if !ok {
		return nil
	}
	if sym := c.module.names[id.Name]; sym != nil && sym.kind == symType {
		return sym.st
	}
	return nil
}

// collectMethod declares a method on its receiver's struct type.
func (c *compiler) collectMethod(fd *ast.FuncDecl) bool {
	st := c.recvType(fd)
	if st == nil {
		c.d.errorf(fd.Recv.Pos(), "method receiver must be a struct type declared in the script")
		return false
	}
	name := fd.Name.Name
	nid := c.nameID(name)
	for len(st.methods) <= nid {
		st.methods = append(st.methods, -1)
	}
	if st.methods[nid] >= 0 {
		c.d.errorf(fd.Name.Pos(), "method %s.%s redeclared", st.name, name)
		return false
	}
	if nid < len(st.slots) && st.slots[nid] >= 0 {
		c.d.errorf(fd.Name.Pos(), "%s is both a field and a method of %s", name, st.name)
		return false
	}
	st.methods[nid] = int32(c.newGlobal(st.name+"."+name, false))
	c.methodNames[name] = true
	return true
}

// annotation resolves a type annotation; nil means none or any.
func (c *compiler) annotation(t ast.Expr) *annotation {
	if t == nil {
		return nil
	}
	if star, ok := t.(*ast.StarExpr); ok {
		ann := c.annotation(star.X) // *T is T: structs are references anyway
		if ann != nil {
			ann.pointer = true
		}
		return ann
	}
	switch t := t.(type) {
	case *ast.InterfaceType:
		return nil // interface{} is any
	case *ast.FuncType:
		return &annotation{name: "func", kind: KindFunc}
	case *ast.SelectorExpr:
		name := exprString(t)
		if id, ok := t.X.(*ast.Ident); ok {
			if sym := c.module.names[id.Name]; sym != nil && sym.kind == symPackage {
				c.importType(sym.pkg, t.Sel)
				return nil
			} else if sym != nil && sym.kind == symNamespace {
				sym.pkg.used = true
				name = sym.ns + "." + t.Sel.Name
			}
		}
		if c.env != nil {
			if ht := c.env.types[name]; ht != nil {
				return &annotation{name: name, kind: KindHost, host: ht}
			}
		}
		c.d.errorf(t.Pos(), "unknown type %s", name)
	case *ast.Ident:
		if k, ok := annotationKinds[t.Name]; ok {
			if k == KindNil {
				return nil
			}
			return &annotation{name: t.Name, kind: k}
		}
		if sym := c.module.names[t.Name]; sym != nil && sym.kind == symType {
			return &annotation{name: t.Name, kind: KindStruct, st: sym.st}
		}
		if c.env != nil {
			if ht := c.env.types[t.Name]; ht != nil {
				return &annotation{name: t.Name, kind: KindHost, host: ht}
			}
		}
		c.d.errorf(t.Pos(), "unknown type %s", t.Name)
	default:
		c.d.errorf(t.Pos(), "unsupported type annotation %s: use a type name, list or dict", exprString(t))
	}
	return nil
}

// annotationKinds are the predeclared annotation names.
var annotationKinds = map[string]Kind{
	"any": KindNil, "interface{}": KindNil,
	"int": KindInt, "int8": KindInt, "int16": KindInt, "int32": KindInt, "int64": KindInt,
	"uint": KindInt, "uint8": KindInt, "uint16": KindInt, "uint32": KindInt, "uint64": KindInt,
	"byte": KindInt, "rune": KindInt,
	"float": KindFloat, "float32": KindFloat, "float64": KindFloat,
	"bool": KindBool, "string": KindString,
	"list": KindList, "dict": KindDict, "func": KindFunc,
}

// zeroOf returns the value a var or field of annotation ann starts with:
// Go's zero for the scalar types and the inline host types that have one
// ([Type.ZeroValue]), nil otherwise.
func zeroOf(ann *annotation) Value {
	if ann == nil {
		return Value{}
	}
	switch ann.kind {
	case KindInt:
		return Int(0)
	case KindFloat:
		return Float(0)
	case KindBool:
		return Bool(false)
	case KindString:
		return String("")
	case KindHost:
		if ann.host.Inline && ann.host.ZeroValue && !ann.pointer {
			return ann.host.Make(0)
		}
	}
	return Value{}
}

// resolveConsts evaluates every top-level const that no code has used
// yet, so an error in an unused const is still reported, as in Go.
func (c *compiler) resolveConsts(file *ast.File) {
	ce := constEval{d: c.d, iota: -1}
	for _, decl := range file.Decls {
		g, ok := decl.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		for _, spec := range g.Specs {
			for _, id := range spec.(*ast.ValueSpec).Names {
				if sym := c.module.names[id.Name]; sym != nil && sym.kind == symConst && sym.value == nil {
					ce.resolveTop(id, sym, c.module)
				}
			}
		}
	}
}

// collectConsts declares the constants of one const declaration, applying
// Go's implicit repetition (a spec without values repeats the previous
// spec's expressions with the next iota).
func (c *compiler) collectConsts(decl *ast.GenDecl, declare func(*ast.Ident, *symbol)) {
	var last []ast.Expr
	for i, spec := range decl.Specs {
		vs := spec.(*ast.ValueSpec)
		values := vs.Values
		if len(values) == 0 {
			values = last
		} else {
			last = values
		}
		if len(values) != len(vs.Names) {
			c.d.errorf(vs.Pos(), "const declaration needs %d values, has %d", len(vs.Names), len(values))
			continue
		}
		for j, id := range vs.Names {
			declare(id, &symbol{kind: symConst, constExpr: values[j], iota: int64(i)})
		}
	}
}

// compileFunc compiles a top-level function or method declaration.
func (c *compiler) compileFunc(fd *ast.FuncDecl) *proto {
	c.funcPos = fd.Pos()
	name := fd.Name.Name
	if fd.Recv != nil {
		name = c.recvType(fd).name + "." + name
	}
	fs := newFuncState(c, name, c.module)
	fs.captured = findCaptures(fd.Type.Params, fd.Recv, fd.Body)
	fs.setPos(fd.Pos())
	if fd.Recv != nil {
		fs.receiver(fd)
	}
	fs.body(fd.Type, fd.Body)
	c.protoRefs[fs.p] = fs.refs
	return fs.p
}

// receiver declares a method's receiver as parameter 0. A value receiver
// whose method writes one of its fields gets a copy, so the caller's struct
// is unchanged, as in Go.
func (fs *funcState) receiver(fd *ast.FuncDecl) {
	field := fd.Recv.List[0]
	reg := fs.alloc()
	fs.p.params++
	_, isPtr := field.Type.(*ast.StarExpr)
	if len(field.Names) == 0 {
		return
	}
	id := field.Names[0]
	if !isPtr && writesField(fd.Body, id.Name) {
		fs.emit(abc(opCopyStruct, reg, 0, 0))
	}
	fs.declareLocal(id, reg)
}

// writesField reports whether body assigns to a field of the variable name
// (name.f = x, name.f++, name.f += x).
func writesField(body *ast.BlockStmt, name string) bool {
	found := false
	isField := func(e ast.Expr) bool {
		sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
		if !ok {
			return false
		}
		id, ok := sel.X.(*ast.Ident)
		return ok && id.Name == name
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, e := range n.Lhs {
				found = found || isField(e)
			}
		case *ast.IncDecStmt:
			found = found || isField(n.X)
		}
		return !found
	})
	return found
}

// body compiles the parameters (declared after any receiver) and the body
// of a function, then its final return.
func (fs *funcState) body(t *ast.FuncType, body *ast.BlockStmt) {
	c := fs.c
	for i, field := range t.Params.List {
		names := field.Names
		typ := field.Type
		if names == nil {
			// An untyped parameter list `(a, b)` parses as unnamed
			// parameters whose types are the names.
			id, ok := field.Type.(*ast.Ident)
			if !ok {
				c.d.errorf(field.Pos(), "parameter needs a name")
				continue
			}
			names, typ = []*ast.Ident{id}, nil
		}
		if ell, ok := typ.(*ast.Ellipsis); ok {
			if i != len(t.Params.List)-1 || len(names) != 1 {
				c.d.errorf(field.Pos(), "can only use ... with the final parameter")
			}
			fs.p.variadic = true
			typ = nil // the parameter is a list; its elements are not checked
			_ = ell
		}
		ann := c.annotation(typ)
		for _, id := range names {
			reg := fs.alloc()
			fs.p.params++
			if ann != nil {
				fs.setPos(id.Pos())
				fs.emit(abx(opCheckType, reg, fs.annotIndex(ann)))
			}
			fs.declareLocal(id, reg)
		}
	}
	fs.block(body.List)
	fs.setPos(body.Rbrace)
	fs.emit(abc(opReturn, 0, 0, 0))
}

// annotIndex returns ann's index in the program's annotation table.
func (fs *funcState) annotIndex(ann *annotation) int {
	for i, a := range fs.c.prog.annots {
		if a == ann {
			return i
		}
	}
	fs.c.prog.annots = append(fs.c.prog.annots, ann)
	return len(fs.c.prog.annots) - 1
}

// compileInit compiles the top-level var initializers into one function,
// ordered like Go: a var is initialized after every var its initializer
// uses, directly or through the functions it calls; otherwise in
// declaration order.
func (c *compiler) compileInit(vars []*varSpec) *proto {
	c.funcPos = token.NoPos
	fs := newFuncState(c, "init", c.module)
	for _, v := range vars {
		c.funcPos = v.spec.Pos()
		start := fs.here()
		fs.refs = map[int]bool{}
		fs.varSpecGlobal(v)
		v.code = slices.Clone(fs.p.code[start:])
		v.pos = slices.Clone(fs.p.pos[start:])
		v.refs = fs.refs
		fs.p.code, fs.p.pos = fs.p.code[:start], fs.p.pos[:start]
	}
	for _, v := range c.initOrder(vars) {
		// Each spec's code only jumps within itself, so specs can be
		// concatenated in any order. The specs may come from several
		// files: the proto records where the file changes.
		if file := c.fileAt(v.spec.Pos()); len(v.code) > 0 && file != fs.p.fileAt(len(fs.p.code)) {
			if len(fs.p.code) == 0 {
				fs.p.file = file
			} else {
				fs.p.spans = append(fs.p.spans, fileSpan{pc: len(fs.p.code), file: file})
			}
		}
		fs.p.code = append(fs.p.code, v.code...)
		fs.p.pos = append(fs.p.pos, v.pos...)
	}
	fs.emit(abc(opReturn, 0, 0, 0))
	return fs.p
}

// initOrder sorts the var specs for initialization; it reports cycles.
func (c *compiler) initOrder(vars []*varSpec) []*varSpec {
	// deps of a global: the vars reachable through its refs, following
	// function bodies transitively.
	funcRefs := map[int]map[int]bool{}
	for g, p := range c.prog.funcs {
		if p != nil {
			funcRefs[g] = c.protoRefs[p]
		}
	}
	specOf := map[int]*varSpec{}
	for _, v := range vars {
		for _, g := range v.globals {
			specOf[g] = v
		}
	}
	reach := func(refs map[int]bool) map[*varSpec]bool {
		out := map[*varSpec]bool{}
		seen := map[int]bool{}
		var walk func(map[int]bool)
		walk = func(refs map[int]bool) {
			for g := range refs {
				if seen[g] {
					continue
				}
				seen[g] = true
				if v := specOf[g]; v != nil {
					out[v] = true
				} else if fr, ok := funcRefs[g]; ok {
					walk(fr)
				}
			}
		}
		walk(refs)
		return out
	}
	deps := map[*varSpec]map[*varSpec]bool{}
	for _, v := range vars {
		deps[v] = reach(v.refs)
		if deps[v][v] {
			c.d.errorf(v.spec.Pos(), "initialization cycle: %s refers to itself", v.spec.Names[0].Name)
			delete(deps[v], v)
		}
	}
	var order []*varSpec
	done := map[*varSpec]bool{}
	for len(order) < len(vars) {
		progress := false
		for _, v := range vars {
			if done[v] {
				continue
			}
			ready := true
			for dep := range deps[v] {
				if !done[dep] {
					ready = false
					break
				}
			}
			if ready {
				order = append(order, v)
				done[v] = true
				progress = true
				break // restart: earliest ready spec first, like Go
			}
		}
		if !progress {
			for _, v := range vars {
				if !done[v] {
					c.d.errorf(v.spec.Pos(), "initialization cycle involving %s", v.spec.Names[0].Name)
					order = append(order, v)
					done[v] = true
				}
			}
		}
	}
	return order
}
