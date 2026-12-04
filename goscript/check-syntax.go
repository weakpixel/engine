package goscript

import (
	"go/ast"
	"go/token"
)

// checkSyntax rejects the Go syntax goscript does not support (yet), so a
// script fails at load with a clear message instead of compiling to
// something else. Every problem is collected in d.
//
// Type expressions in parameter lists, result lists and var declarations are
// annotations: they are checked for shape (a plain or qualified name) and
// not walked further.
func checkSyntax(f *ast.File, d *diags) {
	for _, decl := range f.Decls {
		switch decl := decl.(type) {
		case *ast.GenDecl:
			switch decl.Tok {
			case token.IMPORT:
				d.errorf(decl.Pos(), "import is not supported: scripts reach the host through its bindings")
				continue
			case token.TYPE:
				d.errorf(decl.Pos(), "type declarations are not supported yet")
				continue
			}
			for _, spec := range decl.Specs {
				checkValueSpec(spec.(*ast.ValueSpec), d)
			}
		case *ast.FuncDecl:
			if decl.Recv != nil {
				d.errorf(decl.Pos(), "methods are not supported yet")
			}
			checkFuncType(decl.Type, d)
			if decl.Body == nil {
				d.errorf(decl.Pos(), "function %s has no body", decl.Name.Name)
				continue
			}
			ast.Inspect(decl.Body, func(n ast.Node) bool { return checkNode(n, d) })
		}
	}
}

func checkValueSpec(s *ast.ValueSpec, d *diags) {
	if s.Type != nil {
		checkAnnotation(s.Type, d)
	}
	for _, v := range s.Values {
		ast.Inspect(v, func(n ast.Node) bool { return checkNode(n, d) })
	}
}

func checkFuncType(t *ast.FuncType, d *diags) {
	if t.TypeParams != nil {
		d.errorf(t.TypeParams.Pos(), "generics are not supported")
	}
	for _, field := range t.Params.List {
		if _, ok := field.Type.(*ast.Ellipsis); ok {
			d.errorf(field.Type.Pos(), "variadic parameters are not supported yet")
			continue
		}
		checkAnnotation(field.Type, d)
	}
	if t.Results != nil {
		for _, field := range t.Results.List {
			checkAnnotation(field.Type, d)
		}
	}
}

// checkAnnotation accepts the type annotations goscript can read: a name
// (int, float, Vec2) or a qualified name (pkg.T).
func checkAnnotation(t ast.Expr, d *diags) {
	switch t := t.(type) {
	case *ast.Ident:
		return
	case *ast.SelectorExpr:
		if _, ok := t.X.(*ast.Ident); ok {
			return
		}
	}
	d.errorf(t.Pos(), "unsupported type annotation: only a type name is allowed")
}

// checkNode is the ast.Inspect callback for statements and expressions.
func checkNode(n ast.Node, d *diags) bool {
	switch n := n.(type) {
	case nil:
		return false
	case *ast.GoStmt:
		d.errorf(n.Pos(), "go statements are not supported: scripts are single-threaded")
	case *ast.DeferStmt:
		d.errorf(n.Pos(), "defer is not supported")
	case *ast.SelectStmt, *ast.SendStmt, *ast.ChanType:
		d.errorf(n.Pos(), "channels are not supported: scripts are single-threaded")
		return false
	case *ast.TypeSwitchStmt:
		d.errorf(n.Pos(), "type switches are not supported")
		return false
	case *ast.BranchStmt:
		switch n.Tok {
		case token.GOTO:
			d.errorf(n.Pos(), "goto is not supported")
		case token.FALLTHROUGH:
			d.errorf(n.Pos(), "fallthrough is not supported")
		}
	case *ast.DeclStmt:
		g := n.Decl.(*ast.GenDecl)
		if g.Tok == token.TYPE {
			d.errorf(n.Pos(), "type declarations are not supported yet")
			return false
		}
		for _, spec := range g.Specs {
			checkValueSpec(spec.(*ast.ValueSpec), d)
		}
		return false
	case *ast.RangeStmt:
		if n.Value != nil {
			d.errorf(n.Value.Pos(), "range over an int has only one iteration variable")
		}
	case *ast.FuncLit:
		d.errorf(n.Pos(), "function literals are not supported yet")
		return false
	case *ast.CompositeLit:
		d.errorf(n.Pos(), "composite literals (list{...}, dict{...}, structs) are not supported yet")
		return false
	case *ast.IndexExpr, *ast.IndexListExpr, *ast.SliceExpr:
		d.errorf(n.Pos(), "indexing is not supported yet")
		return false
	case *ast.SelectorExpr:
		d.errorf(n.Pos(), "selectors (a.b) are not supported yet")
		return false
	case *ast.StarExpr:
		d.errorf(n.Pos(), "pointers are not supported")
		return false
	case *ast.TypeAssertExpr:
		d.errorf(n.Pos(), "type assertions are not supported")
		return false
	case *ast.KeyValueExpr:
		d.errorf(n.Pos(), "key: value is only allowed in composite literals")
		return false
	case *ast.ArrayType, *ast.MapType, *ast.StructType, *ast.InterfaceType, *ast.FuncType:
		d.errorf(n.Pos(), "type expressions are not supported here")
		return false
	case *ast.Ellipsis:
		d.errorf(n.Pos(), "... is not supported yet")
		return false
	case *ast.UnaryExpr:
		switch n.Op {
		case token.AND:
			d.errorf(n.Pos(), "pointers are not supported")
			return false
		case token.ARROW:
			d.errorf(n.Pos(), "channels are not supported: scripts are single-threaded")
			return false
		}
	case *ast.CallExpr:
		if n.Ellipsis.IsValid() {
			d.errorf(n.Ellipsis, "... is not supported yet")
		}
	case *ast.BasicLit:
		if n.Kind == token.IMAG {
			d.errorf(n.Pos(), "complex numbers are not supported")
		}
	}
	return true
}
