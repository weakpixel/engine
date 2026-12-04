package goscript

import (
	"go/ast"
	"go/token"
	"slices"
)

// Program is a compiled script. It is immutable and may be loaded into any
// number of VMs ([VM.Load]); each load gets its own globals.
type Program struct {
	name    string
	globals []string // name of each global slot ("_" for blank vars)
	// funcs[i] is the proto of global i when it is a func declaration,
	// nil for vars.
	funcs  []*proto
	byName map[string]int // exported lookup: global index by name
	init   *proto         // top-level var initializers, in dependency order
	inits  []*proto       // func init() declarations, in source order
}

// Name returns the script name given to [Compile].
func (p *Program) Name() string { return p.name }

// compiler holds what the functions of one script share.
type compiler struct {
	d       *diags
	fset    *token.FileSet
	file    string
	module  *scope
	prog    *Program
	funcPos token.Pos // the function being compiled, for size errors
	// protoRefs are the globals each compiled function refers to.
	protoRefs map[*proto]map[int]bool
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

// Compile parses and compiles a script. name is used in positions ("name:
// line:col") and errors. All problems the compiler finds are returned
// together as one error (errors.Join of [*Error] values).
func Compile(name string, src []byte) (*Program, error) {
	fset, file, err := parse(name, src)
	if err != nil {
		return nil, err
	}
	d := &diags{fset: fset}
	checkSyntax(file, d)
	if err := d.err(); err != nil {
		return nil, err
	}
	c := &compiler{
		d:      d,
		fset:   fset,
		file:   name,
		module: newScope(nil),
		prog:   &Program{name: name, byName: map[string]int{}},

		protoRefs: map[*proto]map[int]bool{},
	}
	vars, funcs, inits := c.collect(file)
	if err := d.err(); err != nil {
		return nil, err
	}
	c.resolveConsts(file)
	for _, fd := range funcs {
		c.prog.funcs[c.module.names[fd.Name.Name].global] = c.compileFunc(fd)
	}
	for _, fd := range inits {
		c.prog.inits = append(c.prog.inits, c.compileFunc(fd))
	}
	c.prog.init = c.compileInit(vars)
	if err := d.err(); err != nil {
		return nil, err
	}
	return c.prog, nil
}

// collect declares every top-level name in the module scope before any body
// is compiled, so declaration order does not matter (as in Go).
func (c *compiler) collect(file *ast.File) (vars []*varSpec, funcs, inits []*ast.FuncDecl) {
	declare := func(id *ast.Ident, sym *symbol) {
		if id.Name == "_" {
			return
		}
		if _, dup := c.module.names[id.Name]; dup {
			c.d.errorf(id.Pos(), "%s redeclared in this block", id.Name)
			return
		}
		c.module.names[id.Name] = sym
	}
	newGlobal := func(name string) int {
		c.prog.globals = append(c.prog.globals, name)
		c.prog.funcs = append(c.prog.funcs, nil)
		g := len(c.prog.globals) - 1
		if name != "_" && name != "init" {
			c.prog.byName[name] = g
		}
		return g
	}
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			if decl.Name.Name == "init" {
				if len(decl.Type.Params.List) > 0 {
					c.d.errorf(decl.Pos(), "func init must have no parameters")
				}
				inits = append(inits, decl)
				continue
			}
			g := newGlobal(decl.Name.Name)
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
						g := newGlobal(id.Name)
						v.globals = append(v.globals, g)
						declare(id, &symbol{kind: symGlobal, global: g})
					}
					vars = append(vars, v)
				}
			}
		}
	}
	return vars, funcs, inits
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

// compileFunc compiles a top-level function declaration.
func (c *compiler) compileFunc(fd *ast.FuncDecl) *proto {
	c.funcPos = fd.Pos()
	fs := newFuncState(c, fd.Name.Name, c.module)
	fs.setPos(fd.Pos())
	for _, field := range fd.Type.Params.List {
		names := field.Names
		if names == nil {
			// An untyped parameter list `(a, b)` parses as unnamed
			// parameters whose types are the names.
			id, ok := field.Type.(*ast.Ident)
			if !ok {
				c.d.errorf(field.Pos(), "parameter needs a name")
				continue
			}
			names = []*ast.Ident{id}
		}
		for _, id := range names {
			fs.declareLocal(id, fs.alloc())
			fs.p.params++
		}
	}
	fs.block(fd.Body.List)
	fs.setPos(fd.Body.Rbrace)
	fs.emit(abc(opReturn, 0, 0, 0))
	c.protoRefs[fs.p] = fs.refs
	return fs.p
}

// compileInit compiles the top-level var initializers into one function,
// ordered like Go: a var is initialized after every var its initializer
// uses, directly or through the functions it calls; otherwise in
// declaration order.
func (c *compiler) compileInit(vars []*varSpec) *proto {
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
		// concatenated in any order.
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
