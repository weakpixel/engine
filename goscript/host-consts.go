package goscript

import (
	"go/ast"
	"go/token"
)

// HostConst is a constant string argument of a call to a host function,
// such as "sfx/jump.wav" in sound.Play("sfx/jump.wav"). A host reads them
// from [Program.HostConsts] to prepare what the calls will need (load the
// assets they name) before the script first runs.
type HostConst struct {
	// Func is the host function's name, as registered ("sound.Play").
	Func string
	// Arg is the argument's index, from 0.
	Arg int
	// Value is the string.
	Value string
	// Pos is the argument's position in the script.
	Pos token.Position
}

// HostConsts returns the constant string arguments of the script's calls
// of host functions, in source order: string literals and expressions of
// constants, not variables. Calls through a variable holding a host
// function are not seen. The slice is shared: do not change it.
func (p *Program) HostConsts() []HostConst { return p.hostConsts }

// noteHostConsts records the constant string arguments of e when it calls
// a host function by name.
func (fs *funcState) noteHostConsts(e *ast.CallExpr) {
	f := fs.hostFuncOf(e.Fun)
	if f == nil {
		return
	}
	for i, arg := range e.Args {
		v, ok := fs.constOf(arg)
		if !ok {
			continue
		}
		if s, ok := v.AsString(); ok {
			fs.c.prog.hostConsts = append(fs.c.prog.hostConsts, HostConst{Func: f.name, Arg: i, Value: s, Pos: fs.c.fset.Position(arg.Pos())})
		}
	}
}

// hostFuncOf returns the host function fun names (f or ns.F, not shadowed
// by a script name), or nil.
func (fs *funcState) hostFuncOf(fun ast.Expr) *Func {
	env := fs.c.env
	if env == nil {
		return nil
	}
	switch x := ast.Unparen(fun).(type) {
	case *ast.Ident:
		if fs.lookup(x.Name) == nil {
			return env.funcs[x.Name]
		}
	case *ast.SelectorExpr:
		if ns := fs.namespaceOf(x); ns != "" {
			return env.funcs[ns+"."+x.Sel.Name]
		}
	}
	return nil
}
