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
				for _, spec := range decl.Specs {
					checkImportSpec(spec.(*ast.ImportSpec), d)
				}
				continue
			case token.TYPE:
				for _, spec := range decl.Specs {
					checkTypeSpec(spec.(*ast.TypeSpec), d)
				}
				continue
			}
			for _, spec := range decl.Specs {
				checkValueSpec(spec.(*ast.ValueSpec), d)
			}
		case *ast.FuncDecl:
			if decl.Recv != nil {
				checkReceiver(decl.Recv, d)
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
		if ell, ok := field.Type.(*ast.Ellipsis); ok {
			if ell.Elt != nil {
				checkAnnotation(ell.Elt, d)
			}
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

// checkTypeSpec accepts top-level struct types: `type T struct { A int }`.
func checkTypeSpec(ts *ast.TypeSpec, d *diags) {
	if ts.TypeParams != nil {
		d.errorf(ts.TypeParams.Pos(), "generics are not supported")
	}
	if ts.Assign.IsValid() {
		d.errorf(ts.Pos(), "type aliases are not supported")
		return
	}
	st, ok := ts.Type.(*ast.StructType)
	if !ok {
		d.errorf(ts.Type.Pos(), "only struct types can be declared")
		return
	}
	for _, f := range st.Fields.List {
		if len(f.Names) == 0 {
			d.errorf(f.Pos(), "embedded fields are not supported")
			continue
		}
		if f.Tag != nil {
			d.errorf(f.Tag.Pos(), "struct tags are not supported")
		}
		checkAnnotation(f.Type, d)
	}
}

// checkReceiver accepts T or *T, named or not.
func checkReceiver(recv *ast.FieldList, d *diags) {
	if len(recv.List) != 1 || len(recv.List[0].Names) > 1 {
		d.errorf(recv.Pos(), "a method has one receiver")
		return
	}
	t := recv.List[0].Type
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}
	if _, ok := t.(*ast.Ident); !ok {
		d.errorf(t.Pos(), "method receiver must be a struct type name")
	}
}

// checkAnnotation accepts the type annotations goscript can read: a name
// (int, float, list, a struct or host type), *T, func(...) and the empty
// interface. Which names exist is checked by the compiler.
func checkAnnotation(t ast.Expr, d *diags) {
	switch t := t.(type) {
	case *ast.Ident, *ast.FuncType:
		return
	case *ast.SelectorExpr:
		if _, ok := t.X.(*ast.Ident); ok {
			return // a host type in a namespace: ns.T
		}
	case *ast.StarExpr:
		switch x := t.X.(type) {
		case *ast.Ident:
			return
		case *ast.SelectorExpr:
			if _, ok := x.X.(*ast.Ident); ok {
				return
			}
		}
	case *ast.InterfaceType:
		if len(t.Methods.List) == 0 {
			return
		}
	case *ast.ArrayType, *ast.MapType:
		d.errorf(t.Pos(), "unsupported type annotation: write list or dict")
		return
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
			d.errorf(n.Pos(), "local type declarations are not supported: declare types at top level")
			return false
		}
		for _, spec := range g.Specs {
			checkValueSpec(spec.(*ast.ValueSpec), d)
		}
		return false
	case *ast.FuncLit:
		checkFuncType(n.Type, d)
		ast.Inspect(n.Body, func(n ast.Node) bool { return checkNode(n, d) })
		return false
	case *ast.CompositeLit:
		if !isTypeName(n.Type) {
			if n.Type == nil {
				d.errorf(n.Pos(), "composite literal needs a type: list{...}, dict{...} or a struct type")
			} else {
				d.errorf(n.Type.Pos(), "composite literal type must be list, dict or a struct type")
			}
			return false
		}
		for _, el := range n.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				ast.Inspect(kv.Key, func(n ast.Node) bool { return checkNode(n, d) })
				ast.Inspect(kv.Value, func(n ast.Node) bool { return checkNode(n, d) })
				continue
			}
			ast.Inspect(el, func(n ast.Node) bool { return checkNode(n, d) })
		}
		return false
	case *ast.IndexListExpr:
		d.errorf(n.Pos(), "generics are not supported")
		return false
	case *ast.SliceExpr:
		if n.Slice3 {
			d.errorf(n.Pos(), "3-index slices are not supported")
		}
	case *ast.SelectorExpr:
		ast.Inspect(n.X, func(n ast.Node) bool { return checkNode(n, d) })
		return false
	case *ast.StarExpr:
		d.errorf(n.Pos(), "pointers are not supported")
		return false
	case *ast.TypeAssertExpr:
		// x.(type) only appears in a type switch, refused above.
		checkAnnotation(n.Type, d)
		ast.Inspect(n.X, func(n ast.Node) bool { return checkNode(n, d) })
		return false
	case *ast.KeyValueExpr:
		d.errorf(n.Pos(), "key: value is only allowed in composite literals")
		return false
	case *ast.ArrayType, *ast.MapType, *ast.StructType, *ast.InterfaceType, *ast.FuncType:
		d.errorf(n.Pos(), "type expressions are not supported here")
		return false
	case *ast.Ellipsis:
		d.errorf(n.Pos(), "... is only allowed on the last parameter and in calls")
		return false
	case *ast.UnaryExpr:
		switch n.Op {
		case token.AND:
			if _, ok := ast.Unparen(n.X).(*ast.CompositeLit); !ok {
				d.errorf(n.Pos(), "pointers are not supported (& is only allowed on a struct literal)")
				return false
			}
		case token.ARROW:
			d.errorf(n.Pos(), "channels are not supported: scripts are single-threaded")
			return false
		}
	case *ast.BasicLit:
		if n.Kind == token.IMAG {
			d.errorf(n.Pos(), "complex numbers are not supported")
		}
	}
	return true
}

// isTypeName reports whether t is T, ns.T or a nested a.b.T.
func isTypeName(t ast.Expr) bool {
	switch t := t.(type) {
	case *ast.Ident:
		return true
	case *ast.SelectorExpr:
		return isTypeName(t.X) // ns.T or nested, comp.Transform
	}
	return false
}

// checkImportSpec accepts `import "p"` and `import name "p"`: a script
// names what it uses from a library, so blank and dot imports are refused.
func checkImportSpec(spec *ast.ImportSpec, d *diags) {
	if spec.Name == nil {
		return
	}
	switch spec.Name.Name {
	case "_":
		d.errorf(spec.Name.Pos(), "blank imports are not supported: import a library to use its names")
	case ".":
		d.errorf(spec.Name.Pos(), "dot imports are not supported: name the library at each use")
	}
}
